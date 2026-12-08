package auth

import (
	"context"
	"sync"
	"testing"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	mfachallengedomain "github.com/guliangiam/guliangiam/internal/domain/mfachallenges"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformoutbox "github.com/guliangiam/guliangiam/internal/platform/outbox"
)

type pushDeliveryRaceRepository struct {
	mu        sync.Mutex
	challenge *mfachallengedomain.Challenge
	loaded    chan struct{}
	release   chan struct{}
	reads     int
}

func (r *pushDeliveryRaceRepository) GetByID(_ context.Context, id string) (*mfachallengedomain.Challenge, error) {
	r.mu.Lock()
	if r.challenge == nil || r.challenge.ID != id {
		r.mu.Unlock()
		return nil, apperrors.NewNotFound("login challenge not found")
	}
	snapshot := clonePushChallenges(map[string]*mfachallengedomain.Challenge{id: r.challenge})[id]
	r.reads++
	read := r.reads
	r.mu.Unlock()
	if read == 1 {
		close(r.loaded)
		<-r.release
	}
	return snapshot, nil
}

func (r *pushDeliveryRaceRepository) Create(_ context.Context, challenge *mfachallengedomain.Challenge) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.challenge = clonePushChallenges(map[string]*mfachallengedomain.Challenge{challenge.ID: challenge})[challenge.ID]
	return nil
}

func (r *pushDeliveryRaceRepository) Update(_ context.Context, challenge *mfachallengedomain.Challenge) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.challenge == nil || r.challenge.Revision != challenge.Revision-1 {
		return apperrors.NewConflict("login challenge state changed")
	}
	r.challenge = clonePushChallenges(map[string]*mfachallengedomain.Challenge{challenge.ID: challenge})[challenge.ID]
	return nil
}

func (r *pushDeliveryRaceRepository) Consume(_ context.Context, challenge *mfachallengedomain.Challenge) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.challenge == nil || r.challenge.Revision != challenge.Revision || r.challenge.State != challenge.State {
		return apperrors.NewConflict("login challenge state changed")
	}
	r.challenge = nil
	return nil
}

func (r *pushDeliveryRaceRepository) Delete(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.challenge != nil && r.challenge.ID == id {
		r.challenge = nil
	}
	return nil
}

type pushDeliveryRaceUOW struct {
	*pushRollbackUnitOfWork
	challenges *pushDeliveryRaceRepository
}

func (u *pushDeliveryRaceUOW) MfaChallenges() mfachallengedomain.Repository { return u.challenges }

func (u *pushDeliveryRaceUOW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return fn(ctx, u)
}

type pushDeliveryDriftUOW struct {
	*pushRollbackUnitOfWork
	afterFirstTransaction func()
	transactions          int
}

func (u *pushDeliveryDriftUOW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	u.transactions++
	err := u.pushRollbackUnitOfWork.WithinTransaction(ctx, fn)
	if u.transactions == 1 && err == nil && u.afterFirstTransaction != nil {
		u.afterFirstTransaction()
	}
	return err
}

func TestPushMfaOutboxStopsAtIneligibleFirstSnapshot(t *testing.T) {
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		mutate func(*userdomain.User)
	}{
		{name: "push disabled", mutate: func(user *userdomain.User) { user.MfaPushEnabled = false }},
		{name: "user forbidden", mutate: func(user *userdomain.User) { user.IsForbidden = true }},
		{name: "user deleted", mutate: func(user *userdomain.User) {
			deletedAt := now.Add(-time.Minute)
			user.DeletedAt = &deletedAt
		}},
		{name: "user inactive", mutate: func(user *userdomain.User) {
			user.Status = string(userdomain.UsersStateDisabled_State)
		}},
		{name: "receiver cleared", mutate: func(user *userdomain.User) { user.MfaPushReceiver = "  " }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := newPushMfaTestUser()
			tc.mutate(user)
			base := newPushMfaTestUOW(user)
			challenge := &mfachallengedomain.Challenge{
				ID: "push-first-snapshot", OrganizationID: testOrgID, UserID: user.ID, ApplicationID: testAppID,
				State: mfachallengedomain.StatePushPending, MethodType: mfaTypePush,
				ExpiresAt: now.Add(10 * time.Minute), CreatedAt: now, Revision: 1,
			}
			base.challenges.(*pushStatefulChallengeRepository).items[challenge.ID] = challenge
			item := newPushMfaOutboxItem(t, base, challenge, user)
			uow := &pushDeliveryDriftUOW{pushRollbackUnitOfWork: base}
			notifier := &recordingPushNotifier{}
			handler := NewPushMfaOutboxHandler(uow, notifier, fakeClock{fixedTime: now}, nil)

			err := handler.Handle(context.Background(), item)
			if tc.name == "receiver cleared" {
				if err == nil || !platformoutbox.IsPermanent(err) {
					t.Fatalf("Handle() error = %v, want permanent missing receiver", err)
				}
			} else if err != nil {
				t.Fatalf("Handle() error = %v, want stale delivery intent acknowledged", err)
			}
			if notifier.calls != 0 {
				t.Fatalf("outbox sent %d notifications for ineligible first snapshot", notifier.calls)
			}
			if uow.transactions != 1 {
				t.Fatalf("transactions = %d, want first-snapshot rejection before provider recheck", uow.transactions)
			}
		})
	}
}

func TestPushMfaOutboxRejectsUserDriftBeforeSecondSnapshot(t *testing.T) {
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		mutate func(*userdomain.User)
	}{
		{name: "push disabled", mutate: func(user *userdomain.User) { user.MfaPushEnabled = false }},
		{name: "user forbidden", mutate: func(user *userdomain.User) { user.IsForbidden = true }},
		{name: "user deleted", mutate: func(user *userdomain.User) {
			deletedAt := now.Add(-time.Minute)
			user.DeletedAt = &deletedAt
		}},
		{name: "user inactive", mutate: func(user *userdomain.User) {
			user.Status = string(userdomain.UsersStateDisabled_State)
		}},
		{name: "receiver cleared", mutate: func(user *userdomain.User) { user.MfaPushReceiver = "  " }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := newPushMfaTestUser()
			base := newPushMfaTestUOW(user)
			challenge := &mfachallengedomain.Challenge{
				ID: "push-user-drift", OrganizationID: testOrgID, UserID: user.ID, ApplicationID: testAppID,
				State: mfachallengedomain.StatePushPending, MethodType: mfaTypePush,
				ExpiresAt: now.Add(10 * time.Minute), CreatedAt: now, Revision: 1,
			}
			base.challenges.(*pushStatefulChallengeRepository).items[challenge.ID] = challenge
			item := newPushMfaOutboxItem(t, base, challenge, user)
			uow := &pushDeliveryDriftUOW{
				pushRollbackUnitOfWork: base,
				afterFirstTransaction:  func() { tc.mutate(user) },
			}
			notifier := &recordingPushNotifier{}
			handler := NewPushMfaOutboxHandler(uow, notifier, fakeClock{fixedTime: now}, nil)

			if err := handler.Handle(context.Background(), item); err != nil {
				t.Fatalf("Handle() error = %v, want stale delivery intent acknowledged", err)
			}
			if notifier.calls != 0 {
				t.Fatalf("outbox sent %d notifications after %s", notifier.calls, tc.name)
			}
		})
	}
}

func TestPushMfaOutboxRejectsProviderDriftBeforeSecondSnapshot(t *testing.T) {
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		mutate func(*pushRollbackUnitOfWork, *userdomain.User)
	}{
		{name: "provider disabled", mutate: func(uow *pushRollbackUnitOfWork, _ *userdomain.User) {
			uow.providers.(*pushMfaProviderRepository).provider.Enabled = false
		}},
		{name: "provider removed", mutate: func(uow *pushRollbackUnitOfWork, _ *userdomain.User) {
			uow.providers.(*pushMfaProviderRepository).provider = nil
		}},
		{name: "native provider disabled", mutate: func(uow *pushRollbackUnitOfWork, _ *userdomain.User) {
			uow.notificationProviders.(*pushNativeProviderRepository).provider.IsEnabled = false
		}},
		{name: "native provider removed", mutate: func(uow *pushRollbackUnitOfWork, _ *userdomain.User) {
			uow.notificationProviders.(*pushNativeProviderRepository).provider = nil
		}},
		{name: "native token removed", mutate: func(uow *pushRollbackUnitOfWork, _ *userdomain.User) {
			uow.notificationProviders.(*pushNativeProviderRepository).provider.AccessToken = ""
		}},
		{name: "provider type drift", mutate: func(uow *pushRollbackUnitOfWork, _ *userdomain.User) {
			uow.notificationProviders.(*pushNativeProviderRepository).provider.ProviderType = "pushover"
		}},
		{name: "user provider cleared", mutate: func(_ *pushRollbackUnitOfWork, user *userdomain.User) {
			user.MfaPushProvider = ""
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := newPushMfaTestUser()
			base := newPushMfaTestUOW(user)
			challenge := &mfachallengedomain.Challenge{
				ID: "push-provider-invalid", OrganizationID: testOrgID, UserID: user.ID, ApplicationID: testAppID,
				State: mfachallengedomain.StatePushPending, MethodType: mfaTypePush,
				ExpiresAt: now.Add(10 * time.Minute), CreatedAt: now, Revision: 1,
			}
			base.challenges.(*pushStatefulChallengeRepository).items[challenge.ID] = challenge
			item := newPushMfaOutboxItem(t, base, challenge, user)
			uow := &pushDeliveryDriftUOW{
				pushRollbackUnitOfWork: base,
				afterFirstTransaction:  func() { tc.mutate(base, user) },
			}
			notifier := &recordingPushNotifier{}
			handler := NewPushMfaOutboxHandler(uow, notifier, fakeClock{fixedTime: now}, nil)

			err := handler.Handle(context.Background(), item)
			if err != nil && !platformoutbox.IsPermanent(err) {
				t.Fatalf("Handle() error = %v, want permanent provider configuration failure", err)
			}
			if notifier.calls != 0 {
				t.Fatalf("outbox sent %d notifications after %s", notifier.calls, tc.name)
			}
		})
	}
}

func TestPushMfaOutboxUsesLatestReceiverAndProviderSnapshot(t *testing.T) {
	user := newPushMfaTestUser()
	base := newPushMfaTestUOW(user)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenge := &mfachallengedomain.Challenge{
		ID: "push-provider-drift", OrganizationID: testOrgID, UserID: user.ID, ApplicationID: testAppID,
		State: mfachallengedomain.StatePushPending, MethodType: mfaTypePush,
		ExpiresAt: now.Add(10 * time.Minute), CreatedAt: now, Revision: 1,
	}
	base.challenges.(*pushStatefulChallengeRepository).items[challenge.ID] = challenge
	item := newPushMfaOutboxItem(t, base, challenge, user)
	native := base.notificationProviders.(*pushNativeProviderRepository)
	uow := &pushDeliveryDriftUOW{
		pushRollbackUnitOfWork: base,
		afterFirstTransaction: func() {
			user.MfaPushReceiver = "receiver-b"
			native.provider.AccessToken = "synthetic-native-token-rotated"
		},
	}
	notifier := &recordingPushNotifier{}
	handler := NewPushMfaOutboxHandler(uow, notifier, fakeClock{fixedTime: now}, nil)

	if err := handler.Handle(context.Background(), item); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if notifier.calls != 1 || notifier.receiver != "receiver-b" || notifier.config.accessToken != "synthetic-native-token-rotated" {
		t.Fatalf("notification calls=%d receiver=%q token=%q, want latest snapshot", notifier.calls, notifier.receiver, notifier.config.accessToken)
	}
}

func TestPushMfaOutboxRechecksStateAfterConcurrentReject(t *testing.T) {
	user := newPushMfaTestUser()
	base := newPushMfaTestUOW(user)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenge := &mfachallengedomain.Challenge{
		ID: "push-race-1", OrganizationID: testOrgID, UserID: user.ID, ApplicationID: testAppID,
		State: mfachallengedomain.StatePushPending, MethodType: mfaTypePush,
		ExpiresAt: now.Add(10 * time.Minute), CreatedAt: now, Revision: 1,
	}
	item := newPushMfaOutboxItem(t, base, challenge, user)
	repo := &pushDeliveryRaceRepository{challenge: challenge, loaded: make(chan struct{}), release: make(chan struct{})}
	uow := &pushDeliveryRaceUOW{pushRollbackUnitOfWork: base, challenges: repo}
	addPushMfaSession(uow.pushVerifyUnitOfWork, user.ID, testOrgID, testAppID)
	notifier := &recordingPushNotifier{}
	handler := NewPushMfaOutboxHandler(uow, notifier, fakeClock{fixedTime: now}, nil)
	svc := newTestService(uow)

	done := make(chan error, 1)
	go func() { done <- handler.Handle(context.Background(), item) }()
	select {
	case <-repo.loaded:
	case <-time.After(2 * time.Second):
		t.Fatal("outbox did not load the challenge")
	}
	if _, err := svc.RejectLoginChallenge(context.Background(), LoginChallengeCommand{
		ChallengeID: challenge.ID, SessionUserID: user.ID,
		SessionOrganizationID: testOrgID, SessionID: testSessID,
	}); err != nil {
		t.Fatalf("RejectLoginChallenge() error = %v", err)
	}
	close(repo.release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Handle() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("outbox handler did not finish")
	}
	if notifier.calls != 0 {
		t.Fatalf("outbox sent %d notifications after challenge rejection", notifier.calls)
	}
}

var _ platformoutbox.DeliveryHandler = (*PushMfaOutboxHandler)(nil)
