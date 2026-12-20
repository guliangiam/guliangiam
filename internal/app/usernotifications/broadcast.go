package usernotifications

import (
	"context"
	"strings"

	"github.com/google/uuid"

	domain "github.com/guliangiam/guliangiam/internal/domain/usernotifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// broadcastEventNamespace 为 outbox 驱动的广播派生确定性收件箱 ID：Worker 重投
// 同一条事件时，同一收件人只会命中一次发布幂等，不会产生第二条通知事实。
var broadcastEventNamespace = uuid.MustParse("d9b0c4f2-1f5d-4a54-9a2b-8f6d3c7e51b4")

// BroadcastCommand sends one administrator-authored message to a set of users.
// Each recipient gets an independent inbox row (and its own external-channel
// fan-out), so read state, replies and deletion stay per-user.
type BroadcastCommand struct {
	OrganizationID string
	UserIDs        []string
	Category       string
	Title          string
	Content        string
	Link           string
	AllowReply     bool
	// IdempotencySeed 非空时按 (seed, userID) 派生每条收件箱记录的幂等键，
	// 供 outbox 重投场景使用；管理面同步调用保持为空。
	IdempotencySeed string
}

// BroadcastResult reports per-recipient outcomes. Partial failure is not an
// error: the caller sees exactly which recipients were skipped.
type BroadcastResult struct {
	Delivered int      `json:"delivered"`
	Failed    int      `json:"failed"`
	FailedIDs []string `json:"failedUserIds,omitempty"`
}

const broadcastMaxRecipients = 500

// Broadcast validates the message once and publishes it to every recipient.
func (s Service) Broadcast(ctx context.Context, command BroadcastCommand) (BroadcastResult, error) {
	if strings.TrimSpace(command.Title) == "" {
		return BroadcastResult{}, apperrors.NewInvalidArgument("title is required")
	}
	if !isKnownCategory(command.Category) {
		return BroadcastResult{}, apperrors.NewInvalidArgument("unknown notification category")
	}
	recipients := dedupeUserIDs(command.UserIDs)
	if len(recipients) == 0 {
		return BroadcastResult{}, apperrors.NewInvalidArgument("at least one userId is required")
	}
	if len(recipients) > broadcastMaxRecipients {
		return BroadcastResult{}, apperrors.NewInvalidArgument("too many recipients (max 500)")
	}

	result := BroadcastResult{}
	for _, userID := range recipients {
		notificationID := ""
		if seed := strings.TrimSpace(command.IdempotencySeed); seed != "" {
			notificationID = uuid.NewSHA1(broadcastEventNamespace, []byte(seed+":"+userID)).String()
		}
		_, err := s.Publish(ctx, PublishCommand{
			NotificationID: notificationID,
			OrganizationID: command.OrganizationID,
			UserID:         userID,
			Category:       command.Category,
			EventType:      "notifications.broadcast.sent",
			Title:          command.Title,
			Content:        command.Content,
			Link:           command.Link,
			SourceType:     "broadcast",
			AllowReply:     command.AllowReply,
			// 管理员显式撰稿：文案必须优先于注册表模板，否则模板按缺失变量
			// 渲染出空标题/空正文（同步广播与 outbox 广播共用此路径）。
			PreferLegacy: true,
		})
		if err != nil {
			result.Failed++
			result.FailedIDs = append(result.FailedIDs, userID)
			continue
		}
		result.Delivered++
	}
	return result, nil
}

func isKnownCategory(category string) bool {
	switch domain.Category(category) {
	case domain.CategorySystem, domain.CategorySecurity, domain.CategoryBusiness,
		domain.CategoryFeedback, domain.CategoryAnnouncement:
		return true
	default:
		return false
	}
}

func dedupeUserIDs(ids []string) []string {
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}
