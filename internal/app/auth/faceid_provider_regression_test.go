package auth

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/domain/faceidproviders"
	faceidsessions "github.com/guliangiam/guliangiam/internal/domain/faceidsessions"
	"github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

type loginFaceIDProviderRepository struct {
	faceidproviders.Repository
	provider *faceidproviders.FaceIdProvider
	err      error
}

func (r loginFaceIDProviderRepository) List(context.Context, faceidproviders.ListQuery) ([]*faceidproviders.FaceIdProvider, int64, error) {
	if r.err != nil {
		return nil, 0, r.err
	}
	if r.provider == nil {
		return nil, 0, nil
	}
	return []*faceidproviders.FaceIdProvider{r.provider}, 1, nil
}

type loginFaceIDProviderUOW struct {
	*loginTestUnitOfWork
	providers faceidproviders.Repository
}

func (u loginFaceIDProviderUOW) FaceIdProviders() faceidproviders.Repository { return u.providers }

func TestVerifyFaceID_ConcurrentFailuresCannotExceedAttemptLimit(t *testing.T) {
	originalLiveness, originalCompare := faceIdVerifyLivenessFunc, faceIdCompareFaceFunc
	t.Cleanup(func() { faceIdVerifyLivenessFunc, faceIdCompareFaceFunc = originalLiveness, originalCompare })
	faceIdVerifyLivenessFunc = func(context.Context, string, string, string, string, string, string, string, string) (bool, float64, string, string, bool, error) {
		return true, 1, "0-1", "synthetic-session", true, nil
	}
	const callers = 16
	ready := make(chan struct{}, callers)
	release := make(chan struct{})
	faceIdCompareFaceFunc = func(context.Context, string, string, string, string, string, string, string, string) (bool, float64, string, bool, error) {
		ready <- struct{}{}
		<-release
		return false, 0, "0-1", true, nil
	}
	user := newTestUser(func(user *users.User) {
		user.IsVerified = true
		user.FaceIds = []users.FaceId{{ImageUrl: "synthetic-template"}}
	})
	faceRepo := &loginTestFaceIDSessionRepository{
		sessions: map[string]*faceidsessions.Session{
			"concurrent-session": {SessionID: "concurrent-session", UserID: user.ID, Challenge: "challenge", ExpiresAt: time.Now().Add(time.Minute)},
		},
		readBarrier: make(chan struct{}),
	}
	uow := &loginFaceIDProviderUOW{
		loginTestUnitOfWork: &loginTestUnitOfWork{userRepo: newQRTestUserRepository(user), faceidRepo: faceRepo},
		providers:           loginFaceIDProviderRepository{provider: &faceidproviders.FaceIdProvider{ProviderType: "synthetic", Config: map[string]any{"liveness_threshold": 0.8, "match_threshold": 0.8}}},
	}
	svc := newTestService(uow)
	start := make(chan struct{})
	errs := make(chan error, callers)
	var wg sync.WaitGroup
	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := svc.VerifyFaceID(context.Background(), VerifyFaceIDCommand{SessionID: "concurrent-session", ImageData: "synthetic-image"})
			errs <- err
		}()
	}
	close(start)
	for range callers {
		<-ready
	}
	close(release)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			code := apperrors.FromError(err).Code
			assert.Contains(t, []apperrors.Code{apperrors.CodeConflict, apperrors.CodeAccountLocked}, code)
		}
	}
	faceRepo.mu.Lock()
	attempts := faceRepo.sessions["concurrent-session"].AttemptCount
	faceRepo.mu.Unlock()
	assert.Equal(t, faceIDMaxAttempts, attempts, "sixteen stale snapshots must reserve at most three failed attempts")
}

func TestVerifyFaceID_PreservesProviderErrorCodes(t *testing.T) {
	originalLiveness, originalCompare := faceIdVerifyLivenessFunc, faceIdCompareFaceFunc
	t.Cleanup(func() { faceIdVerifyLivenessFunc, faceIdCompareFaceFunc = originalLiveness, originalCompare })
	for _, tc := range []struct {
		name      string
		configure func(*loginFaceIDProviderUOW)
		liveness  faceIdVerifyLivenessFuncType
		compare   faceIdCompareFaceFuncType
		wantCode  apperrors.Code
		sensitive string
	}{
		{name: "resolution", wantCode: apperrors.CodeUnimplemented},
		{name: "resolution_domain_error", configure: func(uow *loginFaceIDProviderUOW) {
			uow.providers = loginFaceIDProviderRepository{err: apperrors.NewUnavailable("provider-store-synthetic-detail")}
		}, wantCode: apperrors.CodeUnavailable},
		{name: "liveness", configure: func(uow *loginFaceIDProviderUOW) {
			uow.providers = loginFaceIDProviderRepository{provider: &faceidproviders.FaceIdProvider{ProviderType: "synthetic"}}
		}, liveness: func(context.Context, string, string, string, string, string, string, string, string) (bool, float64, string, string, bool, error) {
			return false, 0, "", "", false, apperrors.NewUnavailable("sensitive-liveness-provider-response")
		}, wantCode: apperrors.CodeUnavailable, sensitive: "sensitive-liveness-provider-response"},
		{name: "compare", configure: func(uow *loginFaceIDProviderUOW) {
			uow.providers = loginFaceIDProviderRepository{provider: &faceidproviders.FaceIdProvider{
				ProviderType: "synthetic",
				Config:       map[string]any{"liveness_threshold": 0.8, "match_threshold": 0.8},
			}}
		}, liveness: func(context.Context, string, string, string, string, string, string, string, string) (bool, float64, string, string, bool, error) {
			return true, 1, "0-1", "synthetic-session", true, nil
		}, compare: func(context.Context, string, string, string, string, string, string, string, string) (bool, float64, string, bool, error) {
			return false, 0, "", false, apperrors.NewUnimplemented("synthetic-provider-response-must-not-leak")
		}, wantCode: apperrors.CodeUnimplemented, sensitive: "synthetic-provider-response-must-not-leak"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := newTestUser(func(user *users.User) {
				user.IsVerified = true
				user.FaceIds = []users.FaceId{{ImageUrl: "synthetic-template"}}
			})
			faceRepo := &loginTestFaceIDSessionRepository{sessions: map[string]*faceidsessions.Session{
				"verify-session": {SessionID: "verify-session", UserID: user.ID, Challenge: "challenge", ExpiresAt: time.Now().Add(time.Minute)},
			}}
			uow := &loginFaceIDProviderUOW{loginTestUnitOfWork: &loginTestUnitOfWork{
				userRepo: newQRTestUserRepository(user), faceidRepo: faceRepo,
			}, providers: loginFaceIDProviderRepository{}}
			if tc.configure != nil {
				tc.configure(uow)
			}
			if tc.liveness != nil {
				faceIdVerifyLivenessFunc = tc.liveness
			}
			if tc.compare != nil {
				faceIdCompareFaceFunc = tc.compare
			}
			svc := newTestService(uow)
			result, err := svc.VerifyFaceID(context.Background(), VerifyFaceIDCommand{SessionID: "verify-session", ImageData: "synthetic-image"})
			require.Error(t, err)
			assert.Nil(t, result)
			assert.Equal(t, tc.wantCode, apperrors.FromError(err).Code)
			if tc.sensitive != "" {
				assert.NotContains(t, err.Error(), tc.sensitive)
			}
			assert.Equal(t, 0, faceRepo.sessions["verify-session"].AttemptCount, "provider errors must not consume business attempts")
		})
	}
}
