package usernotifications

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

func TestDedupeUserIDs(t *testing.T) {
	got := dedupeUserIDs([]string{" u1 ", "u2", "u1", "", "  "})
	if len(got) != 2 || got[0] != "u1" || got[1] != "u2" {
		t.Fatalf("dedupeUserIDs = %#v, want [u1 u2]", got)
	}
}

func TestBroadcastRejectsInvalidInput(t *testing.T) {
	service := Service{}
	ctx := context.Background()

	if _, err := service.Broadcast(ctx, BroadcastCommand{UserIDs: []string{"u1"}}); err == nil {
		t.Fatal("empty title must be rejected")
	}
	if _, err := service.Broadcast(ctx, BroadcastCommand{Title: "t", Category: "nope", UserIDs: []string{"u1"}}); err == nil {
		t.Fatal("unknown category must be rejected")
	}
	if _, err := service.Broadcast(ctx, BroadcastCommand{Title: "t", Category: "system"}); err == nil {
		t.Fatal("empty recipients must be rejected")
	}
	overLimit := make([]string, broadcastMaxRecipients+1)
	for i := range overLimit {
		overLimit[i] = fmt.Sprintf("user-%d", i)
	}
	if _, err := service.Broadcast(ctx, BroadcastCommand{
		Title:    "t",
		Category: "system",
		UserIDs:  overLimit,
	}); err == nil || !strings.Contains(err.Error(), "too many recipients") {
		t.Fatalf("over-limit recipients error = %v, want too many recipients", err)
	}
}

func TestIsKnownCategory(t *testing.T) {
	for _, category := range []string{"system", "security", "business", "feedback", "announcement"} {
		if !isKnownCategory(category) {
			t.Fatalf("%q must be a known category", category)
		}
	}
	if isKnownCategory("other") {
		t.Fatal("unknown category accepted")
	}
}

func TestBroadcastPrefersExplicitContentOverRegistryTemplate(t *testing.T) {
	publisher := &recordingPublisher{}
	service := Service{
		Clock:     fixedClock{now: time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)},
		UUID:      platformuuid.V7Generator{},
		Publisher: publisher,
	}

	_, err := service.Broadcast(context.Background(), BroadcastCommand{
		OrganizationID: "org-1",
		UserIDs:        []string{"u1"},
		Category:       "system",
		Title:          "维护通知",
		Content:        "今晚 22:00 开始维护",
	})
	if err != nil {
		t.Fatalf("Broadcast() error = %v", err)
	}
	request := publisher.requests[0]
	if !request.PreferLegacy {
		t.Fatal("广播必须显式优先调用方文案，否则注册表模板会把文案渲染为空")
	}
	if request.Title != "维护通知" || request.Content != "今晚 22:00 开始维护" {
		t.Fatalf("broadcast title/content = %q / %q", request.Title, request.Content)
	}
	if request.InstanceID == "" {
		t.Fatal("广播发布必须携带事件实例标识")
	}
}

func TestBroadcastDerivesDeterministicNotificationIDs(t *testing.T) {
	publisher := &recordingPublisher{}
	service := Service{
		Clock:     fixedClock{now: time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)},
		UUID:      platformuuid.V7Generator{},
		Publisher: publisher,
	}
	ctx := context.Background()
	command := BroadcastCommand{
		OrganizationID:  "org-1",
		UserIDs:         []string{"u1", "u2"},
		Category:        "system",
		Title:           "维护",
		Content:         "今晚维护",
		IdempotencySeed: "evt-1",
	}
	first, err := service.Broadcast(ctx, command)
	if err != nil {
		t.Fatalf("Broadcast() error = %v", err)
	}
	if first.Delivered != 2 {
		t.Fatalf("delivered = %d, want 2", first.Delivered)
	}
	recorder := service.Publisher.(*recordingPublisher)
	keys := []string{recorder.requests[0].IdempotencyKey, recorder.requests[1].IdempotencyKey}
	if keys[0] == "" || keys[1] == "" || keys[0] == keys[1] {
		t.Fatalf("idempotency keys = %#v, want two non-empty distinct keys", keys)
	}

	// 同一 outbox 事件重投：相同 (seed, user) 必须得到相同幂等键。
	if _, err := service.Broadcast(ctx, command); err != nil {
		t.Fatalf("Broadcast() retry error = %v", err)
	}
	if got := recorder.requests[2].IdempotencyKey; got != keys[0] {
		t.Fatalf("retry key = %q, want %q", got, keys[0])
	}
}
