package usernotifications

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	uowmock "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	domain "github.com/guliangiam/guliangiam/internal/domain/usernotifications"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

var errRepo = errors.New("repo unavailable")

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type failingUUID struct{}

func (failingUUID) NewString() (string, error) { return "", errors.New("uuid failure") }

// fakeInboxRepo 记录调用参数并按字段返回结果，便于断言服务层是否正确下传租户/用户范围。
type fakeInboxRepo struct {
	err            error
	items          []*domain.Notification
	total          int64
	notification   *domain.Notification
	replies        []*domain.Reply
	prefs          []*domain.Preference
	bindings       []*domain.ChannelBinding
	lastFilter     domain.ListFilter
	lastRead       bool
	lastReadAt     time.Time
	lastCategory   string
	lastDeletedIDs []string
	createdReply   *domain.Reply
	upsertedPrefs  []*domain.Preference
	upsertedBind   *domain.ChannelBinding
	deletedBinding string
}

func (r *fakeInboxRepo) List(_ context.Context, _, _ string, filter domain.ListFilter) ([]*domain.Notification, int64, error) {
	r.lastFilter = filter
	return r.items, r.total, r.err
}

func (r *fakeInboxRepo) GetForUser(context.Context, string, string, string) (*domain.Notification, error) {
	if r.err != nil {
		return nil, r.err
	}
	return r.notification, nil
}

func (r *fakeInboxRepo) UnreadCount(context.Context, string, string) (int64, error) {
	return r.total, r.err
}

func (r *fakeInboxRepo) ExistsBySource(context.Context, string, string, string, string) (bool, error) {
	return false, r.err
}

func (r *fakeInboxRepo) Create(context.Context, *domain.Notification) error { return r.err }

func (r *fakeInboxRepo) MarkRead(_ context.Context, _, _, _ string, read bool, at time.Time) error {
	r.lastRead = read
	r.lastReadAt = at
	return r.err
}

func (r *fakeInboxRepo) MarkReadBatch(_ context.Context, ids []string, _, _ string, read bool, at time.Time) (int64, error) {
	r.lastRead = read
	r.lastReadAt = at
	return int64(len(ids)), r.err
}

func (r *fakeInboxRepo) MarkAllRead(_ context.Context, _, _, category string, at time.Time) (int64, error) {
	r.lastCategory = category
	r.lastReadAt = at
	return r.total, r.err
}

func (r *fakeInboxRepo) SoftDelete(context.Context, string, string, string, time.Time) error {
	return r.err
}

func (r *fakeInboxRepo) BatchSoftDelete(_ context.Context, ids []string, _, _ string, _ time.Time) (int64, error) {
	r.lastDeletedIDs = ids
	return r.total, r.err
}

func (r *fakeInboxRepo) ListReplies(context.Context, string, string, string) ([]*domain.Reply, error) {
	return r.replies, r.err
}

func (r *fakeInboxRepo) CreateReply(_ context.Context, reply *domain.Reply) error {
	r.createdReply = reply
	return r.err
}

func (r *fakeInboxRepo) ListPreferences(context.Context, string, string) ([]*domain.Preference, error) {
	return r.prefs, r.err
}

func (r *fakeInboxRepo) UpsertPreferences(_ context.Context, _, _ string, prefs []*domain.Preference) error {
	r.upsertedPrefs = prefs
	if r.err == nil {
		r.prefs = prefs
	}
	return r.err
}

func (r *fakeInboxRepo) ListChannelBindings(context.Context, string, string) ([]*domain.ChannelBinding, error) {
	return r.bindings, r.err
}

func (r *fakeInboxRepo) UpsertChannelBinding(_ context.Context, binding *domain.ChannelBinding) error {
	r.upsertedBind = binding
	return r.err
}

func (r *fakeInboxRepo) DeleteChannelBinding(_ context.Context, id, _, _ string) error {
	r.deletedBinding = id
	return r.err
}

// newInboxService 构造一个在事务内直接回放回调的 service：
// WithinTransaction → fn(ctx, uowMock) → uowMock.UserNotifications() → fake repo。
func newInboxService(t *testing.T, repo *fakeInboxRepo) (Service, time.Time) {
	t.Helper()
	ctrl := gomock.NewController(t)
	t.Cleanup(ctrl.Finish)

	tx := uowmock.NewMockUserNotificationsUoW(ctrl)
	tx.EXPECT().WithinTransaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
			return fn(ctx, tx)
		}).AnyTimes()
	tx.EXPECT().UserNotifications().Return(repo).AnyTimes()

	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	return Service{Clock: fixedClock{now: now}, UUID: platformuuid.V7Generator{}, UOW: tx}, now
}

func TestList_ValidationAndPagination(t *testing.T) {
	repo := &fakeInboxRepo{}
	svc, _ := newInboxService(t, repo)

	_, err := svc.List(context.Background(), ListQuery{UserID: "u1"})
	assert.Error(t, err, "缺少 organizationId 必须拒绝")
	_, err = svc.List(context.Background(), ListQuery{OrganizationID: "o1"})
	assert.Error(t, err, "缺少 userId 必须拒绝")
	_, err = svc.List(context.Background(), ListQuery{OrganizationID: "o1", UserID: "u1", Category: "unknown"})
	assert.Error(t, err, "未知分类必须拒绝")

	repo.items = []*domain.Notification{{ID: "n1", Category: string(domain.CategorySystem)}}
	repo.total = 1
	result, err := svc.List(context.Background(), ListQuery{OrganizationID: "o1", UserID: "u1", Page: -3, PageSize: 0})
	require.NoError(t, err)
	assert.Equal(t, 1, result.Page)
	assert.Equal(t, 20, result.PageSize)
	assert.Equal(t, domain.ListFilter{Page: 1, PageSize: 20}, repo.lastFilter)
	require.Len(t, result.Items, 1)
	assert.Equal(t, "n1", result.Items[0].ID)

	_, err = svc.List(context.Background(), ListQuery{OrganizationID: "o1", UserID: "u1", Page: 2, PageSize: 500})
	require.NoError(t, err)
	assert.Equal(t, 100, repo.lastFilter.PageSize, "pageSize 上限必须收敛到 100")
	assert.Equal(t, 2, repo.lastFilter.Page)

	repo.err = errRepo
	_, err = svc.List(context.Background(), ListQuery{OrganizationID: "o1", UserID: "u1"})
	assert.ErrorIs(t, err, errRepo)
}

// TestList_UnitOfWorkWithoutInbox：事务句柄不暴露 UserNotifications 时必须报错，
// 而不是在无租户上下文的情况下继续读收件箱。
func TestList_UnitOfWorkWithoutInbox(t *testing.T) {
	ctrl := gomock.NewController(t)
	t.Cleanup(ctrl.Finish)
	tx := uowmock.NewMockUnitOfWork(ctrl)
	uowMock := uowmock.NewMockUserNotificationsUoW(ctrl)
	uowMock.EXPECT().WithinTransaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
			// 故意传一个不含 UserNotifications() 的事务句柄。
			return fn(ctx, tx)
		})

	svc := Service{Clock: clock.SystemClock{}, UUID: platformuuid.V7Generator{}, UOW: uowMock}
	_, err := svc.List(context.Background(), ListQuery{OrganizationID: "o1", UserID: "u1"})
	assert.Error(t, err)
}

func TestUnreadCount(t *testing.T) {
	repo := &fakeInboxRepo{total: 7}
	svc, _ := newInboxService(t, repo)

	_, err := svc.UnreadCount(context.Background(), "", "u1")
	assert.Error(t, err)

	total, err := svc.UnreadCount(context.Background(), "o1", "u1")
	require.NoError(t, err)
	assert.Equal(t, int64(7), total)

	repo.err = errRepo
	_, err = svc.UnreadCount(context.Background(), "o1", "u1")
	assert.ErrorIs(t, err, errRepo)
}

func TestGet(t *testing.T) {
	repo := &fakeInboxRepo{notification: &domain.Notification{
		ID: "n1", Title: "t", AllowReply: true, SourceType: "alert", SourceID: stringPtr("s1"),
	}}
	svc, _ := newInboxService(t, repo)

	_, err := svc.Get(context.Background(), IDCommand{UserID: "u1", ID: "n1"})
	assert.Error(t, err)
	_, err = svc.Get(context.Background(), IDCommand{OrganizationID: "o1", UserID: "u1"})
	assert.Error(t, err)

	item, err := svc.Get(context.Background(), IDCommand{OrganizationID: "o1", UserID: "u1", ID: "n1"})
	require.NoError(t, err)
	assert.Equal(t, "n1", item.ID)
	assert.True(t, item.AllowReply)
	require.NotNil(t, item.SourceID)
	assert.Equal(t, "s1", *item.SourceID)

	repo.err = errRepo
	_, err = svc.Get(context.Background(), IDCommand{OrganizationID: "o1", UserID: "u1", ID: "n1"})
	assert.ErrorIs(t, err, errRepo)
}

func TestMarkRead(t *testing.T) {
	repo := &fakeInboxRepo{}
	svc, now := newInboxService(t, repo)

	err := svc.MarkRead(context.Background(), MarkReadCommand{OrganizationID: "o1", ID: "n1"})
	assert.Error(t, err)
	assert.Error(t, svc.MarkRead(context.Background(), MarkReadCommand{OrganizationID: "o1", UserID: "u1"}))

	require.NoError(t, svc.MarkRead(context.Background(), MarkReadCommand{OrganizationID: "o1", UserID: "u1", ID: "n1", Read: true}))
	assert.True(t, repo.lastRead)
	assert.Equal(t, now, repo.lastReadAt)

	repo.err = errRepo
	assert.ErrorIs(t, svc.MarkRead(context.Background(), MarkReadCommand{OrganizationID: "o1", UserID: "u1", ID: "n1"}), errRepo)
}

func TestMarkAllRead(t *testing.T) {
	repo := &fakeInboxRepo{total: 3}
	svc, now := newInboxService(t, repo)

	_, err := svc.MarkAllRead(context.Background(), MarkAllReadCommand{UserID: "u1"})
	assert.Error(t, err)
	_, err = svc.MarkAllRead(context.Background(), MarkAllReadCommand{OrganizationID: "o1", UserID: "u1", Category: "bogus"})
	assert.Error(t, err)

	affected, err := svc.MarkAllRead(context.Background(), MarkAllReadCommand{OrganizationID: "o1", UserID: "u1", Category: string(domain.CategorySecurity)})
	require.NoError(t, err)
	assert.Equal(t, int64(3), affected)
	assert.Equal(t, string(domain.CategorySecurity), repo.lastCategory)
	assert.Equal(t, now, repo.lastReadAt)

	repo.err = errRepo
	_, err = svc.MarkAllRead(context.Background(), MarkAllReadCommand{OrganizationID: "o1", UserID: "u1"})
	assert.ErrorIs(t, err, errRepo)
}

func TestDeleteAndBatchDelete(t *testing.T) {
	repo := &fakeInboxRepo{total: 2}
	svc, _ := newInboxService(t, repo)

	assert.Error(t, svc.Delete(context.Background(), IDCommand{OrganizationID: "o1", UserID: "u1"}))
	require.NoError(t, svc.Delete(context.Background(), IDCommand{OrganizationID: "o1", UserID: "u1", ID: "n1"}))

	_, err := svc.BatchDelete(context.Background(), BatchDeleteCommand{OrganizationID: "o1", UserID: "u1"})
	assert.Error(t, err)
	affected, err := svc.BatchDelete(context.Background(), BatchDeleteCommand{OrganizationID: "o1", UserID: "u1", IDs: []string{"n1", "n2"}})
	require.NoError(t, err)
	assert.Equal(t, int64(2), affected)
	assert.Equal(t, []string{"n1", "n2"}, repo.lastDeletedIDs)

	repo.err = errRepo
	_, err = svc.BatchDelete(context.Background(), BatchDeleteCommand{OrganizationID: "o1", UserID: "u1", IDs: []string{"n1"}})
	assert.ErrorIs(t, err, errRepo)
	assert.ErrorIs(t, svc.Delete(context.Background(), IDCommand{OrganizationID: "o1", UserID: "u1", ID: "n1"}), errRepo)
}

func TestListReplies(t *testing.T) {
	repo := &fakeInboxRepo{
		notification: &domain.Notification{ID: "n1"},
		replies:      []*domain.Reply{{ID: "r1", Content: "ok", UserID: "u1"}},
	}
	svc, _ := newInboxService(t, repo)

	_, err := svc.ListReplies(context.Background(), IDCommand{OrganizationID: "o1", UserID: "u1"})
	assert.Error(t, err)

	items, err := svc.ListReplies(context.Background(), IDCommand{OrganizationID: "o1", UserID: "u1", ID: "n1"})
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, "r1", items[0].ID)

	repo.err = errRepo
	_, err = svc.ListReplies(context.Background(), IDCommand{OrganizationID: "o1", UserID: "u1", ID: "n1"})
	assert.ErrorIs(t, err, errRepo)
}

func TestCreateReply(t *testing.T) {
	repo := &fakeInboxRepo{notification: &domain.Notification{ID: "n1", AllowReply: true}}
	svc, now := newInboxService(t, repo)

	_, err := svc.CreateReply(context.Background(), ReplyCommand{OrganizationID: "o1", UserID: "u1", Content: "x"})
	assert.Error(t, err)
	_, err = svc.CreateReply(context.Background(), ReplyCommand{OrganizationID: "o1", UserID: "u1", NotificationID: "n1", Content: "   "})
	assert.Error(t, err)
	_, err = svc.CreateReply(context.Background(), ReplyCommand{
		OrganizationID: "o1", UserID: "u1", NotificationID: "n1", Content: strings.Repeat("好", 4001),
	})
	assert.Error(t, err, "超过 4000 字符必须拒绝")

	reply, err := svc.CreateReply(context.Background(), ReplyCommand{
		OrganizationID: "o1", UserID: "u1", NotificationID: "n1", Content: "  已处理  ",
	})
	require.NoError(t, err)
	assert.Equal(t, "已处理", reply.Content, "内容必须去掉首尾空白")
	assert.Equal(t, now, reply.CreatedAt)
	require.NotNil(t, repo.createdReply)
	assert.Equal(t, "已处理", repo.createdReply.Content)

	repo.notification = &domain.Notification{ID: "n1", AllowReply: false}
	_, err = svc.CreateReply(context.Background(), ReplyCommand{OrganizationID: "o1", UserID: "u1", NotificationID: "n1", Content: "x"})
	assert.Error(t, err, "不允许回复的通知必须拒绝")

	repo.notification = &domain.Notification{ID: "n1", AllowReply: true}
	repo.err = errRepo
	_, err = svc.CreateReply(context.Background(), ReplyCommand{OrganizationID: "o1", UserID: "u1", NotificationID: "n1", Content: "x"})
	assert.ErrorIs(t, err, errRepo)

	svc.UUID = failingUUID{}
	repo.err = nil
	_, err = svc.CreateReply(context.Background(), ReplyCommand{OrganizationID: "o1", UserID: "u1", NotificationID: "n1", Content: "x"})
	assert.Error(t, err, "ID 生成失败必须透传")
}

func TestListPreferences(t *testing.T) {
	repo := &fakeInboxRepo{}
	svc, _ := newInboxService(t, repo)

	_, err := svc.ListPreferences(context.Background(), "", "u1")
	assert.Error(t, err)

	items, err := svc.ListPreferences(context.Background(), "o1", "u1")
	require.NoError(t, err)
	assert.Len(t, items, len(categoryOrder)*len(channelOrder))
	for _, item := range items {
		want := item.Channel == string(domain.ChannelInApp)
		assert.Equal(t, want, item.Enabled, "%s|%s 默认开关错误", item.Category, item.Channel)
	}

	// 已存储的覆盖值优先于默认值。
	repo.prefs = []*domain.Preference{{
		Category: string(domain.CategorySecurity), Channel: string(domain.ChannelEmail), Enabled: true,
	}}
	items, err = svc.ListPreferences(context.Background(), "o1", "u1")
	require.NoError(t, err)
	for _, item := range items {
		if item.Category == string(domain.CategorySecurity) && item.Channel == string(domain.ChannelEmail) {
			assert.True(t, item.Enabled, "存储的覆盖值必须生效")
		}
	}

	repo.err = errRepo
	_, err = svc.ListPreferences(context.Background(), "o1", "u1")
	assert.ErrorIs(t, err, errRepo)
}

func TestUpdatePreferences(t *testing.T) {
	repo := &fakeInboxRepo{}
	svc, now := newInboxService(t, repo)
	base := PreferencesCommand{OrganizationID: "o1", UserID: "u1"}

	_, err := svc.UpdatePreferences(context.Background(), base)
	assert.Error(t, err, "空偏好必须拒绝")

	cmd := base
	cmd.Preferences = []PreferenceDTO{{Category: "bogus", Channel: string(domain.ChannelEmail)}}
	_, err = svc.UpdatePreferences(context.Background(), cmd)
	assert.Error(t, err)

	cmd.Preferences = []PreferenceDTO{{Category: string(domain.CategorySystem), Channel: "bogus"}}
	_, err = svc.UpdatePreferences(context.Background(), cmd)
	assert.Error(t, err)

	cmd.Preferences = []PreferenceDTO{
		{Category: string(domain.CategorySystem), Channel: string(domain.ChannelEmail), Enabled: true},
		{Category: string(domain.CategorySystem), Channel: string(domain.ChannelEmail), Enabled: false},
	}
	_, err = svc.UpdatePreferences(context.Background(), cmd)
	assert.Error(t, err, "重复的 类目|渠道 组合必须拒绝")

	cmd.Preferences = []PreferenceDTO{{Category: string(domain.CategorySystem), Channel: string(domain.ChannelEmail), Enabled: true}}
	items, err := svc.UpdatePreferences(context.Background(), cmd)
	require.NoError(t, err)
	require.Len(t, repo.upsertedPrefs, 1)
	assert.Equal(t, now, repo.upsertedPrefs[0].CreatedAt)
	assert.Equal(t, "o1", repo.upsertedPrefs[0].OrganizationID)
	assert.Len(t, items, len(categoryOrder)*len(channelOrder), "更新后必须回读完整矩阵")

	svc.UUID = failingUUID{}
	_, err = svc.UpdatePreferences(context.Background(), cmd)
	assert.Error(t, err)

	svc.UUID = platformuuid.V7Generator{}
	repo.err = errRepo
	_, err = svc.UpdatePreferences(context.Background(), cmd)
	assert.ErrorIs(t, err, errRepo)
}

func TestChannelBindings(t *testing.T) {
	repo := &fakeInboxRepo{bindings: []*domain.ChannelBinding{{ID: "b1", Channel: "wecom_app"}}}
	svc, now := newInboxService(t, repo)

	_, err := svc.ListChannelBindings(context.Background(), "o1", "")
	assert.Error(t, err)
	items, err := svc.ListChannelBindings(context.Background(), "o1", "u1")
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, "b1", items[0].ID)

	base := ChannelBindingCommand{OrganizationID: "o1", UserID: "u1"}
	_, err = svc.UpsertChannelBinding(context.Background(), base)
	assert.Error(t, err, "普通渠道不支持自助绑定")

	cmd := base
	cmd.Channel = string(domain.ChannelWeComApp)
	_, err = svc.UpsertChannelBinding(context.Background(), cmd)
	assert.Error(t, err, "externalId 为空必须拒绝")

	cmd.ExternalID = "  wx-123  "
	binding, err := svc.UpsertChannelBinding(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, "wx-123", binding.ExternalID, "externalId 必须去空白")
	assert.True(t, binding.Verified, "verified 由服务端声明，不采信客户端")
	assert.Equal(t, now, binding.CreatedAt)
	require.NotNil(t, repo.upsertedBind)

	assert.Error(t, svc.DeleteChannelBinding(context.Background(), IDCommand{OrganizationID: "o1", UserID: "u1"}))
	require.NoError(t, svc.DeleteChannelBinding(context.Background(), IDCommand{OrganizationID: "o1", UserID: "u1", ID: "b1"}))
	assert.Equal(t, "b1", repo.deletedBinding)

	svc.UUID = failingUUID{}
	_, err = svc.UpsertChannelBinding(context.Background(), cmd)
	assert.Error(t, err)

	repo.err = errRepo
	assert.ErrorIs(t, svc.DeleteChannelBinding(context.Background(), IDCommand{OrganizationID: "o1", UserID: "u1", ID: "b1"}), errRepo)
	_, err = svc.ListChannelBindings(context.Background(), "o1", "u1")
	assert.ErrorIs(t, err, errRepo)
}

// TestToDTO_FieldMapping：DTO 投影必须完整保留可空字段与时间戳。
func TestToDTO_FieldMapping(t *testing.T) {
	readAt := time.Date(2026, 12, 19, 1, 2, 3, 0, time.UTC)
	created := readAt.Add(-time.Hour)
	dto := toNotificationDTO(&domain.Notification{
		ID: "n1", Category: "system", EventType: "e", Title: "t", Content: "c",
		Link: "/x", SourceType: "alert", SourceID: stringPtr("s1"), AllowReply: true,
		IsRead: true, ReadAt: &readAt, CreatedAt: created,
	})
	assert.Equal(t, "n1", dto.ID)
	assert.Equal(t, "e", dto.EventType)
	assert.True(t, dto.IsRead)
	require.NotNil(t, dto.ReadAt)
	assert.Equal(t, readAt, *dto.ReadAt)
	assert.Equal(t, created, dto.CreatedAt)

	reply := toReplyDTO(&domain.Reply{ID: "r1", Content: "c", UserID: "u1", CreatedAt: created})
	assert.Equal(t, ReplyDTO{ID: "r1", Content: "c", UserID: "u1", CreatedAt: created}, reply)

	binding := toChannelBindingDTO(&domain.ChannelBinding{
		ID: "b1", Channel: "wecom_app", ExternalID: "wx", Verified: true, CreatedAt: created,
	})
	assert.Equal(t, ChannelBindingDTO{
		ID: "b1", Channel: "wecom_app", ExternalID: "wx", Verified: true, CreatedAt: created,
	}, binding)
}

func stringPtr(v string) *string { return &v }
