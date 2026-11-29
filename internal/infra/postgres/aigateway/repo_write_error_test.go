package aigateway

import (
	"context"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/aigateway"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

// 管理面写边界必须经 pgerror.Map 结构化：23505/23503/22P02 裸错会以
// 未知错误身份到达 route.WriteError，被渲染成 500「服务暂时不可用」。

func failingExec(t *testing.T, pgErr error) (*shared.MockDBTX, *[]any) {
	t.Helper()
	var captured []any
	db := &shared.MockDBTX{
		ExecFn: func(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
			captured = append([]any(nil), args...)
			return pgconn.CommandTag{}, pgErr
		},
	}
	return db, &captured
}

func failingQueryRow(t *testing.T, pgErr error) (*shared.MockDBTX, *[]any) {
	t.Helper()
	var captured []any
	db := &shared.MockDBTX{
		QueryRowFn: func(_ context.Context, _ string, args ...any) pgx.Row {
			captured = append([]any(nil), args...)
			return shared.NewMockRow(nil, pgErr)
		},
	}
	return db, &captured
}

func TestProvidersRepository_CreateMapsUniqueViolation(t *testing.T) {
	db, _ := failingExec(t, &pgconn.PgError{Code: "23505", ConstraintName: "uq_llm_providers_org_name"})
	repo := NewProvidersRepository(db)
	err := repo.Create(context.Background(), &domain.LlmProvider{ID: "p-1", OrganizationID: "org-1", Name: "dup"})
	require.Error(t, err)
	require.Equal(t, apperrors.CodeConflict, apperrors.FromError(err).Code,
		"duplicate provider name must surface as 409, not an opaque 500")
}

func TestProvidersRepository_DeleteForOrganizationMapsFKViolation(t *testing.T) {
	db, _ := failingExec(t, &pgconn.PgError{Code: "23503", ConstraintName: "fk_llm_models_provider_id_llm_providers"})
	repo := NewProvidersRepository(db)
	err := repo.DeleteForOrganization(context.Background(), "org-1", "p-1")
	require.Error(t, err)
	require.Equal(t, apperrors.CodeUnprocessableEntity, apperrors.FromError(err).Code,
		"deleting a referenced provider must be an actionable 422, not a 500")
}

func TestModelsRepository_CreateMapsUniqueViolation(t *testing.T) {
	db, _ := failingExec(t, &pgconn.PgError{Code: "23505", ConstraintName: "uq_llm_models_provider_tenant"})
	repo := NewModelsRepository(db)
	err := repo.Create(context.Background(), &domain.LlmModel{ID: "m-1", OrganizationID: "org-1", ProviderID: "p-1"})
	require.Error(t, err)
	require.Equal(t, apperrors.CodeConflict, apperrors.FromError(err).Code)
}

func TestAliasesRepository_CreateMapsUniqueViolation(t *testing.T) {
	db, _ := failingExec(t, &pgconn.PgError{Code: "23505", ConstraintName: "uq_llm_aliases_org_alias"})
	repo := NewAliasesRepository(db)
	err := repo.Create(context.Background(), &domain.LlmModelAlias{ID: "a-1", OrganizationID: "org-1", Alias: "dup"})
	require.Error(t, err)
	require.Equal(t, apperrors.CodeConflict, apperrors.FromError(err).Code)
}

func TestQuotaPoliciesRepository_CreateMapsInvalidTextRepresentation(t *testing.T) {
	db, _ := failingExec(t, &pgconn.PgError{Code: "22P02", ConstraintName: "llm_quota_policies_scope_ref_fkey"})
	repo := NewQuotaPoliciesRepository(db)
	ref := "not-a-uuid"
	err := repo.Create(context.Background(), &domain.LlmQuotaPolicy{
		ID: "q-1", OrganizationID: "org-1", Scope: "alias", ScopeRef: &ref,
	})
	require.Error(t, err)
	require.Equal(t, apperrors.CodeUnprocessableEntity, apperrors.FromError(err).Code,
		"a non-UUID scope_ref must be a field-level 422, not an opaque 500")
}

// 乐观锁守卫必须绑定调用方读到的当前 revision（quota UpdateForOrganization
// 的可用先例），而不是自减一：管理面 app 层读后不递增，-1 谓词永不命中，
// PATCH 恒 409。
func TestQuotaPoliciesRepository_UpdateGuardsCurrentRevision(t *testing.T) {
	db, args := failingQueryRow(t, pgx.ErrNoRows)
	repo := NewQuotaPoliciesRepository(db)
	q := &domain.LlmQuotaPolicy{ID: "q-1", OrganizationID: "org-1", Revision: 2}
	err := repo.Update(context.Background(), q)
	require.Error(t, err)
	require.Equal(t, apperrors.CodeConflict, apperrors.FromError(err).Code)
	require.Len(t, *args, 10)
	require.Equal(t, int64(2), (*args)[8], "revision guard binds the fetched revision at $9")
}

func TestPriceVersionsRepository_UpdateForOrganizationMapsUniqueViolation(t *testing.T) {
	db, _ := failingQueryRow(t, &pgconn.PgError{Code: "23505", ConstraintName: "uq_llm_price_model_version"})
	repo := NewPriceVersionsRepository(db)
	v := &domain.LlmPriceVersion{ID: "pv-1", OrganizationID: "org-1", ModelID: "m-1", Revision: 2}
	err := repo.UpdateForOrganization(context.Background(), v, "org-1")
	require.Error(t, err)
	require.Equal(t, apperrors.CodeConflict, apperrors.FromError(err).Code)
}
