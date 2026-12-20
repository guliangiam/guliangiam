package notifications

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	uowmock "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	nmock "github.com/guliangiam/guliangiam/internal/domain/notifications/mock"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
)

// 旧历史读取兼容：遗留行必须以 RenderSource=legacy 暴露，收件人只出掩码，
// 且 keyword 恒为空（绝不把 recipient 当搜索键）。
func TestListLegacyNotifications_MasksRecipientAndNeverForwardsKeyword(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	created := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	updated := created.Add(time.Hour)

	uow := uowmock.NewAuditUnitOfWork(ctrl)
	repo := nmock.NewMockRepository(ctrl)
	uow.EXPECT().Notifications().Return(repo).AnyTimes()

	var capturedKeyword string
	var capturedOrg, capturedStatus string
	var capturedPage, capturedPageSize int
	repo.EXPECT().List(gomock.Any(), "org-1", "sent", gomock.Any(), 2, 20).DoAndReturn(
		func(_ context.Context, organizationID, status, keyword string, page, pageSize int) ([]*domain.Notification, int64, error) {
			capturedOrg, capturedStatus, capturedKeyword = organizationID, status, keyword
			capturedPage, capturedPageSize = page, pageSize
			return []*domain.Notification{
				{
					ID:             "legacy-email",
					OrganizationID: "org-1",
					Channel:        "email",
					Recipient:      "alice@example.com",
					Subject:        "账户安全提醒",
					Content:        "请及时修改密码",
					Status:         "sent",
					CreatedAt:      created,
					UpdatedAt:      updated,
				},
				{
					ID:             "legacy-sms",
					OrganizationID: "org-1",
					Channel:        "sms",
					Recipient:      "+8613800001234",
					Subject:        "验证码",
					Content:        "验证码 123456",
					Status:         "sent",
					CreatedAt:      created,
					UpdatedAt:      updated,
				},
				{
					ID:             "legacy-no-recipient",
					OrganizationID: "org-1",
					Channel:        "email",
					Subject:        "无收件人记录",
					Content:        "历史脏数据",
					Status:         "failed",
					CreatedAt:      created,
					UpdatedAt:      updated,
				},
			}, int64(3), nil
		}).Times(1)

	svc := Service{Clock: clock.SystemClock{}, UOW: uow}
	items, total, err := svc.ListLegacyNotifications(context.Background(), ListNotificationsQuery{
		OrganizationID: "org-1",
		Status:         "sent",
		Page:           2,
		PageSize:       20,
	})
	require.NoError(t, err)
	require.Equal(t, int64(3), total)
	require.Len(t, items, 3)

	assert.Equal(t, "org-1", capturedOrg)
	assert.Equal(t, "sent", capturedStatus)
	assert.Equal(t, 2, capturedPage)
	assert.Equal(t, 20, capturedPageSize)
	assert.Equal(t, "", capturedKeyword, "keyword must never be forwarded: recipient is not a search key")

	for _, item := range items {
		assert.Equal(t, "legacy", item.RenderSource)
	}

	email := items[0]
	assert.Equal(t, "legacy-email", email.ID)
	assert.Equal(t, "sent", email.Status, "legacy status must be passed through unchanged")
	assert.Equal(t, created, email.CreatedAt)
	assert.Equal(t, updated, email.UpdatedAt)
	assert.True(t, email.RecipientSet)
	assert.NotEqual(t, "alice@example.com", email.RecipientMasked)
	assert.NotContains(t, email.RecipientMasked, "alice")

	sms := items[1]
	assert.True(t, sms.RecipientSet)
	assert.NotEqual(t, "+8613800001234", sms.RecipientMasked)
	assert.Contains(t, sms.RecipientMasked, "*")

	empty := items[2]
	assert.False(t, empty.RecipientSet, "an empty recipient must not report a mask")
	assert.Empty(t, empty.RecipientMasked)

	// 整份 DTO 序列化后都不得出现收件人原文（含 metadata 之外的任何字段）。
	payload, err := json.Marshal(items)
	require.NoError(t, err)
	body := string(payload)
	assert.False(t, strings.Contains(body, "alice@example.com"), "plaintext email leaked: %s", body)
	assert.False(t, strings.Contains(body, "+8613800001234"), "plaintext phone leaked: %s", body)
}

// 空租户必须在读库前拒绝：List 把空 organization 当"不过滤"，
// 会跨租户返回历史通知。
func TestListLegacyNotifications_EmptyOrganizationRejected(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	svc := Service{Clock: clock.SystemClock{}, UOW: uowmock.NewAuditUnitOfWork(ctrl)}
	_, _, err := svc.ListLegacyNotifications(context.Background(), ListNotificationsQuery{OrganizationID: " "})
	require.Error(t, err)
}
