package users

import (
	"context"
	"testing"
	"time"

	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
)

// recordingContactGateway captures what the app layer hands to the delivery
// gateway, so the human-check answer cannot silently disappear on the way.
type recordingContactGateway struct {
	captchaID    string
	captchaToken string
	sent         int
}

func (g *recordingContactGateway) Send(_ context.Context, _, _, _, captchaID, captchaToken string) (ContactVerificationTicket, error) {
	g.sent++
	g.captchaID = captchaID
	g.captchaToken = captchaToken
	return ContactVerificationTicket{Channel: "email", ExpiresAt: time.Now().Add(time.Minute)}, nil
}

func (g *recordingContactGateway) Consume(_ context.Context, _, _, _, _ string) error { return nil }

// The management contact-verification send delivers a real SMS/email through the
// same service the public endpoint uses, and that service refuses any delivery
// without a solved human check. Dropping the answer here would therefore make
// the admin flow permanently fail with "captcha is required".
func TestSendUserContactVerification_CarriesHumanCheckAnswer(t *testing.T) {
	user := newTestUser()
	gateway := &recordingContactGateway{}
	svc := Service{
		Clock: clock.SystemClock{},
		UOW: &testUnitOfWork{users: &mockUserRepo{
			getByIDForOrganizationFn: func(_ context.Context, _, _ string) (*userdomain.User, error) {
				clone := *user
				return &clone, nil
			},
		}},
		ContactVerification: gateway,
	}

	if _, err := svc.SendUserContactVerification(context.Background(), testOrganizationID, testUserID, "email", "cap-1", "answer-1"); err != nil {
		t.Fatalf("SendUserContactVerification: %v", err)
	}
	if gateway.sent != 1 {
		t.Fatalf("gateway sends = %d, want 1", gateway.sent)
	}
	if gateway.captchaID != "cap-1" || gateway.captchaToken != "answer-1" {
		t.Errorf("gateway captcha = (%q, %q), want (cap-1, answer-1)", gateway.captchaID, gateway.captchaToken)
	}
}
