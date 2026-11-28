package bootstrap

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	domainidem "github.com/guliangiam/guliangiam/internal/domain/idempotency"
	httpmiddleware "github.com/guliangiam/guliangiam/internal/transport/http/middleware"
)

// recordingIdempotencyRepo proves the middleware ran: TryAcquire is only called
// for keyed management writes, so an empty call set means the face is exempt.
type recordingIdempotencyRepo struct {
	acquires []string
}

func (r *recordingIdempotencyRepo) GetByScopeAndKey(context.Context, string, string) (*domainidem.Record, error) {
	return nil, nil
}

func (r *recordingIdempotencyRepo) TryAcquire(_ context.Context, rec *domainidem.Record) (*domainidem.Record, bool, error) {
	r.acquires = append(r.acquires, rec.RequestMethod+" "+rec.RequestPath)
	rec.ID = "rec-1"
	return rec, true, nil
}

func (r *recordingIdempotencyRepo) Complete(context.Context, string, domainidem.Status, int, string, string) error {
	return nil
}

func serveWithIdempotency(t *testing.T, repo domainidem.Repository, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	runtime := &Runtime{Middleware: MiddlewareConfig{
		WAFMiddleware:     &httpmiddleware.WAFMiddleware{},
		ServiceIPLimiter:  &httpmiddleware.ServiceIPLimiter{},
		IPRulesMiddleware: httpmiddleware.NewIPRulesMiddleware(stubIPRuleService{}),
	}}
	runtime.Workers.IdempotencyRepo = repo
	router := NewChiRouter(runtime)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	// CSRF 双提交先于幂等门（chi.go:299 vs 343）：不带令牌会先 403，测不到 428。
	req.Header.Set("Cookie", "csrf_token=stub-csrf")
	req.Header.Set("X-CSRF-Token", "stub-csrf")
	router.ServeHTTP(rec, req)
	return rec
}

// ADR-018 面边界：428 只适用于管理面写请求。认证面握手没有可信 subject，
// 且登录/令牌响应体承载凭据——一旦被缓存重放就是凭据二次投递，故显式不挂载。
//
// 管理面这一侧无法在合成 Runtime 上端到端观测：授权门在幂等门之前（chi.go:328 vs
// 本挂载点），匿名 POST 只会拿到 401。因此改为对挂载助手本身取证——chi.go 把
// mountIdempotency 只用在 management 组上，配合下面两条豁免用例闭合面边界。
func TestMountIdempotencyRequiresKeyOnManagementWrites(t *testing.T) {
	repo := &recordingIdempotencyRepo{}
	router := chi.NewRouter()
	mountIdempotency(router, repo)
	router.Post("/api/v1/applications", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/applications", strings.NewReader(`{}`)))
	if rec.Code != http.StatusPreconditionRequired {
		t.Fatalf("management POST without key: got %d, want 428 (body %s)", rec.Code, rec.Body.String())
	}
	if len(repo.acquires) != 0 {
		t.Fatalf("428 must be returned before any record is acquired, got %v", repo.acquires)
	}

	keyed := httptest.NewRequest(http.MethodPost, "/api/v1/applications", strings.NewReader(`{}`))
	keyed.Header.Set("Idempotency-Key", "01a0ea76-0c00-7000-8000-0000000000aa")
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, keyed)
	// 裸链没有会话：门必须继续执行到可信身份裁决，证明挂载生效而非被绕过。
	if rec2.Code != http.StatusUnauthorized || !strings.Contains(rec2.Body.String(), "idempotency:") {
		t.Fatalf("keyed management POST: got %d %s, want 401 from the idempotency gate", rec2.Code, rec2.Body.String())
	}
	if len(repo.acquires) != 0 {
		t.Fatalf("unauthenticated keyed POST must not be recorded, got %v", repo.acquires)
	}
}

func TestIdempotencyExemptsAuthenticationFace(t *testing.T) {
	repo := &recordingIdempotencyRepo{}
	rec := serveWithIdempotency(t, repo, http.MethodPost, "/api/v1/auth/login")
	if rec.Code == http.StatusPreconditionRequired {
		t.Fatalf("login must not require an Idempotency-Key (428): %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "idempotency:") {
		t.Fatalf("login must not be answered by the idempotency middleware: %s", rec.Body.String())
	}
	if len(repo.acquires) != 0 {
		t.Fatalf("authentication face must stay out of the idempotency middleware, got %v", repo.acquires)
	}
}

func TestIdempotencyExemptsProtocolFace(t *testing.T) {
	repo := &recordingIdempotencyRepo{}
	rec := serveWithIdempotency(t, repo, http.MethodPost, "/oauth2/token")
	if rec.Code == http.StatusPreconditionRequired {
		t.Fatalf("protocol endpoints must not require an Idempotency-Key: %s", rec.Body.String())
	}
	if len(repo.acquires) != 0 {
		t.Fatalf("protocol face must stay out of the idempotency middleware, got %v", repo.acquires)
	}
}

// 验证码发送/校验按声明属于认证面公共端点（verifications/routes.go 的
// Surface=authentication + Permission=public、surfaces.yaml 的 public_whitelist、
// auth_paths.go 的 isAuthLoginFlowPublic 三处一致）。挂在管理面组上会让
// ADR-018 的 428 门覆盖它们，而任何遵循声明的客户端（含控制台与登录页）都不会
// 带 Idempotency-Key——注册码流程因此整条不可用。
func TestIdempotencyExemptsVerificationCodeEndpoints(t *testing.T) {
	for _, target := range []string{
		"/api/v1/auth/verification-code/send",
		"/api/v1/auth/verification-code/verify",
	} {
		repo := &recordingIdempotencyRepo{}
		rec := serveWithIdempotency(t, repo, http.MethodPost, target)
		if rec.Code == http.StatusPreconditionRequired {
			t.Fatalf("%s must not require an Idempotency-Key (428): %s", target, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "idempotency:") {
			t.Fatalf("%s must not be answered by the idempotency middleware: %s", target, rec.Body.String())
		}
		if len(repo.acquires) != 0 {
			t.Fatalf("%s must stay out of the idempotency middleware, got %v", target, repo.acquires)
		}
	}
}
