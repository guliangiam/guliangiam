package auth

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appauth "github.com/guliangiam/guliangiam/internal/app/auth"
	mfachallengedomain "github.com/guliangiam/guliangiam/internal/domain/mfachallenges"
)

func pushMfaBearerRouter(handler Handler) *chi.Mux {
	router := chi.NewRouter()
	router.Use(SessionContextMiddleware(handler, tokenVerifierFunc(func(token string) (map[string]any, error) {
		if token != pushMfaBearerToken {
			return nil, errors.New("invalid token")
		}
		return map[string]any{
			"sub": pushMfaSessionUser, "username": "alice", "organization_id": pushMfaOrgID,
		}, nil
	})))
	authRouter := chi.NewRouter()
	registerMfaRoutes(authRouter, handler)
	registerSharedRoutes(authRouter, handler)
	router.Mount("/api/v1/auth", authRouter)
	return router
}

func pushMfaBearerRequest(method, path, body string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+pushMfaBearerToken)
	return req
}

func TestPushMfaBearerMiddlewareCompletesApprovalAndPolling(t *testing.T) {
	handler, _, challenges := newPushMfaChallengeTestHandler(t)
	challenge := approvedPushMfaChallenge("challenge-bearer", pushMfaSessionUser)
	challenge.State = mfachallengedomain.StatePushPending
	challenges.items[challenge.ID] = challenge
	router := pushMfaBearerRouter(handler)

	for _, step := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/v1/auth/login-challenges/challenge-bearer", ""},
		{http.MethodPost, "/api/v1/auth/login-challenges/challenge-bearer/approve", ""},
		{http.MethodPost, "/api/v1/auth/mfa/push/verify", `{"challengeId":"challenge-bearer"}`},
	} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, pushMfaBearerRequest(step.method, step.path, step.body))
		require.Equal(t, http.StatusOK, recorder.Code, "%s %s: %s", step.method, step.path, recorder.Body.String())
		if step.path == "/mfa/push/verify" {
			var result appauth.VerifyPushMfaResult
			require.NoError(t, json.NewDecoder(recorder.Body).Decode(&result))
			assert.True(t, result.Approved)
		}
	}
	assert.Empty(t, challenges.deleted, "Verify must not consume the challenge")
	assert.Equal(t, mfachallengedomain.StateApproved, challenges.items[challenge.ID].State)
}

func pushMfaOpaqueBearerRouter(handler Handler) *chi.Mux {
	router := chi.NewRouter()
	router.Use(SessionContextMiddleware(handler, tokenVerifierFunc(func(string) (map[string]any, error) {
		return nil, errors.New("opaque token is not a JWT")
	})))
	authRouter := chi.NewRouter()
	registerMfaRoutes(authRouter, handler)
	registerSharedRoutes(authRouter, handler)
	router.Mount("/api/v1/auth", authRouter)
	return router
}

func TestPushMfaOpaqueBearerMiddlewareUsesPersistedToken(t *testing.T) {
	handler, _, challenges := newPushMfaChallengeTestHandler(t)
	challenge := approvedPushMfaChallenge("challenge-bearer", pushMfaSessionUser)
	challenge.State = mfachallengedomain.StatePushPending
	challenges.items[challenge.ID] = challenge
	router := pushMfaOpaqueBearerRouter(handler)

	for _, step := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/v1/auth/login-challenges/challenge-bearer", ""},
		{http.MethodPost, "/api/v1/auth/login-challenges/challenge-bearer/approve", ""},
		{http.MethodPost, "/api/v1/auth/mfa/push/verify", `{"challengeId":"challenge-bearer"}`},
	} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, pushMfaBearerRequest(step.method, step.path, step.body))
		require.Equal(t, http.StatusOK, recorder.Code, "%s %s: %s", step.method, step.path, recorder.Body.String())
	}
}

func TestPushMfaOpaqueBearerDoesNotAuthenticateOtherEndpoints(t *testing.T) {
	handler, _, _ := newPushMfaChallengeTestHandler(t)
	called := false
	router := chi.NewRouter()
	router.Use(SessionContextMiddleware(handler, tokenVerifierFunc(func(string) (map[string]any, error) {
		return nil, errors.New("opaque token is not a JWT")
	})))
	router.Get("/api/v1/users", func(w http.ResponseWriter, r *http.Request) {
		called = true
		session, ok := SessionContextFromContext(r.Context())
		assert.False(t, ok)
		assert.Empty(t, session.UserID)
		assert.Empty(t, session.AccessToken)
		w.WriteHeader(http.StatusNoContent)
	})

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, pushMfaBearerRequest(http.MethodGet, "/api/v1/users", ""))

	require.True(t, called)
	require.Equal(t, http.StatusNoContent, recorder.Code)
}

func TestPushMfaOpaqueBearerResolverRejectsIneligibleUsers(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*appauth.Service)
	}{
		{name: "forbidden", mutate: func(s *appauth.Service) {
			s.UOW.(*pushMfaChallengeUOW).users.user.IsForbidden = true
		}},
		{name: "deleted", mutate: func(s *appauth.Service) {
			deletedAt := time.Now().Add(-time.Minute)
			s.UOW.(*pushMfaChallengeUOW).users.user.DeletedAt = &deletedAt
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, _, _ := newPushMfaChallengeTestHandler(t)
			tc.mutate(handler.Service)
			called := false
			router := chi.NewRouter()
			router.Use(SessionContextMiddleware(handler, tokenVerifierFunc(func(string) (map[string]any, error) {
				return nil, errors.New("opaque token is not a JWT")
			})))
			router.Get("/api/v1/auth/login-challenges/challenge-bearer", func(w http.ResponseWriter, r *http.Request) {
				called = true
				_, ok := SessionContextFromContext(r.Context())
				assert.False(t, ok, "an ineligible user must not receive a session projection")
				w.WriteHeader(http.StatusNoContent)
			})

			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, pushMfaBearerRequest(http.MethodGet, "/api/v1/auth/login-challenges/challenge-bearer", ""))

			require.True(t, called)
			require.Equal(t, http.StatusNoContent, recorder.Code)
		})
	}
}

func TestPushMfaCookieSessionTakesPriorityOverOpaqueBearer(t *testing.T) {
	handler, _, _ := newPushMfaChallengeTestHandler(t)
	handler.Service.UOW.(*pushMfaChallengeUOW).tokens.getErr = errors.New("bearer resolver must not run")
	called := false
	router := chi.NewRouter()
	router.Use(SessionContextMiddleware(handler, tokenVerifierFunc(func(string) (map[string]any, error) {
		return nil, errors.New("opaque token is not a JWT")
	})))
	router.Get("/api/v1/auth/login-challenges/challenge-bearer", func(w http.ResponseWriter, r *http.Request) {
		called = true
		session, ok := SessionContextFromContext(r.Context())
		require.True(t, ok)
		assert.Equal(t, pushMfaSessionID, session.ID)
		assert.Equal(t, pushMfaSessionUser, session.UserID)
		assert.Equal(t, "repository", session.Source)
		w.WriteHeader(http.StatusNoContent)
	})
	req := pushMfaBearerRequest(http.MethodGet, "/api/v1/auth/login-challenges/challenge-bearer", "")
	req.AddCookie(&http.Cookie{Name: sessionCookieName(), Value: pushMfaSessionID})

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	require.True(t, called)
	require.Equal(t, http.StatusNoContent, recorder.Code)
}

func TestPushMfaCookieResolverInternalErrorDoesNotFallBackToBearer(t *testing.T) {
	handler, _, _ := newPushMfaChallengeTestHandler(t)
	handler.Service.UOW.(*pushMfaChallengeUOW).sessions.getErr = errors.New("synthetic session storage failure")
	jwtCalls := 0
	called := false
	router := chi.NewRouter()
	router.Use(SessionContextMiddleware(handler, tokenVerifierFunc(func(string) (map[string]any, error) {
		jwtCalls++
		return nil, errors.New("opaque token is not a JWT")
	})))
	router.Get("/api/v1/auth/login-challenges/challenge-bearer", func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	})
	req := pushMfaBearerRequest(http.MethodGet, "/api/v1/auth/login-challenges/challenge-bearer", "")
	req.AddCookie(&http.Cookie{Name: sessionCookieName(), Value: pushMfaSessionID})

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	require.Equal(t, http.StatusInternalServerError, recorder.Code, recorder.Body.String())
	assert.Contains(t, recorder.Body.String(), `"code":"internal"`)
	assert.NotContains(t, recorder.Body.String(), "synthetic session storage failure")
	assert.False(t, called)
	assert.Zero(t, jwtCalls)
}

func TestPushMfaOpaqueBearerRejectsNonPushAndForeignApplicationChallenges(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*mfachallengedomain.Challenge)
	}{
		{name: "non push", mutate: func(challenge *mfachallengedomain.Challenge) {
			challenge.MethodType = "totp"
			challenge.State = mfachallengedomain.StatePending
		}},
		{name: "foreign application", mutate: func(challenge *mfachallengedomain.Challenge) {
			challenge.ApplicationID = "app-b"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, operation := range []struct {
				method string
				suffix string
			}{
				{http.MethodGet, ""},
				{http.MethodPost, "/approve"},
				{http.MethodPost, "/reject"},
			} {
				t.Run(operation.method+operation.suffix, func(t *testing.T) {
					handler, _, challenges := newPushMfaChallengeTestHandler(t)
					challenge := approvedPushMfaChallenge("challenge-bearer", pushMfaSessionUser)
					challenge.State = mfachallengedomain.StatePushPending
					tc.mutate(challenge)
					originalMethod, originalState := challenge.MethodType, challenge.State
					challenges.items[challenge.ID] = challenge

					recorder := httptest.NewRecorder()
					pushMfaOpaqueBearerRouter(handler).ServeHTTP(recorder,
						pushMfaBearerRequest(operation.method, "/api/v1/auth/login-challenges/"+challenge.ID+operation.suffix, ""))

					require.Equal(t, http.StatusUnauthorized, recorder.Code, recorder.Body.String())
					assert.Contains(t, recorder.Body.String(), `"code":"unauthorized"`)
					assert.Equal(t, originalMethod, challenge.MethodType)
					assert.Equal(t, originalState, challenge.State)
					assert.Empty(t, challenges.deleted)
				})
			}
		})
	}
}

func TestPushMfaBearerMiddlewareRejectsInvalidPersistedTokens(t *testing.T) {
	revokedAt := time.Now().Add(-time.Minute)
	for _, tc := range []struct {
		name       string
		mutate     func(*appauth.Service)
		token      string
		wantStatus int
		wantCode   string
	}{
		{name: "invalid signature", token: "invalid-jwt", wantStatus: http.StatusUnauthorized, wantCode: "unauthorized"},
		{name: "missing token", mutate: func(s *appauth.Service) {
			s.UOW.(*pushMfaChallengeUOW).tokens.token = nil
		}},
		{name: "revoked token", mutate: func(s *appauth.Service) {
			s.UOW.(*pushMfaChallengeUOW).tokens.token.RevokedAt = &revokedAt
		}},
		{name: "expired token", mutate: func(s *appauth.Service) {
			s.UOW.(*pushMfaChallengeUOW).tokens.token.ExpiresAt = time.Now().Add(-time.Second)
		}},
		{name: "cross user token", mutate: func(s *appauth.Service) {
			s.UOW.(*pushMfaChallengeUOW).tokens.token.UserID = pushMfaForeignUser
		}},
		{name: "cross organization token", mutate: func(s *appauth.Service) {
			s.UOW.(*pushMfaChallengeUOW).tokens.token.OrganizationID = "org-victim"
		}},
		{name: "cross application token", mutate: func(s *appauth.Service) {
			s.UOW.(*pushMfaChallengeUOW).tokens.token.ApplicationID = "app-victim"
		}},
		{name: "token prefix mismatch", mutate: func(s *appauth.Service) {
			s.UOW.(*pushMfaChallengeUOW).tokens.token.TokenPrefix = "gl_imp_"
		}},
		{name: "disabled user", mutate: func(s *appauth.Service) {
			s.UOW.(*pushMfaChallengeUOW).users.user.Status = "disabled"
		}},
		{name: "locked user", mutate: func(s *appauth.Service) {
			s.UOW.(*pushMfaChallengeUOW).users.user.Status = "locked"
		}},
		{name: "forbidden user", mutate: func(s *appauth.Service) {
			s.UOW.(*pushMfaChallengeUOW).users.user.IsForbidden = true
		}},
		{name: "deleted user", mutate: func(s *appauth.Service) {
			deletedAt := time.Now().Add(-time.Minute)
			s.UOW.(*pushMfaChallengeUOW).users.user.DeletedAt = &deletedAt
		}},
		{name: "token storage failure", mutate: func(s *appauth.Service) {
			s.UOW.(*pushMfaChallengeUOW).tokens.getErr = errors.New("synthetic token storage failure")
		}, wantStatus: http.StatusInternalServerError, wantCode: "internal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, _, challenges := newPushMfaChallengeTestHandler(t)
			if tc.mutate != nil {
				tc.mutate(handler.Service)
			}
			challenge := approvedPushMfaChallenge("challenge-bearer", pushMfaSessionUser)
			challenges.items[challenge.ID] = challenge
			req := pushMfaBearerRequest(http.MethodPost, "/api/v1/auth/mfa/push/verify", `{"challengeId":"challenge-bearer"}`)
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			recorder := httptest.NewRecorder()
			pushMfaOpaqueBearerRouter(handler).ServeHTTP(recorder, req)

			assert.Empty(t, challenges.deleted)
			assert.Contains(t, challenges.items, challenge.ID)
			wantStatus, wantCode := tc.wantStatus, tc.wantCode
			if wantStatus == 0 {
				wantStatus, wantCode = http.StatusUnauthorized, "unauthorized"
			}
			require.Equal(t, wantStatus, recorder.Code, recorder.Body.String())
			assert.Contains(t, recorder.Body.String(), `"code":"`+wantCode+`"`)
		})
	}
}
