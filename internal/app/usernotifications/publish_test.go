package usernotifications

import (
	"context"
	"testing"
	"time"

	appnotifications "github.com/guliangiam/guliangiam/internal/app/notifications"
)

// fakePublisher 记录委托给统一发布端口的请求。
type fakePublisher struct {
	request appnotifications.PublishRequest
	result  *appnotifications.PublishResult
	err     error
}

func (f *fakePublisher) Publish(_ context.Context, request appnotifications.PublishRequest) (*appnotifications.PublishResult, error) {
	f.request = request
	return f.result, f.err
}

// publishFixedClock 与 inbox_service_test.go 的 fixedClock 区分命名，避免同包重复声明。
type publishFixedClock struct{ at time.Time }

func (c publishFixedClock) Now() time.Time { return c.at }

func newTestService(publisher Publisher) Service {
	return Service{Publisher: publisher, Clock: publishFixedClock{at: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}}
}

func TestPublishDelegatesExplicitTargetsToPublisher(t *testing.T) {
	publisher := &fakePublisher{result: &appnotifications.PublishResult{
		RequestID: "event-1",
		Created:   true,
		Enqueued: []appnotifications.EnqueuedDelivery{
			{DeliveryID: "d-1", Channel: appnotifications.ChannelInApp, InboxNotificationID: "inbox-1", Status: appnotifications.DeliverySent},
			{DeliveryID: "d-2", Channel: appnotifications.ChannelEmail, Status: appnotifications.DeliveryPending},
		},
	}}
	service := newTestService(publisher)

	result, err := service.Publish(context.Background(), PublishCommand{
		NotificationID: "idem-1",
		OrganizationID: "org-1",
		UserID:         "user-1",
		Category:       "security",
		EventType:      "auth.password.changed",
		Title:          "密码已修改",
		Content:        "正文",
		Link:           "/settings/security",
		ChannelTargets: []ChannelTarget{
			{Channel: "email", Recipient: "explicit@example.com"},
			{Channel: "sms", Recipient: "+8613800000000"},
			{Channel: "wecom_app", Recipient: "zhangsan"},
		},
	})
	if err != nil {
		t.Fatalf("Publish returned error: %v", err)
	}

	if publisher.request.EventKey != "auth.password.changed" {
		t.Fatalf("event key = %q", publisher.request.EventKey)
	}
	if publisher.request.IdempotencyKey != "idem-1" {
		t.Fatalf("idempotency key = %q", publisher.request.IdempotencyKey)
	}
	if len(publisher.request.Recipients) != 1 {
		t.Fatalf("recipients = %d, want 1", len(publisher.request.Recipients))
	}
	recipient := publisher.request.Recipients[0]
	if recipient.UserID != "user-1" || recipient.Email != "explicit@example.com" ||
		recipient.Phone != "+8613800000000" || recipient.Bindings["wecom_app"] != "zhangsan" {
		t.Fatalf("recipient = %+v", recipient)
	}
	if result.Notification.ID != "inbox-1" {
		t.Fatalf("notification id = %q, want inbox-1", result.Notification.ID)
	}
	if len(result.EnqueuedChannels) != 2 {
		t.Fatalf("enqueued channels = %v", result.EnqueuedChannels)
	}
}

func TestPublishRejectsUnregisteredCategoryAndMissingEvent(t *testing.T) {
	service := newTestService(&fakePublisher{result: &appnotifications.PublishResult{}})

	if _, err := service.Publish(context.Background(), PublishCommand{
		OrganizationID: "org-1", UserID: "user-1", Category: "unknown", EventType: "user.registered",
	}); err == nil {
		t.Fatal("expected invalid category error")
	}

	if _, err := service.Publish(context.Background(), PublishCommand{
		OrganizationID: "org-1", UserID: "user-1", Category: "security",
	}); err == nil {
		t.Fatal("expected missing eventType error")
	}
}

func TestPublishFailsWhenPublisherMissing(t *testing.T) {
	service := newTestService(nil)
	_, err := service.Publish(context.Background(), PublishCommand{
		OrganizationID: "org-1", UserID: "user-1", Category: "security", EventType: "auth.password.changed",
	})
	if err == nil {
		t.Fatal("expected internal error when publisher is not configured")
	}
}
