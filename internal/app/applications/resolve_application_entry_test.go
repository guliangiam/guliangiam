package applications

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/guliangiam/guliangiam/internal/platform/clock"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domain "github.com/guliangiam/guliangiam/internal/domain/applications"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

// entryLookupAppRepo 让 *mockApplicationRepo 额外实现 applications.SlugEntryReader，
// 从而在不改动既有 fake 的前提下覆盖只凭应用 slug 的入口解析。
type entryLookupAppRepo struct {
	*mockApplicationRepo

	matches   []domain.ApplicationEntryMatch
	lookupErr error
	calls     int
	lastSlug  string
	lastLimit int
	lastCtx   context.Context
}

func (r *entryLookupAppRepo) FindEntryByApplicationSlug(ctx context.Context, slug string, limit int) ([]domain.ApplicationEntryMatch, error) {
	r.calls++
	r.lastSlug = slug
	r.lastLimit = limit
	r.lastCtx = ctx
	if r.lookupErr != nil {
		return nil, r.lookupErr
	}

	matched := make([]domain.ApplicationEntryMatch, 0, len(r.matches))
	for _, match := range r.matches {
		if match.ApplicationSlug == slug {
			matched = append(matched, match)
		}
	}
	return matched, nil
}

type entryLookupUOW struct {
	*appTestUOW
	repo *entryLookupAppRepo
}

func (u entryLookupUOW) Applications() domain.Repository { return u.repo }

// 嵌入的 appTestUOW.WithinTransaction 会把自身（而非本包装）交给回调，
// 断言不到 SlugEntryReader，因此这里重新绑定 tx。
func (u *entryLookupUOW) WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx appuow.UnitOfWork) error) error {
	if u.withinTransactionRan != nil {
		*u.withinTransactionRan = true
	}
	return fn(ctx, u)
}

func assertErrorCode(t *testing.T, err error, wantStatus int, wantSubstrings ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	var appErr *apperrors.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("error %v (%T) must be a platform error", err, err)
	}
	if got := appErr.HTTPStatus(); got != wantStatus {
		t.Errorf("HTTP status = %d, want %d (error = %v)", got, wantStatus, err)
	}
	for _, want := range wantSubstrings {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to contain %q", err.Error(), want)
		}
	}
}

func TestService_GetApplicationPublicBySlugOnly_UniqueMatch(t *testing.T) {
	repo := &entryLookupAppRepo{
		mockApplicationRepo: &mockApplicationRepo{apps: []*domain.Application{{
			ID: "app-1", OrganizationID: "org-1", Slug: "lims", DisplayName: "LIMS", ClientID: "cid-1",
		}}},
		matches: []domain.ApplicationEntryMatch{{
			ApplicationID: "app-1", OrganizationID: "org-1", ApplicationSlug: "lims", OrganizationSlug: "ccbupt",
		}},
	}
	withinTransactionRan := false
	svc := Service{Clock: clock.SystemClock{}, UOW: &entryLookupUOW{
		appTestUOW: &appTestUOW{
			appRepo:              repo.mockApplicationRepo,
			withinTransactionRan: &withinTransactionRan,
			// 四态判定需要组织级停用位：入口解析按匹配行里的可信 organization_id 读组织。
			orgRepo: &appTestOrgRepo{orgs: []*orgdomain.Organization{{ID: "org-1", Slug: "ccbupt"}}},
		},
		repo: repo,
	}}

	detail, err := svc.GetApplicationPublicBySlugOnly(context.Background(), "lims")
	if err != nil {
		t.Fatalf("GetApplicationPublicBySlugOnly() error = %v", err)
	}
	if !withinTransactionRan {
		t.Fatal("entry lookup must run inside a transaction so the read scope is applied")
	}
	if detail.ID != "app-1" || detail.Slug != "lims" {
		t.Errorf("detail = %+v, want app-1/lims", detail)
	}
	if detail.OrganizationSlug != "ccbupt" {
		t.Errorf("OrganizationSlug = %q, want %q", detail.OrganizationSlug, "ccbupt")
	}
	if repo.calls != 1 || repo.lastSlug != "lims" {
		t.Fatalf("entry lookup calls = %d slug = %q, want 1/lims", repo.calls, repo.lastSlug)
	}
	// limit 2 是「唯一 / 歧义」判定的最小上界，第三条永远读不到。
	if repo.lastLimit != 2 {
		t.Errorf("entry lookup limit = %d, want 2", repo.lastLimit)
	}
}

func TestService_GetApplicationPublicBySlugOnly_ReadScopeIsSystem(t *testing.T) {
	repo := &entryLookupAppRepo{mockApplicationRepo: &mockApplicationRepo{}}
	svc := Service{Clock: clock.SystemClock{}, UOW: &entryLookupUOW{
		appTestUOW: &appTestUOW{appRepo: repo.mockApplicationRepo},
		repo:       repo,
	}}

	if _, err := svc.GetApplicationPublicBySlugOnly(context.Background(), "missing"); err == nil {
		t.Fatal("expected not-found error, got nil")
	}
	if repo.lastCtx == nil {
		t.Fatal("repository call did not observe the transaction context")
	}
	// 匿名预登录发现没有会话租户，读作用域必须留在 System 内（INC-BE-05 同一口径）。
	if mode := tenantctx.TenantScopeFromContext(repo.lastCtx).Mode; mode != tenantctx.TenantFilterSystem {
		t.Errorf("read scope mode = %q, want %q", mode, tenantctx.TenantFilterSystem)
	}
}

func TestService_GetApplicationPublicBySlugOnly_EmptySlug(t *testing.T) {
	svc := Service{Clock: clock.SystemClock{}, UOW: &appTestUOW{appRepo: &mockApplicationRepo{}}}

	_, err := svc.GetApplicationPublicBySlugOnly(context.Background(), "   ")
	assertErrorCode(t, err, 400, "application slug is required")
}

func TestService_GetApplicationPublicBySlugOnly_NoMatch(t *testing.T) {
	repo := &entryLookupAppRepo{mockApplicationRepo: &mockApplicationRepo{}}
	svc := Service{Clock: clock.SystemClock{}, UOW: &entryLookupUOW{appTestUOW: &appTestUOW{appRepo: repo.mockApplicationRepo}, repo: repo}}

	_, err := svc.GetApplicationPublicBySlugOnly(context.Background(), "missing")
	assertErrorCode(t, err, 404, "missing")
}

func TestService_GetApplicationPublicBySlugOnly_AmbiguousSlug(t *testing.T) {
	repo := &entryLookupAppRepo{
		mockApplicationRepo: &mockApplicationRepo{apps: []*domain.Application{
			{ID: "app-1", OrganizationID: "org-1", Slug: "lims"},
			{ID: "app-2", OrganizationID: "org-2", Slug: "lims"},
		}},
		matches: []domain.ApplicationEntryMatch{
			{ApplicationID: "app-1", OrganizationID: "org-1", ApplicationSlug: "lims", OrganizationSlug: "ccbupt"},
			{ApplicationID: "app-2", OrganizationID: "org-2", ApplicationSlug: "lims", OrganizationSlug: "guliangtech"},
		},
	}
	svc := Service{Clock: clock.SystemClock{}, UOW: &entryLookupUOW{appTestUOW: &appTestUOW{appRepo: repo.mockApplicationRepo}, repo: repo}}

	_, err := svc.GetApplicationPublicBySlugOnly(context.Background(), "lims")
	// 歧义时不猜、不返回任意一条：要求调用方补 ownerSlug。
	assertErrorCode(t, err, 400, "ambiguous", "ownerSlug")
}

func TestService_GetApplicationPublicBySlugOnly_RepositoryWithoutEntryReader(t *testing.T) {
	svc := Service{Clock: clock.SystemClock{}, UOW: &appTestUOW{appRepo: &mockApplicationRepo{}}}

	_, err := svc.GetApplicationPublicBySlugOnly(context.Background(), "lims")
	assertErrorCode(t, err, 400, "ownerSlug")
}

func TestApplicationPublicDetail_CarriesOrganizationSlug(t *testing.T) {
	payload, err := json.Marshal(withOrganizationSlug(
		toPublicDetail(&domain.Application{ID: "app-1", OrganizationID: "org-1", Slug: "lims"}, false),
		"ccbupt",
	))
	if err != nil {
		t.Fatalf("marshal public detail: %v", err)
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("unmarshal public detail: %v", err)
	}
	// 只凭应用 slug 解析出的入口要靠它回填组织段，因此必须在公开投影里。
	if got := string(decoded["organizationSlug"]); got != `"ccbupt"` {
		t.Errorf("organizationSlug = %s, want %q", got, "ccbupt")
	}
	for _, key := range []string{"signinUrl", "logoutUrl", "promptUrl", "redirectUris", "clientSecretHash", "sslMode"} {
		if _, ok := decoded[key]; ok {
			t.Errorf("public projection exposes forbidden key %q", key)
		}
	}
}
