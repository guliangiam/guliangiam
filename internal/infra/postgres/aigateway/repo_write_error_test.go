package aigateway

import (
	"context"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/aigateway"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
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

func recordingQueryRow() (*shared.MockDBTX, *[]pgQueryCapture) {
	calls := make([]pgQueryCapture, 0, 1)
	db := &shared.MockDBTX{QueryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
		calls = append(calls, pgQueryCapture{sql: sql, args: append([]any(nil), args...)})
		return shared.NewMockRow([]any{int64(3)}, nil)
	}}
	return db, &calls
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

func TestQuotaPoliciesRepository_UpdateGuardsCurrentRevision(t *testing.T) {
	db, calls := recordingQueryRow()
	q := &domain.LlmQuotaPolicy{ID: "q-1", OrganizationID: "org-1", Revision: 2}
	require.NoError(t, NewQuotaPoliciesRepository(db).Update(context.Background(), q))
	require.Len(t, *calls, 1)
	require.Len(t, (*calls)[0].args, 10)
	require.Equal(t, int64(2), (*calls)[0].args[8], "revision guard binds the fetched revision at $9")
}

func TestPriceVersionsRepository_UpdateForOrganizationMapsUniqueViolation(t *testing.T) {
	db, _ := failingQueryRow(t, &pgconn.PgError{Code: "23505", ConstraintName: "uq_llm_price_model_version"})
	repo := NewPriceVersionsRepository(db)
	v := &domain.LlmPriceVersion{ID: "pv-1", OrganizationID: "org-1", ModelID: "m-1", Revision: 2}
	err := repo.UpdateForOrganization(context.Background(), v, "org-1")
	require.Error(t, err)
	require.Equal(t, apperrors.CodeConflict, apperrors.FromError(err).Code)
}

type pgCASCase struct {
	name             string
	resource         string
	notFound         string
	updateSQL        string
	revisionSQL      string
	expectedRevision int64
	revisionArgIndex int
	probeArgs        []any
	run              func(context.Context, shared.DBTX, int64) (int64, error)
}

func pgCASCases() []pgCASCase {
	const (
		revision     int64 = 7
		minusOne     int64 = 6
		organization       = "org-1"
	)
	return []pgCASCase{
		{
			name: "model Update", resource: "model", notFound: "model not found",
			updateSQL: queryModelUpdate, revisionSQL: queryModelRevisionByID,
			expectedRevision: revision, revisionArgIndex: 8, probeArgs: []any{"m-1"},
			run: func(ctx context.Context, db shared.DBTX, rev int64) (int64, error) {
				m := &domain.LlmModel{ID: "m-1", Revision: rev}
				err := NewModelsRepository(db).Update(ctx, m)
				return m.Revision, err
			},
		},
		{
			name: "model UpdateForOrganization", resource: "model", notFound: "model not found",
			updateSQL: queryModelUpdateForOrganization, revisionSQL: queryModelRevisionByIDForOrganization,
			expectedRevision: revision, revisionArgIndex: 8, probeArgs: []any{"m-1", organization},
			run: func(ctx context.Context, db shared.DBTX, rev int64) (int64, error) {
				m := &domain.LlmModel{ID: "m-1", Revision: rev}
				err := NewModelsRepository(db).UpdateForOrganization(ctx, m, organization)
				return m.Revision, err
			},
		},
		{
			name: "provider Update", resource: "provider", notFound: "provider not found",
			updateSQL: queryProviderUpdate, revisionSQL: queryProviderRevisionByID,
			expectedRevision: minusOne, revisionArgIndex: 17, probeArgs: []any{"p-1"},
			run: func(ctx context.Context, db shared.DBTX, rev int64) (int64, error) {
				p := &domain.LlmProvider{ID: "p-1", Revision: rev}
				err := NewProvidersRepository(db).Update(ctx, p)
				return p.Revision, err
			},
		},
		{
			name: "provider UpdateForOrganization", resource: "provider", notFound: "provider not found",
			updateSQL: queryProviderUpdateForOrganization, revisionSQL: queryProviderRevisionByIDForOrganization,
			expectedRevision: revision, revisionArgIndex: 17, probeArgs: []any{"p-1", organization},
			run: func(ctx context.Context, db shared.DBTX, rev int64) (int64, error) {
				p := &domain.LlmProvider{ID: "p-1", Revision: rev}
				err := NewProvidersRepository(db).UpdateForOrganization(ctx, p, organization)
				return p.Revision, err
			},
		},
		{
			name: "alias Update", resource: "alias", notFound: "alias not found",
			updateSQL: queryAliasUpdate, revisionSQL: queryAliasRevisionByID,
			expectedRevision: revision, revisionArgIndex: 5, probeArgs: []any{"a-1"},
			run: func(ctx context.Context, db shared.DBTX, rev int64) (int64, error) {
				a := &domain.LlmModelAlias{ID: "a-1", Revision: rev}
				err := NewAliasesRepository(db).Update(ctx, a)
				return a.Revision, err
			},
		},
		{
			name: "alias UpdateForOrganization", resource: "alias", notFound: "alias not found",
			updateSQL: queryAliasUpdateForOrganization, revisionSQL: queryAliasRevisionByIDForOrganization,
			expectedRevision: revision, revisionArgIndex: 5, probeArgs: []any{"a-1", organization},
			run: func(ctx context.Context, db shared.DBTX, rev int64) (int64, error) {
				a := &domain.LlmModelAlias{ID: "a-1", Revision: rev}
				err := NewAliasesRepository(db).UpdateForOrganization(ctx, a, organization)
				return a.Revision, err
			},
		},
		{
			name: "route Update", resource: "route", notFound: "route not found",
			updateSQL: queryRouteUpdate, revisionSQL: queryRouteRevisionByID,
			expectedRevision: revision, revisionArgIndex: 6, probeArgs: []any{"r-1"},
			run: func(ctx context.Context, db shared.DBTX, rev int64) (int64, error) {
				rt := &domain.LlmRoute{ID: "r-1", Revision: rev}
				err := NewRoutesRepository(db).Update(ctx, rt)
				return rt.Revision, err
			},
		},
		{
			name: "api key Update", resource: "api key", notFound: "api key not found",
			updateSQL: queryAPIKeyUpdate, revisionSQL: queryAPIKeyRevisionByID,
			expectedRevision: revision, revisionArgIndex: 11, probeArgs: []any{"k-1"},
			run: func(ctx context.Context, db shared.DBTX, rev int64) (int64, error) {
				k := &domain.LlmApiKey{ID: "k-1", Revision: rev}
				err := NewApiKeysRepository(db).Update(ctx, k)
				return k.Revision, err
			},
		},
		{
			name: "quota Update", resource: "quota policy", notFound: "quota policy not found",
			updateSQL: queryQuotaPolicyUpdate, revisionSQL: queryQuotaPolicyRevisionByID,
			expectedRevision: revision, revisionArgIndex: 8, probeArgs: []any{"q-1"},
			run: func(ctx context.Context, db shared.DBTX, rev int64) (int64, error) {
				q := &domain.LlmQuotaPolicy{ID: "q-1", Revision: rev}
				err := NewQuotaPoliciesRepository(db).Update(ctx, q)
				return q.Revision, err
			},
		},
		{
			name: "quota UpdateForOrganization", resource: "quota policy", notFound: "quota policy not found",
			updateSQL: queryQuotaPolicyUpdateForOrganization, revisionSQL: queryQuotaPolicyRevisionByIDForOrganization,
			expectedRevision: revision, revisionArgIndex: 8, probeArgs: []any{"q-1", organization},
			run: func(ctx context.Context, db shared.DBTX, rev int64) (int64, error) {
				q := &domain.LlmQuotaPolicy{ID: "q-1", Revision: rev}
				err := NewQuotaPoliciesRepository(db).UpdateForOrganization(ctx, q, organization)
				return q.Revision, err
			},
		},
		{
			name: "price version UpdateForOrganization", resource: "price version", notFound: "price version not found",
			updateSQL: queryPriceVersionUpdateForOrganization, revisionSQL: queryPriceVersionRevisionByIDForOrganization,
			expectedRevision: revision, revisionArgIndex: 6, probeArgs: []any{"pv-1", organization},
			run: func(ctx context.Context, db shared.DBTX, rev int64) (int64, error) {
				v := &domain.LlmPriceVersion{ID: "pv-1", Revision: rev}
				err := NewPriceVersionsRepository(db).UpdateForOrganization(ctx, v, organization)
				return v.Revision, err
			},
		},
	}
}

func TestPGCASRevisionClassification(t *testing.T) {
	const inputRevision int64 = 7
	for _, tc := range pgCASCases() {
		for _, mode := range []string{"stale", "missing", "noop"} {
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				calls := make([]pgQueryCapture, 0, 3)
				currentRevision := int64(11)
				var probeErr error
				switch mode {
				case "missing":
					probeErr = pgx.ErrNoRows
				case "noop":
					currentRevision = tc.expectedRevision
				}
				db := &shared.MockDBTX{QueryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
					calls = append(calls, pgQueryCapture{sql: sql, args: append([]any(nil), args...)})
					switch sql {
					case tc.updateSQL:
						return shared.NewMockRow(nil, pgx.ErrNoRows)
					case tc.revisionSQL:
						return shared.NewMockRow([]any{currentRevision}, probeErr)
					default:
						t.Fatalf("unexpected query: %s", sql)
						return nil
					}
				}}

				afterRevision, err := tc.run(context.Background(), db, inputRevision)
				require.NotEmpty(t, calls)
				assert.Equal(t, tc.updateSQL, calls[0].sql)
				require.Greater(t, len(calls[0].args), tc.revisionArgIndex)
				assert.Equal(t, tc.expectedRevision, calls[0].args[tc.revisionArgIndex])
				require.GreaterOrEqual(t, len(calls), 2)
				for _, call := range calls[1:] {
					assert.Equal(t, tc.revisionSQL, call.sql)
					assert.Equal(t, tc.probeArgs, call.args)
				}

				switch mode {
				case "stale":
					appErr := apperrors.FromError(err)
					require.NotNil(t, appErr)
					assert.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
					assert.Equal(t, 412, appErr.HTTPStatus())
					assert.Equal(t, int64(11), appErr.Meta["revision"])
					assert.Equal(t, tc.resource+" revision mismatch", appErr.Message)
					assert.Len(t, calls, 2)
				case "missing":
					appErr := apperrors.FromError(err)
					require.NotNil(t, appErr)
					assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
					assert.Equal(t, tc.notFound, appErr.Message)
					assert.Len(t, calls, 2)
				case "noop":
					require.NoError(t, err)
					assert.Equal(t, tc.expectedRevision, afterRevision)
					assert.Len(t, calls, 3)
				}
			})
		}
	}
}
