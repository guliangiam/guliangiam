package applications

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/applications"
)

// byIDOrgSlugs 给匿名入口解析提供组织段：slug-only 查找返回的就是这一组映射值。
var byIDOrgSlugs = map[string]string{
	byIDSessionOrg: "session-org",
	byIDForeignOrg: "foreign-org",
}

// FindEntryByApplicationSlug 让既有 fake 实现 applications.SlugEntryReader，
// 覆盖 `/login/{应用slug}` 依赖的 ownerSlug 省略分支。
func (r *byIDApplicationRepo) FindEntryByApplicationSlug(_ context.Context, slug string, limit int) ([]domain.ApplicationEntryMatch, error) {
	matches := make([]domain.ApplicationEntryMatch, 0, limit)
	for _, app := range r.apps {
		if app.Slug != slug || len(matches) >= limit {
			continue
		}
		matches = append(matches, domain.ApplicationEntryMatch{
			ApplicationID:    app.ID,
			OrganizationID:   app.OrganizationID,
			ApplicationSlug:  app.Slug,
			OrganizationSlug: byIDOrgSlugs[app.OrganizationID],
		})
	}
	return matches, nil
}

func serveResolveQuery(t *testing.T, repo *byIDApplicationRepo, query string) (int, string) {
	t.Helper()
	router, _ := newByIDRouter(repo)
	recorder := serveByID(router, httptest.NewRequest(http.MethodGet,
		"/api/v1/applications/resolve"+query, nil))
	return recorder.Code, recorder.Body.String()
}

// TestResolveApplication_SlugOnlyEntry 钉死扩展后的入口协议：省略 ownerSlug 时，
// 只凭应用 slug 也能解析出应用与其所属组织，且仍走同一份公开投影。
func TestResolveApplication_SlugOnlyEntry(t *testing.T) {
	repo := &byIDApplicationRepo{apps: []*domain.Application{
		publicProjectionApplication(byIDSessionOrg, "sso-client", "sso-app", "sso"),
	}}

	status, body := serveResolveQuery(t, repo, "?appSlug=sso-app")

	require.Equal(t, http.StatusOK, status, body)
	assert.Contains(t, body, `"organizationSlug":"session-org"`)
	assert.Contains(t, body, `"slug":"sso-app"`)
	assertNoPublicApplicationLeaks(t, body)
	assertPublicApplicationConsumptionFields(t, body)
}

// slug 在多个组织下同名时不猜、不返回任意一条：要求调用方补 ownerSlug。
func TestResolveApplication_SlugOnlyAmbiguous(t *testing.T) {
	repo := &byIDApplicationRepo{apps: []*domain.Application{
		publicProjectionApplication(byIDSessionOrg, "sso-client", "sso-app", "sso"),
		publicProjectionApplication(byIDForeignOrg, "foreign-client", "sso-app", "foreign"),
	}}

	status, body := serveResolveQuery(t, repo, "?appSlug=sso-app")

	require.Equal(t, http.StatusBadRequest, status, body)
	assert.Contains(t, body, "ambiguous")
	assert.Contains(t, body, "ownerSlug")
	assert.NotContains(t, body, "sso-client")
}

func TestResolveApplication_SlugOnlyUnknown(t *testing.T) {
	repo := &byIDApplicationRepo{apps: []*domain.Application{
		publicProjectionApplication(byIDSessionOrg, "sso-client", "sso-app", "sso"),
	}}

	status, _ := serveResolveQuery(t, repo, "?appSlug=missing")
	require.Equal(t, http.StatusNotFound, status)
}

// appSlug 是入口解析的唯一定位符，缺了就没有可查询的键，路由层直接拒绝。
func TestResolveApplication_RequiresAppSlug(t *testing.T) {
	repo := &byIDApplicationRepo{apps: []*domain.Application{
		publicProjectionApplication(byIDSessionOrg, "sso-client", "sso-app", "sso"),
	}}

	for _, query := range []string{"", "?ownerSlug=session-org"} {
		status, body := serveResolveQuery(t, repo, query)
		require.Equal(t, http.StatusBadRequest, status, "query %q body %s", query, body)
		assert.Contains(t, body, "appSlug is required")
	}
}
