package usernotifications

import (
	"context"
	"testing"

	"github.com/guliangiam/guliangiam/internal/platform/outbox"
)

func TestPayloadStringFormatsNumbers(t *testing.T) {
	payload := decodePayload([]byte(`{"api_key_id":"key-1","current_value":1000,"limit_type":"tpm"}`))
	if payload == nil {
		t.Fatal("payload must decode")
	}
	if got := payloadString(payload, "api_key_id"); got != "key-1" {
		t.Fatalf("string payload = %q, want key-1", got)
	}
	// JSON 数字统一为 float64；整数值必须去掉小数尾巴。
	if got := payloadString(payload, "current_value"); got != "1000" {
		t.Fatalf("integer payload = %q, want 1000", got)
	}
	if got := payloadString(payload, "missing"); got != "-" {
		t.Fatalf("missing payload = %q, want -", got)
	}
	if got := payloadString(decodePayload([]byte("not-json")), "any"); got != "-" {
		t.Fatalf("invalid payload = %q, want -", got)
	}
}

// NTF-03 回归：收件箱事件处理器必须在投递时解析发布端口，否则注册欢迎
// （以及改密提醒）等事件会因「publisher 未装配」而全部不入库。
func TestInboxEventHandlerBindsPublisherLazily(t *testing.T) {
	repo := &fakeInboxRepo{}
	service, _ := newInboxService(t, repo)
	publisher := &recordingPublisher{}

	handler := NewInboxEventHandler(service, nil)
	handler.Publisher = func() Publisher { return publisher }

	organizationID := "org-1"
	item := &outbox.OutboxItem{
		ID:             "evt-1",
		OrganizationID: &organizationID,
		AggregateType:  "user",
		AggregateID:    "user-1",
		EventType:      "user.created",
		Payload:        []byte(`{}`),
	}
	if err := handler.Handle(context.Background(), item); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if len(publisher.requests) != 1 {
		t.Fatalf("publish calls = %d, want 1", len(publisher.requests))
	}
	request := publisher.requests[0]
	if request.EventKey != "user.registered" {
		t.Fatalf("event key = %q, want user.registered", request.EventKey)
	}
	if len(request.Recipients) != 1 || request.Recipients[0].UserID != "user-1" {
		t.Fatalf("recipients = %#v", request.Recipients)
	}
	if request.IdempotencyKey == "" {
		t.Fatal("welcome notification must carry an idempotency key")
	}
}

func TestInboxEventHandlerFailsWhenPublisherMissing(t *testing.T) {
	repo := &fakeInboxRepo{}
	service, _ := newInboxService(t, repo)
	handler := NewInboxEventHandler(service, nil)

	organizationID := "org-1"
	item := &outbox.OutboxItem{
		ID:             "evt-1",
		OrganizationID: &organizationID,
		AggregateType:  "user",
		AggregateID:    "user-1",
		EventType:      "user.created",
		Payload:        []byte(`{}`),
	}
	if err := handler.Handle(context.Background(), item); err == nil {
		t.Fatal("missing publisher must be reported so the outbox event is retried")
	}
}
