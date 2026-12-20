package notifications

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	uowmock "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	nmock "github.com/guliangiam/guliangiam/internal/domain/notifications/mock"
	usernotifications "github.com/guliangiam/guliangiam/internal/domain/usernotifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// fixedClock 让断言能锁定写入的 read_at。
type fixedClock struct{ at time.Time }

func (c fixedClock) Now() time.Time { return c.at }

// ledgerDeliveryRepo 用嵌入接口只实现被测方法：其余台账方法被调用即 panic，
// 从而证明 mark-read 只做了一次按租户的 GetByID。
type ledgerDeliveryRepo struct {
	domain.DeliveryRepository
	delivery *domain.Delivery
	err      error
	gets     int
	lastOrg  string
	lastID   string
}

func (r *ledgerDeliveryRepo) GetByID(_ context.Context, organizationID, id string) (*domain.Delivery, error) {
	r.gets++
	r.lastOrg = organizationID
	r.lastID = id
	if r.err != nil {
		return nil, r.err
	}
	return r.delivery, nil
}

// inboxRepo 记录收件箱已读写入的参数；未实现的方法被调用即 panic。
type inboxRepo struct {
	usernotifications.Repository
	calls          int
	id             string
	organizationID string
	userID         string
	read           bool
	at             time.Time
	err            error
}

func (r *inboxRepo) MarkRead(_ context.Context, id, organizationID, userID string, read bool, at time.Time) error {
	r.calls++
	r.id = id
	r.organizationID = organizationID
	r.userID = userID
	r.read = read
	r.at = at
	return r.err
}

// compatUoW 同时具备 InfraUoW（遗留表路径）与台账/收件箱两个窄能力，
// 与组合根里的真实 UoW 形态一致；嵌套接口嵌入避免为 InfraUoW 的
// 全部仓储访问器手写桩。
type compatUoW struct {
	appuow.UnitOfWork
	base         *uowmock.MockUnitOfWork
	deliveries   domain.DeliveryRepository
	inbox        usernotifications.Repository
	transactions int
}

func newCompatUoW(ctrl *gomock.Controller, deliveries domain.DeliveryRepository, inbox usernotifications.Repository) *compatUoW {
	base := uowmock.NewMockUnitOfWork(ctrl)
	return &compatUoW{
		UnitOfWork: base,
		base:       base,
		deliveries: deliveries,
		inbox:      inbox,
	}
}

func (u *compatUoW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	u.transactions++
	return fn(ctx, u)
}

func (u *compatUoW) NotificationEvents() domain.EventRepository { return nil }

func (u *compatUoW) NotificationDeliveries() domain.DeliveryRepository { return u.deliveries }

func (u *compatUoW) NotificationTemplates() domain.TemplateRepository { return nil }

func (u *compatUoW) NotificationPolicies() domain.PolicyRepository { return nil }

func (u *compatUoW) NotificationSuppressions() domain.SuppressionRepository { return nil }

func (u *compatUoW) NotificationEventPreferences() domain.EventPreferenceRepository {
	return nil
}

func (u *compatUoW) UserNotifications() usernotifications.Repository { return u.inbox }

// 台账 id 命中且投递行关联收件箱：必须按投递行的 user_id 在同一事务内把
// 收件箱消息置为已读，否则列表页返回的 id 调 mark-read 会 404。
func TestMarkNotificationRead_LedgerHitMarksLinkedInboxMessage(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	now := time.Date(2026, 12, 20, 10, 30, 0, 0, time.UTC)
	deliveries := &ledgerDeliveryRepo{delivery: &domain.Delivery{
		ID:                 "delivery-1",
		OrganizationID:     "org-1",
		UserID:             "user-1",
		UserNotificationID: "inbox-1",
		Channel:            ChannelInApp,
	}}
	inbox := &inboxRepo{}
	uow := newCompatUoW(ctrl, deliveries, inbox)

	svc := Service{Clock: fixedClock{at: now}, UOW: uow}
	require.NoError(t, svc.MarkNotificationRead(context.Background(), "org-1", "delivery-1"))

	assert.Equal(t, 1, deliveries.gets)
	assert.Equal(t, "org-1", deliveries.lastOrg, "ledger lookup must stay tenant-scoped")
	assert.Equal(t, "delivery-1", deliveries.lastID)
	assert.Equal(t, 1, inbox.calls, "the linked inbox message must be marked read")
	assert.Equal(t, "inbox-1", inbox.id)
	assert.Equal(t, "org-1", inbox.organizationID)
	assert.Equal(t, "user-1", inbox.userID)
	assert.True(t, inbox.read)
	assert.Equal(t, now, inbox.at, "read_at must come from the injected clock")
	assert.Equal(t, 1, uow.transactions, "the inbox write must run inside one transaction")
}

// 台账 id 命中但投递只走外部渠道（无收件箱关联）：确认成功且不改任何状态。
// 外部渠道没有"已读"概念，报错只会把一次合法确认显示成失败。
func TestMarkNotificationRead_LedgerHitWithoutInboxLinkIsNoop(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	deliveries := &ledgerDeliveryRepo{delivery: &domain.Delivery{
		ID:             "delivery-2",
		OrganizationID: "org-1",
		UserID:         "user-1",
		Channel:        ChannelEmail,
	}}
	inbox := &inboxRepo{}
	uow := newCompatUoW(ctrl, deliveries, inbox)

	svc := Service{Clock: fixedClock{at: time.Now()}, UOW: uow}
	require.NoError(t, svc.MarkNotificationRead(context.Background(), "org-1", "delivery-2"))

	assert.Equal(t, 1, deliveries.gets)
	assert.Zero(t, inbox.calls, "an email-only delivery has no read state to change")
	assert.Zero(t, uow.transactions, "no write means no transaction")
}

// 台账未命中：回落到遗留 notifications 表，仍调用租户级 MarkSent。
func TestMarkNotificationRead_LegacyFallbackStillMarksSent(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	legacy := nmock.NewMockRepository(ctrl)
	legacy.EXPECT().GetByIDForOrganization(gomock.Any(), "legacy-1", "org-1").Return(
		&domain.Notification{ID: "legacy-1", OrganizationID: "org-1", Status: "pending"}, nil)
	legacy.EXPECT().MarkSentForOrganization(gomock.Any(), "legacy-1", "org-1").Return(nil).Times(1)

	inbox := &inboxRepo{}
	uow := newCompatUoW(ctrl, &ledgerDeliveryRepo{err: apperrors.NewNotFound("notification not found")}, inbox)
	uow.base.EXPECT().Notifications().Return(legacy).AnyTimes()

	svc := Service{Clock: fixedClock{at: time.Now()}, UOW: uow}
	require.NoError(t, svc.MarkNotificationRead(context.Background(), "org-1", "legacy-1"))

	assert.Zero(t, inbox.calls, "the legacy fallback must not touch the inbox")
}

// 台账与遗留表都没有该 id：保持原有 404 语义，且不写任何一处。
func TestMarkNotificationRead_NotFoundInBothSources(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	legacy := nmock.NewMockRepository(ctrl)
	legacy.EXPECT().GetByIDForOrganization(gomock.Any(), "missing", "org-1").Return(
		nil, apperrors.NewNotFound("notification not found"))

	inbox := &inboxRepo{}
	uow := newCompatUoW(ctrl, &ledgerDeliveryRepo{err: apperrors.NewNotFound("notification not found")}, inbox)
	uow.base.EXPECT().Notifications().Return(legacy).AnyTimes()

	svc := Service{Clock: fixedClock{at: time.Now()}, UOW: uow}
	err := svc.MarkNotificationRead(context.Background(), "org-1", "missing")

	require.Error(t, err)
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
	assert.Zero(t, inbox.calls)
}

// 组合根未接入台账（只实现 InfraUoW）时，遗留表仍是唯一事实源：
// 旧路径必须继续可用，不能被一次能力断言失败变成 500。
func TestMarkNotificationRead_WithoutLedgerCapabilityFallsBackToLegacy(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	legacy := nmock.NewMockRepository(ctrl)
	legacy.EXPECT().GetByIDForOrganization(gomock.Any(), "legacy-2", "org-1").Return(
		&domain.Notification{ID: "legacy-2", OrganizationID: "org-1", Status: "pending"}, nil)
	legacy.EXPECT().MarkSentForOrganization(gomock.Any(), "legacy-2", "org-1").Return(nil).Times(1)

	uow := uowmock.NewAuditUnitOfWork(ctrl)
	uow.EXPECT().Notifications().Return(legacy).AnyTimes()

	svc := Service{Clock: fixedClock{at: time.Now()}, UOW: uow}
	require.NoError(t, svc.MarkNotificationRead(context.Background(), "org-1", "legacy-2"))
}
