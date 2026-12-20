package notifications

import (
	"context"
	"errors"
	"strings"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	notificationdomain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformpagination "github.com/guliangiam/guliangiam/internal/platform/pagination"
)

// MarkNotificationRead acknowledges one notification.
//
// 列表接口 GET /api/v1/notifications 读的是投递台账（notification_deliveries），
// 而本接口历史上只写遗留 notifications 表。两条读路径各自的 id 都必须能在这里
// 生效，否则台账列表返回的 id 调用 mark-read 恒为 404，前端"已读"操作静默失效。
//
// 裁决顺序：
//  1. 台账命中 → 只处理个人收件箱：投递行带 user_notification_id 且 user_id 非空时，
//     在同一事务内把对应收件箱消息置为已读；没有关联收件箱（纯邮件/短信等外部渠道
//     投递）返回成功但不改任何状态——外部渠道没有"已读"概念，报错只会把一次合法
//     确认显示成失败。
//  2. 台账未命中（NotFound）→ 回落遗留 notifications 表，保持原有 404 语义：
//     台账与遗留表都没有该 id 才是 404，跨租户 id 与不存在的 id 依旧不可区分。
func (s Service) MarkNotificationRead(ctx context.Context, organizationID, id string) error {
	if err := requireOrganizationID(organizationID); err != nil {
		return err
	}
	handled, err := s.markLedgerDeliveryRead(ctx, organizationID, id)
	if err != nil {
		return err
	}
	if handled {
		return nil
	}
	// Settle ownership before the write: a foreign id and a missing id must be
	// indistinguishable to the caller.
	if _, err := s.UOW.Notifications().GetByIDForOrganization(ctx, id, organizationID); err != nil {
		return err
	}
	if err := s.UOW.Notifications().MarkSentForOrganization(ctx, id, organizationID); err != nil {
		return err
	}
	return nil
}

// markLedgerDeliveryRead 尝试把一条台账投递确认为已读，返回是否已由台账路径处理。
//
// handled=false 且 err=nil 表示"台账里没有这个 id"，调用方回落到遗留表。
func (s Service) markLedgerDeliveryRead(ctx context.Context, organizationID, id string) (bool, error) {
	scoped, ok := s.UOW.(appuow.NotificationCoreUoW)
	if !ok {
		// 组合根未接入台账（最小测试 fake / 历史部署形态）：遗留表就是唯一事实源，
		// 交给回落路径处理，而不是把一次已读确认变成 500。
		return false, nil
	}
	delivery, err := scoped.NotificationDeliveries().GetByID(ctx, organizationID, id)
	if err != nil {
		if isNotFound(err) {
			return false, nil
		}
		return false, err
	}
	inboxID := strings.TrimSpace(delivery.UserNotificationID)
	userID := strings.TrimSpace(delivery.UserID)
	if inboxID == "" || userID == "" {
		// 纯外部渠道投递没有收件箱行，也就没有可写的已读状态。
		return true, nil
	}
	at := s.Clock.Now()
	err = s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		inbox, ok := tx.(appuow.UserNotificationsUoW)
		if !ok {
			return apperrors.NewInternalf("unit of work %T does not expose user notifications", tx)
		}
		return inbox.UserNotifications().MarkRead(ctx, inboxID, organizationID, userID, true, at)
	})
	if err != nil {
		// 收件箱行已被用户删除时没有可写的已读状态，但投递归属已经确认；
		// 这里与"无关联收件箱"保持同一语义：确认成功、不改状态。
		if isNotFound(err) {
			return true, nil
		}
		return false, err
	}
	return true, nil
}

// isNotFound 判定平台错误码是否为 not_found（跨租户与缺失不可区分）。
func isNotFound(err error) bool {
	var appErr *apperrors.Error
	return errors.As(err, &appErr) && appErr.Code == apperrors.CodeNotFound
}

// MarkAllNotificationsRead marks all pending notifications as sent for an organization.
//
// The pending set is collected outside the transaction and then marked inside a
// single transaction:
//
//   - Collecting first keeps the page walk stable. Marking while paging would
//     shrink the `pending` filter under the walk, so the rows that shift from
//     page 2 to page 1 would be skipped.
//   - One transaction, not one per batch: a batch commit followed by a failure
//     leaves the earlier batches written while the caller receives an error,
//     and the retry cannot tell which rows were already processed. The cost is
//     a larger transaction, paid deliberately for all-or-nothing semantics.
//   - Retries are idempotent: MarkSent only sets status='sent' for the selected
//     ids, so re-running the whole call re-marks already-sent rows and finishes
//     the remaining ones.
//
// Notifications created after the collection are not part of this call; they
// remain pending and are handled by the next invocation.
//
// 作用域裁决：管理面批量已读只作用于遗留 notifications 表。个人收件箱
// （user_notifications）的批量已读需要 userID 上下文，管理面没有会话主体，
// 按 organization 批量改写会跨用户改别人的已读状态（越权）。因此这里刻意不碰
// 台账或收件箱；个人收件箱批量已读走 /api/v1/me/notifications/read-all。
func (s Service) MarkAllNotificationsRead(ctx context.Context, organizationID string) error {
	if err := requireOrganizationID(organizationID); err != nil {
		return err
	}

	items, err := platformpagination.CollectAll(func(page, pageSize int) ([]*notificationdomain.Notification, int64, error) {
		return s.UOW.Notifications().List(ctx, organizationID, "pending", "", page, pageSize)
	})
	if err != nil {
		return apperrors.WrapInternal(err, "list pending notifications")
	}
	if len(items) == 0 {
		return nil
	}

	return s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		repo := tx.Notifications()
		for _, item := range items {
			if err := repo.MarkSent(ctx, item.ID); err != nil {
				return apperrors.WrapInternalf(err, "mark notification %s read", item.ID)
			}
		}
		return nil
	})
}
