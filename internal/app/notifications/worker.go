package notifications

import (
	"context"
	cryptorand "crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"sync"
	"time"

	"github.com/google/uuid"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	providersdomain "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/recover"
	"github.com/guliangiam/guliangiam/internal/platform/redact"
	tentxtx "github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

const (
	workerDefaultPollingInterval = 15 * time.Second
	workerDefaultBatchSize       = 50
	workerDefaultItemTimeout     = 15 * time.Second
	workerDefaultBaseRetryDelay  = 60 * time.Second
	workerMaxRetryDelay          = time.Hour
	// workerLeaseSafetyFactor 让租约 TTL 严格大于「单项超时 × 批量」，
	// 否则串行投递未完成租约就过期，行会被第二副本重复领取（DES-017 §7.1）。
	workerLeaseSafetyFactor = 2
)

// Worker 领取通知投递台账并调用渠道适配器发送。
//
// 关键不变量：
//  1. 两段式领取：到期 pending/retry_wait + 过期 processing 租约回收，各自命中
//     部分索引，且崩溃不消耗 attempts（崩溃不是失败）。
//  2. 确认带 fencing：id + locked_by + revision + processing 四条件，影响行数
//     必须等于 1，否则视为租约丢失、本次结果不可信。
//  3. 单条投递使用独立 timeout，父 ctx 是进程生命周期而不是轮次预算 —— 旧实现
//     用 60s 批次 ctx 覆盖整批，排队尾部被取消即计失败（G-06）。
type Worker struct {
	UOW             appuow.UnitOfWork
	Factory         domain.NotificationFactory
	PollingInterval time.Duration
	BatchSize       int
	Timeout         time.Duration
	BaseRetryDelay  time.Duration
	MaxRetryDelay   time.Duration
	// LeaseTTL 为 0 时按「单项超时 × 批量 × 安全系数」推导。
	LeaseTTL time.Duration
	// Owner 是租约持有者标识（默认 = 实例级随机 ID）。
	Owner string
	// Health 是渠道内 Provider 的进程内熔断状态（DES-017 §6.3）。
	Health *providerHealth
	// Rand 返回 [0,n) 的随机数，用于同优先级加权选择；nil 用 crypto/rand
	// 支撑的 secureWeightedIntn（G404：默认不再使用 math/rand）。
	Rand func(int) int

	// systemTx 由组合根注入：在系统作用域事务内执行 Worker 的 RLS 表读写。
	// nil 表示直连（单测路径）；生产装配必须注入（DEF-35）。
	systemTx func(context.Context, func(context.Context, appuow.UnitOfWork) error) error

	mu      sync.Mutex
	running bool
	stopCh  chan struct{}
	ctx     context.Context
	cancel  context.CancelFunc
	logger  *slog.Logger
}

// SetSystemTxRunner 注入系统作用域事务执行器（生产装配使用；单测可不注入）。
func (w *Worker) SetSystemTxRunner(runner func(context.Context, func(context.Context, appuow.UnitOfWork) error) error) {
	if runner != nil {
		w.systemTx = runner
	}
}

func (w *Worker) withSystemTx(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	if w.systemTx == nil {
		return fn(ctx, w.UOW)
	}
	return w.systemTx(ctx, fn)
}

func NewWorker(uow appuow.UnitOfWork, factory domain.NotificationFactory, logger *slog.Logger) *Worker {
	if logger == nil {
		logger = slog.Default()
	}
	return &Worker{
		UOW:             uow,
		Factory:         factory,
		PollingInterval: workerDefaultPollingInterval,
		BatchSize:       workerDefaultBatchSize,
		Timeout:         workerDefaultItemTimeout,
		BaseRetryDelay:  workerDefaultBaseRetryDelay,
		MaxRetryDelay:   workerMaxRetryDelay,
		Owner:           "notification-worker-" + uuid.NewString(),
		Health:          newProviderHealth(providerHealthFailureThreshold, providerHealthCooldown),
		Rand:            secureWeightedIntn,
		stopCh:          make(chan struct{}),
		logger:          logger.With("component", "notification-worker"),
	}
}

// Start 启动后台轮询。传入 ctx 用于优雅关闭；Stop() 仍可独立停止。
func (w *Worker) Start(ctx context.Context) {
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return
	}
	w.running = true
	parent := ctx
	if parent == nil {
		parent = context.Background()
	}
	w.ctx, w.cancel = context.WithCancel(parent)
	w.stopCh = make(chan struct{})
	w.mu.Unlock()

	recover.SafeGo("notification-worker", w.run)
	w.logger.Info("notification delivery worker started")
}

// Stop 优雅停止。
func (w *Worker) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.running {
		return
	}
	if w.cancel != nil {
		w.cancel()
	}
	close(w.stopCh)
	w.running = false
	w.logger.Info("notification delivery worker stopped")
}

func (w *Worker) run() {
	ticker := time.NewTicker(w.PollingInterval)
	defer ticker.Stop()

	w.processPendingNotifications()

	for {
		select {
		case <-w.stopCh:
			return
		case <-w.ctx.Done():
			return
		case <-ticker.C:
			w.processPendingNotifications()
		}
	}
}

func (w *Worker) processPendingNotifications() {
	// 轮次预算只决定「本轮是否继续领取」；单条投递的取消源是进程 ctx。
	roundCtx := w.ctx
	if roundCtx == nil {
		roundCtx = context.Background()
	}
	now := time.Now().UTC()

	var claimed []*domain.Delivery
	err := w.withSystemTx(roundCtx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		core, ok := tx.(appuow.NotificationCoreUoW)
		if !ok {
			return apperrors.NewInternalf("unit of work %T does not expose notification ledger", tx)
		}
		reclaimed, reclaimErr := core.NotificationDeliveries().ReclaimExpired(ctx, domain.ClaimRequest{
			Owner: w.Owner,
			Limit: w.BatchSize,
			Now:   now,
		})
		if reclaimErr != nil {
			w.logger.ErrorContext(ctx, "failed to reclaim expired notification leases", "error", reclaimErr)
		} else if reclaimed > 0 {
			w.logger.WarnContext(ctx, "reclaimed expired notification leases", "count", reclaimed)
		}

		items, claimErr := core.NotificationDeliveries().Claim(ctx, domain.ClaimRequest{
			Owner: w.Owner,
			Limit: w.BatchSize,
			Lease: w.leaseTTL(),
			Now:   now,
		})
		if claimErr != nil {
			return claimErr
		}
		claimed = items
		return nil
	})
	if err != nil {
		w.logger.ErrorContext(roundCtx, "failed to claim notification deliveries", "error", err)
		return
	}

	for _, delivery := range claimed {
		// 领取只改变状态、不改变积压总量。attempts 在领取时不递增，因此
		// attempts==0 视为来自 pending，否则来自 retry_wait。
		prior := domain.DeliveryPending
		if delivery.Attempts > 0 {
			prior = domain.DeliveryRetryWait
		}
		observeQueueDepth(delivery.Channel, prior, -1)
		observeQueueDepth(delivery.Channel, domain.DeliveryProcessing, 1)
	}

	for _, delivery := range claimed {
		if !w.deliver(roundCtx, delivery) {
			// 进程正在关闭：剩余已领取行交由租约过期回收，不计失败。
			return
		}
	}
}

// leaseTTL 推导租约时长，保证「租约 > 单项超时 × 批量」。
func (w *Worker) leaseTTL() time.Duration {
	if w.LeaseTTL > 0 {
		return w.LeaseTTL
	}
	timeout := w.Timeout
	if timeout <= 0 {
		timeout = workerDefaultItemTimeout
	}
	batch := w.BatchSize
	if batch <= 0 {
		batch = workerDefaultBatchSize
	}
	return time.Duration(int64(timeout)*int64(batch)*workerLeaseSafetyFactor) + time.Minute
}

// deliver 投递一条，返回 false 表示应停止本轮（进程关闭）。
func (w *Worker) deliver(ctx context.Context, delivery *domain.Delivery) bool {
	if ctx.Err() != nil {
		return false
	}
	itemCtx, cancel := context.WithTimeout(ctx, w.timeout())
	defer cancel()
	itemCtx = tentxtx.System(itemCtx)

	provider, sendErr, latency, deadErr := w.sendWithFailover(itemCtx, delivery)
	if deadErr != nil {
		// 配置缺失不是瞬时故障：无限重试只会阻塞队列，直接终态并保留原因。
		w.finishDead(itemCtx, delivery, ErrorClassPermanent, "provider_unavailable", deadErr.Error())
		return true
	}

	attemptNo := delivery.Attempts + 1
	fence := domain.ClaimFence{ID: delivery.ID, Owner: w.Owner, Revision: delivery.Revision}

	if sendErr == nil {
		w.recordAttempt(itemCtx, delivery, attemptNo, provider, domain.DeliverySent, "", latency)
		w.finishSent(itemCtx, delivery, fence, "")
		return true
	}

	class, code := classifySendError(sendErr)
	w.recordAttempt(itemCtx, delivery, attemptNo, provider, domain.DeliveryFailed, class, latency)
	w.logger.WarnContext(itemCtx, "notification delivery failed",
		"delivery_id", delivery.ID,
		"channel", delivery.Channel,
		"provider_id", provider.ID,
		"error_class", class,
		"recipient", delivery.RecipientMasked,
		"error", redact.WrapError(sendErr),
	)

	switch class {
	case ErrorClassPermanent:
		// 永久失败不重试：地址非法、模板被拒、账号不存在。
		w.finishDead(itemCtx, delivery, class, code, redact.SanitizeText(sendErr.Error()))
	case ErrorClassUnknown:
		// 结果未知（超时/请求已发出但无响应）：交给对账任务收口，不立刻重发。
		w.finishUnknown(itemCtx, delivery, fence, class, code, redact.SanitizeText(sendErr.Error()))
	default:
		if attemptNo >= maxAttemptsOf(delivery) {
			w.finishDead(itemCtx, delivery, class, code, redact.SanitizeText(sendErr.Error()))
			return true
		}
		availableAt := time.Now().UTC().Add(w.backoff(attemptNo))
		w.finishRetry(itemCtx, delivery, fence, availableAt, class, code, redact.SanitizeText(sendErr.Error()))
	}
	return true
}

// sendWithFailover 依次尝试同一渠道内按 priority/weight/health 排好序的 Provider。
//
// 返回最后一个尝试的 Provider、其发送错误与耗时；deadErr 非空表示没有任何可用
// 配置（不是发送失败，属于运维缺口，直接终态）。
//
// unknown 分类不切换：请求可能已经送达，换 Provider 重发会造成重复触达。
func (w *Worker) sendWithFailover(
	ctx context.Context,
	delivery *domain.Delivery,
) (*providersdomain.NotificationProvider, error, time.Duration, error) {
	candidates, err := w.resolveProviders(ctx, delivery)
	if err != nil {
		if errors.Is(err, errAllProvidersUnhealthy) {
			// 熔断打开不是配置缺失：按临时失败退避，等冷却后半开探测。
			return &providersdomain.NotificationProvider{ID: delivery.ProviderID, ProviderType: string(delivery.Channel)},
				apperrors.NewUnavailable("all notification providers are circuit-open"), 0, nil
		}
		return nil, nil, 0, err
	}

	var (
		lastProvider *providersdomain.NotificationProvider
		lastErr      error
		lastLatency  time.Duration
	)
	for index, candidate := range candidates {
		if index >= providerMaxFailover || ctx.Err() != nil {
			break
		}
		send := &domain.SendNotification{
			Type:           candidate.ProviderType,
			OrganizationID: delivery.OrganizationID,
			Recipient:      delivery.Recipient,
			Subject:        delivery.Subject,
			Content:        delivery.Content,
			Metadata:       providerMetadata(candidate),
		}
		startedAt := time.Now()
		sendErr := w.Factory.SendNotification(ctx, candidate.ProviderType, send)
		latency := time.Since(startedAt)

		lastProvider = candidate
		lastErr = sendErr
		lastLatency = latency
		if sendErr == nil {
			w.Health.success(candidate.ID)
			if index > 0 {
				w.logger.InfoContext(ctx, "notification delivered after provider failover",
					"delivery_id", delivery.ID,
					"channel", delivery.Channel,
					"provider_id", candidate.ID,
					"failover_attempts", index)
			}
			return lastProvider, nil, lastLatency, nil
		}

		class, _ := classifySendError(sendErr)
		w.Health.failure(candidate.ID, time.Now().UTC())
		if index+1 >= len(candidates) || index+1 >= providerMaxFailover || !failoverEligible(class) {
			break
		}
		w.logger.WarnContext(ctx, "notification provider failed; trying next candidate",
			"delivery_id", delivery.ID,
			"channel", delivery.Channel,
			"provider_id", candidate.ID,
			"error_class", class,
			"error", redact.WrapError(sendErr),
		)
	}
	return lastProvider, lastErr, lastLatency, nil
}

func (w *Worker) timeout() time.Duration {
	if w.Timeout <= 0 {
		return workerDefaultItemTimeout
	}
	return w.Timeout
}

// backoff 计算退避：base × 2^(attempt-1)，上限 MaxRetryDelay。
func (w *Worker) backoff(attempt int) time.Duration {
	base := w.BaseRetryDelay
	if base <= 0 {
		base = workerDefaultBaseRetryDelay
	}
	delay := base
	for i := 1; i < attempt; i++ {
		delay *= 2
		if delay >= w.maxRetryDelay() {
			return w.maxRetryDelay()
		}
	}
	return delay
}

func (w *Worker) maxRetryDelay() time.Duration {
	if w.MaxRetryDelay <= 0 {
		return workerMaxRetryDelay
	}
	return w.MaxRetryDelay
}

func maxAttemptsOf(delivery *domain.Delivery) int {
	if delivery.MaxAttempts > 0 {
		return delivery.MaxAttempts
	}
	return 6
}

// errAllProvidersUnhealthy 表示渠道有启用的 Provider，但全部处于熔断/摘除状态。
// 它与「没有任何启用的 Provider」不同：后者是运维配置缺失（终态），前者应当退避
// 等待冷却后半开探测，否则一次供应商抖动会把这批投递全部死信。
var errAllProvidersUnhealthy = errors.New("all notification providers are unhealthy")

// resolveProviders 在投递时解析同渠道候选（不是入队时），以便感知入队后的健康
// 变化。返回顺序即尝试顺序：priority 升序，同优先级按 weight 加权随机。
func (w *Worker) resolveProviders(ctx context.Context, delivery *domain.Delivery) ([]*providersdomain.NotificationProvider, error) {
	var (
		items []*providersdomain.NotificationProvider
	)
	err := w.withSystemTx(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		if delivery.ProviderID != "" {
			item, getErr := tx.NotificationProviders().GetByID(ctx, delivery.ProviderID)
			if getErr != nil {
				return getErr
			}
			items = []*providersdomain.NotificationProvider{item}
			return nil
		}
		enabledOnly := true
		list, _, listErr := tx.NotificationProviders().List(ctx, providersdomain.ListQuery{
			OrganizationID: delivery.OrganizationID,
			Page:           1,
			PageSize:       200,
			IsEnabled:      &enabledOnly,
		})
		if listErr != nil {
			return listErr
		}
		items = list
		return nil
	})
	if err != nil {
		return nil, err
	}

	// BE-B-3 纵深防御：任何路径写入的行都不得借用其他租户的凭据。
	for _, item := range items {
		if item == nil {
			continue
		}
		if item.OrganizationID != delivery.OrganizationID {
			return nil, apperrors.NewForbidden("notification provider organization mismatch")
		}
	}

	now := time.Now().UTC()
	candidates := selectProviderCandidates(items, delivery.Channel, w.Health, now, w.rand)
	if len(candidates) == 0 {
		if providerExistsForChannel(items, delivery.Channel) {
			return nil, errAllProvidersUnhealthy
		}
		return nil, apperrors.NewUnavailablef("no enabled notification provider for channel %s", delivery.Channel)
	}
	result := make([]*providersdomain.NotificationProvider, 0, len(candidates))
	for _, candidate := range candidates {
		result = append(result, candidate.Provider)
	}
	return result, nil
}

// providerExistsForChannel 判断「有该渠道的启用行，只是被健康/权重规则筛掉」。
func providerExistsForChannel(items []*providersdomain.NotificationProvider, channel Channel) bool {
	for _, item := range items {
		if item == nil || !item.IsEnabled {
			continue
		}
		if Channel(item.ProviderType) == channel {
			return true
		}
	}
	return false
}

func (w *Worker) rand(n int) int {
	if w.Rand != nil {
		return w.Rand(n)
	}
	return secureWeightedIntn(n)
}

// secureWeightedIntn 返回 [0,n) 的密码学安全伪随机整数，作为同优先级通知
// Provider 加权选择的默认随机源（gosec G404：math/rand 不是安全随机源）。
//
// 加权选择只影响流量分布、不是安全边界，因此采用 fail-closed 但不中断投递的
// 退化策略：n<=1 时唯一可选下标就是 0；crypto/rand 不可用（主流平台由
// getrandom/getentropy 支撑，实际不会发生）时确定性地返回 0，即选取首个候选，
// 而不是退回可预测的 math/rand。
func secureWeightedIntn(n int) int {
	if n <= 1 {
		return 0
	}
	v, err := cryptorand.Int(cryptorand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}

// providerMetadata 把 Provider 配置投影成适配器需要的元数据。
// 与旧 worker 保持一致：config 覆盖 accesstoken/webhookurl，Push MFA 的读取契约不受影响。
func providerMetadata(provider *providersdomain.NotificationProvider) map[string]any {
	metadata := make(map[string]any, len(provider.Config)+2)
	for key, value := range provider.Config {
		metadata[key] = value
	}
	if provider.WebhookURL != "" {
		metadata["webhook_url"] = provider.WebhookURL
	}
	if provider.AccessToken != "" {
		metadata["access_token"] = provider.AccessToken
	}
	return metadata
}

// ─── 状态收敛（均带 fencing）─────────────────────────────────────────────

func (w *Worker) finishSent(ctx context.Context, delivery *domain.Delivery, fence domain.ClaimFence, messageID string) {
	ok, err := w.updateDelivery(ctx, func(repo domain.DeliveryRepository) (bool, error) {
		return repo.MarkSent(ctx, fence, messageID, time.Now().UTC())
	})
	if err != nil {
		w.logger.ErrorContext(ctx, "failed to mark notification delivery sent", "delivery_id", delivery.ID, "error", err)
		return
	}
	if !ok {
		w.logger.WarnContext(ctx, "notification delivery lease lost before confirming; result discarded",
			"delivery_id", delivery.ID)
		return
	}
	observeDelivery(delivery.Channel, domain.DeliverySent)
	observeQueueDepth(delivery.Channel, domain.DeliveryProcessing, -1)
	observeQueueDepth(delivery.Channel, domain.DeliverySent, 1)
	w.logger.InfoContext(ctx, "notification delivered",
		"delivery_id", delivery.ID,
		"channel", delivery.Channel,
		"recipient", delivery.RecipientMasked,
	)
}

func (w *Worker) finishRetry(ctx context.Context, delivery *domain.Delivery, fence domain.ClaimFence, availableAt time.Time, class ErrorClass, code, message string) {
	ok, err := w.updateDelivery(ctx, func(repo domain.DeliveryRepository) (bool, error) {
		return repo.MarkRetry(ctx, fence, availableAt, class, code, message)
	})
	if err != nil {
		w.logger.ErrorContext(ctx, "failed to mark notification delivery retry", "delivery_id", delivery.ID, "error", err)
		return
	}
	if !ok {
		w.logger.WarnContext(ctx, "notification delivery lease lost before retry; result discarded",
			"delivery_id", delivery.ID)
		return
	}
	observeDelivery(delivery.Channel, domain.DeliveryRetryWait)
	observeQueueDepth(delivery.Channel, domain.DeliveryProcessing, -1)
	observeQueueDepth(delivery.Channel, domain.DeliveryRetryWait, 1)
}

func (w *Worker) finishUnknown(ctx context.Context, delivery *domain.Delivery, fence domain.ClaimFence, class ErrorClass, code, message string) {
	ok, err := w.updateDelivery(ctx, func(repo domain.DeliveryRepository) (bool, error) {
		return repo.MarkUnknown(ctx, fence, class, code, message)
	})
	if err != nil {
		w.logger.ErrorContext(ctx, "failed to mark notification delivery unknown", "delivery_id", delivery.ID, "error", err)
		return
	}
	if !ok {
		return
	}
	observeDelivery(delivery.Channel, domain.DeliveryUnknown)
	observeQueueDepth(delivery.Channel, domain.DeliveryProcessing, -1)
	observeQueueDepth(delivery.Channel, domain.DeliveryUnknown, 1)
}

func (w *Worker) finishDead(ctx context.Context, delivery *domain.Delivery, class ErrorClass, code, message string) {
	ok, err := w.updateDelivery(ctx, func(repo domain.DeliveryRepository) (bool, error) {
		return repo.MarkDead(ctx, fenceFor(delivery, w.Owner), class, code, message, time.Now().UTC())
	})
	if err != nil {
		w.logger.ErrorContext(ctx, "failed to mark notification delivery dead", "delivery_id", delivery.ID, "error", err)
		return
	}
	if !ok {
		return
	}
	observeDelivery(delivery.Channel, domain.DeliveryDead)
	observeQueueDepth(delivery.Channel, domain.DeliveryProcessing, -1)
	observeQueueDepth(delivery.Channel, domain.DeliveryDead, 1)
	observeDeadLetter(delivery.Channel, class)
	w.logger.ErrorContext(ctx, "notification delivery dead-lettered",
		"delivery_id", delivery.ID,
		"channel", delivery.Channel,
		"error_class", class,
		"code", code,
	)
}

func fenceFor(delivery *domain.Delivery, owner string) domain.ClaimFence {
	return domain.ClaimFence{ID: delivery.ID, Owner: owner, Revision: delivery.Revision}
}

// updateDelivery 在系统作用域事务内执行一次带 fencing 的状态更新。
func (w *Worker) updateDelivery(ctx context.Context, fn func(domain.DeliveryRepository) (bool, error)) (bool, error) {
	var ok bool
	err := w.withSystemTx(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		core, asserted := tx.(appuow.NotificationCoreUoW)
		if !asserted {
			return apperrors.NewInternalf("unit of work %T does not expose notification ledger", tx)
		}
		result, updateErr := fn(core.NotificationDeliveries())
		ok = result
		return updateErr
	})
	return ok, err
}

// recordAttempt 追加一次尝试明细（best effort：明细失败不改变投递结论）。
func (w *Worker) recordAttempt(
	ctx context.Context,
	delivery *domain.Delivery,
	attemptNo int,
	provider *providersdomain.NotificationProvider,
	status DeliveryStatus,
	class ErrorClass,
	latency time.Duration,
) {
	attempt := &domain.Attempt{
		ID:             uuid.NewString(),
		OrganizationID: delivery.OrganizationID,
		DeliveryID:     delivery.ID,
		AttemptNo:      attemptNo,
		ProviderID:     provider.ID,
		ProviderKind:   provider.ProviderType,
		Status:         status,
		ErrorClass:     class,
		LatencyMS:      int(latency.Milliseconds()),
		CreatedAt:      time.Now().UTC(),
	}
	_ = w.withSystemTx(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		core, ok := tx.(appuow.NotificationCoreUoW)
		if !ok {
			return nil
		}
		if err := core.NotificationDeliveries().AddAttempt(ctx, attempt); err != nil {
			w.logger.WarnContext(ctx, "failed to record notification delivery attempt",
				"delivery_id", delivery.ID, "attempt", attemptNo, "error", err)
		}
		return nil
	})
}

// classifySendError 把发送错误映射为失败分类。
//
//	永久：4xx（除 408/429）—— 地址非法、模板被拒、鉴权失败重试无益
//	限流：429
//	临时：5xx 与未分类错误
//	未知：超时/取消 —— 请求可能已送达，不能立刻重发
func classifySendError(err error) (ErrorClass, string) {
	if err == nil {
		return "", ""
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return ErrorClassUnknown, "timeout"
	}
	var appErr *apperrors.Error
	if errors.As(err, &appErr) {
		switch status := appErr.HTTPStatus(); {
		case status == 429:
			return ErrorClassRateLimited, "rate_limited"
		case status == 408:
			return ErrorClassTransient, "timeout"
		case status >= 400 && status < 500:
			return ErrorClassPermanent, fmt.Sprintf("http_%d", status)
		case status >= 500:
			return ErrorClassTransient, fmt.Sprintf("http_%d", status)
		}
	}
	return ErrorClassTransient, "provider_error"
}
