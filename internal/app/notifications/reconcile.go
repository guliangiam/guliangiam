package notifications

import (
	"context"
	"log/slog"
	"sync"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/recover"
)

// unknown 投递对账（DES-017 §7）：把「结果未知」的投递收敛为可见、可告警的事实。
//
// 一期的处置口径是**只读对账**，刻意不做自动收口：
//   - 不重发：unknown 意味着请求可能已经送达上游，「重发」等于重复触达用户；
//   - 不把 unknown 改写成 sent / dead：前者是伪造投递成功，后者会掩盖从未确认的事实，
//     两者都会让台账不再可信。
//
// 因此本任务只做三件事：按阈值捞出超期 unknown、打结构化日志留痕、计数供告警。
// 真实重放走既有 `Requeue` 与管理面 API（人工确认后执行），本文件不提供重放入口。
const (
	reconcilerDefaultInterval   = 5 * time.Minute
	reconcilerDefaultStaleAfter = 15 * time.Minute
	reconcilerDefaultLimit      = 100

	// ReconcileActionStale 表示一条超期 unknown 已被对账发现并留痕。
	ReconcileActionStale = "stale"
	// ReconcileActionError 表示对账遇到无法人工定位的行（缺失主键等），需要人工排查。
	ReconcileActionError = "error"
)

// Reconciled 是一轮对账的结果计数。
type Reconciled struct {
	// Stale 是本轮发现的超期 unknown 投递数。
	Stale int
	// Errors 是本轮无法正常留痕的异常行数（需要人工介入）。
	Errors int
}

// Reconciler 定期扫描超期 unknown 投递并留痕告警。
//
// 与 Worker 的差异：这里不领取租约、不改台账状态，因此不需要 fencing，
// 只要求读写走系统作用域事务（notifications 为 FORCE RLS 表）。
type Reconciler struct {
	UOW        appuow.UnitOfWork
	Interval   time.Duration
	StaleAfter time.Duration
	Limit      int
	Logger     *slog.Logger

	// systemTx 由组合根注入：在系统作用域事务内执行 RLS 表读取。
	// nil 表示直连（单测路径）；生产装配必须注入（DEF-35）。
	systemTx func(context.Context, func(context.Context, appuow.UnitOfWork) error) error

	mu      sync.Mutex
	running bool
	stopCh  chan struct{}
	ctx     context.Context
	cancel  context.CancelFunc
}

// NewReconciler 构造 unknown 投递对账任务。
func NewReconciler(uow appuow.UnitOfWork, logger *slog.Logger) *Reconciler {
	return &Reconciler{
		UOW:        uow,
		Interval:   reconcilerDefaultInterval,
		StaleAfter: reconcilerDefaultStaleAfter,
		Limit:      reconcilerDefaultLimit,
		Logger:     logger,
		stopCh:     make(chan struct{}),
	}
}

// SetSystemTxRunner 注入系统作用域事务执行器（生产装配使用；单测可不注入）。
func (r *Reconciler) SetSystemTxRunner(runner func(context.Context, func(context.Context, appuow.UnitOfWork) error) error) {
	if runner != nil {
		r.systemTx = runner
	}
}

func (r *Reconciler) withSystemTx(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	if r.systemTx == nil {
		return fn(ctx, r.UOW)
	}
	return r.systemTx(ctx, fn)
}

func (r *Reconciler) logger() *slog.Logger {
	if r.Logger != nil {
		return r.Logger.With("component", "notification-reconciler")
	}
	return slog.Default().With("component", "notification-reconciler")
}

// Start 启动后台对账轮询，生命周期跟随传入 ctx（进程/workers ctx）。
// Start 不阻塞：对账在独立 goroutine 内按 Interval 执行。
func (r *Reconciler) Start(ctx context.Context) {
	r.mu.Lock()
	if r.running {
		r.mu.Unlock()
		return
	}
	r.running = true
	parent := ctx
	if parent == nil {
		parent = context.Background()
	}
	r.ctx, r.cancel = context.WithCancel(parent)
	r.stopCh = make(chan struct{})
	r.mu.Unlock()

	recover.SafeGo("notification-reconciler", r.run)
	r.logger().Info("notification unknown delivery reconciler started",
		"interval", r.interval(),
		"stale_after", r.staleAfter(),
		"limit", r.limit(),
	)
}

// Stop 优雅停止（ctx 已取消时等价幂等）。
func (r *Reconciler) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.running {
		return
	}
	if r.cancel != nil {
		r.cancel()
	}
	close(r.stopCh)
	r.running = false
	r.logger().Info("notification unknown delivery reconciler stopped")
}

func (r *Reconciler) run() {
	ticker := time.NewTicker(r.interval())
	defer ticker.Stop()

	r.reconcileRound()

	for {
		select {
		case <-r.stopCh:
			return
		case <-r.ctx.Done():
			return
		case <-ticker.C:
			r.reconcileRound()
		}
	}
}

func (r *Reconciler) reconcileRound() {
	roundCtx := r.ctx
	if roundCtx == nil {
		roundCtx = context.Background()
	}
	if ctxErr := roundCtx.Err(); ctxErr != nil {
		return
	}
	if _, err := r.RunOnce(roundCtx); err != nil {
		r.logger().ErrorContext(roundCtx, "notification unknown delivery reconciliation failed", "error", err)
	}
}

func (r *Reconciler) interval() time.Duration {
	if r.Interval <= 0 {
		return reconcilerDefaultInterval
	}
	return r.Interval
}

func (r *Reconciler) staleAfter() time.Duration {
	if r.StaleAfter <= 0 {
		return reconcilerDefaultStaleAfter
	}
	return r.StaleAfter
}

func (r *Reconciler) limit() int {
	if r.Limit <= 0 {
		return reconcilerDefaultLimit
	}
	return r.Limit
}

// RunOnce 执行一轮对账：捞出超期 unknown 并逐条留痕（不重发、不改状态）。
func (r *Reconciler) RunOnce(ctx context.Context) (Reconciled, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	cutoff := time.Now().UTC().Add(-r.staleAfter())
	limit := r.limit()

	var stale []*domain.Delivery
	err := r.withSystemTx(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		core, ok := tx.(appuow.NotificationCoreUoW)
		if !ok {
			return apperrors.NewInternalf("unit of work %T does not expose notification ledger", tx)
		}
		items, listErr := core.NotificationDeliveries().ListStaleUnknown(ctx, cutoff, limit)
		if listErr != nil {
			return listErr
		}
		stale = items
		return nil
	})
	if err != nil {
		return Reconciled{}, err
	}

	result := Reconciled{}
	logger := r.logger()
	for _, delivery := range stale {
		if delivery == nil || delivery.ID == "" {
			// 缺失主键的 unknown 行无法被人工定位或重放，单独计数以免被 stale 淹没。
			result.Errors++
			observeUnknownReconciled(ReconcileActionError)
			logger.ErrorContext(ctx, "notification delivery outcome unknown without ledger identity",
				"channel", channelLabel(delivery),
				"stale_after", r.staleAfter().String(),
			)
			continue
		}
		result.Stale++
		observeUnknownReconciled(ReconcileActionStale)
		// 收件人只输出掩码：交付台账在库内以 recipient_enc + recipient_masked 落盘，
		// 明文仅存在于内存，禁止进入日志（AGENTS 不变量 5）。
		logger.WarnContext(ctx, "notification delivery outcome still unknown after reconciliation",
			"delivery_id", delivery.ID,
			"channel", delivery.Channel,
			"error_code", delivery.LastErrorCode,
			"recipient_masked", delivery.RecipientMasked,
			"attempts", delivery.Attempts,
			"stale_after", r.staleAfter().String(),
		)
	}
	return result, nil
}

// channelLabel 为异常行提供低基数渠道标签（nil 行无法取渠道）。
func channelLabel(delivery *domain.Delivery) Channel {
	if delivery == nil {
		return ""
	}
	return delivery.Channel
}
