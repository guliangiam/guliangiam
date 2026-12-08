package aigateway

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	domain "github.com/guliangiam/guliangiam/internal/domain/aigateway"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mysqlCASCase struct {
	name             string
	resource         string
	notFound         string
	updateSQL        string
	revisionSQL      string
	expectedRevision int64
	revisionArgIndex int
	updateArgCount   int
	probeArgs        []any
	run              func(context.Context, *sql.DB, int64) (int64, error)
}

func mysqlCASCases() []mysqlCASCase {
	const (
		revision     int64 = 7
		minusOne     int64 = 6
		organization       = "org-1"
	)
	return []mysqlCASCase{
		{
			name: "model Update", resource: "model", notFound: "model not found",
			updateSQL: queryModelUpdate, revisionSQL: queryModelRevisionByID,
			expectedRevision: revision, revisionArgIndex: 9, updateArgCount: 10, probeArgs: []any{"m-1"},
			run: func(ctx context.Context, db *sql.DB, rev int64) (int64, error) {
				m := &domain.LlmModel{ID: "m-1", Revision: rev}
				err := NewModelsRepository(db).Update(ctx, m)
				return m.Revision, err
			},
		},
		{
			name: "model UpdateForOrganization", resource: "model", notFound: "model not found",
			updateSQL: queryModelUpdateForOrganization, revisionSQL: queryModelRevisionByIDForOrganization,
			expectedRevision: revision, revisionArgIndex: 9, updateArgCount: 11, probeArgs: []any{"m-1", organization},
			run: func(ctx context.Context, db *sql.DB, rev int64) (int64, error) {
				m := &domain.LlmModel{ID: "m-1", Revision: rev}
				err := NewModelsRepository(db).UpdateForOrganization(ctx, m, organization)
				return m.Revision, err
			},
		},
		{
			name: "provider Update", resource: "provider", notFound: "provider not found",
			updateSQL: queryProviderUpdate, revisionSQL: queryProviderRevisionByID,
			expectedRevision: minusOne, revisionArgIndex: 18, updateArgCount: 19, probeArgs: []any{"p-1"},
			run: func(ctx context.Context, db *sql.DB, rev int64) (int64, error) {
				p := &domain.LlmProvider{ID: "p-1", Revision: rev}
				err := NewProvidersRepository(db).Update(ctx, p)
				return p.Revision, err
			},
		},
		{
			name: "provider UpdateForOrganization", resource: "provider", notFound: "provider not found",
			updateSQL: queryProviderUpdateForOrganization, revisionSQL: queryProviderRevisionByIDForOrganization,
			expectedRevision: revision, revisionArgIndex: 18, updateArgCount: 20, probeArgs: []any{"p-1", organization},
			run: func(ctx context.Context, db *sql.DB, rev int64) (int64, error) {
				p := &domain.LlmProvider{ID: "p-1", Revision: rev}
				err := NewProvidersRepository(db).UpdateForOrganization(ctx, p, organization)
				return p.Revision, err
			},
		},
		{
			name: "alias Update", resource: "alias", notFound: "alias not found",
			updateSQL: queryAliasUpdate, revisionSQL: queryAliasRevisionByID,
			expectedRevision: revision, revisionArgIndex: 6, updateArgCount: 7, probeArgs: []any{"a-1"},
			run: func(ctx context.Context, db *sql.DB, rev int64) (int64, error) {
				a := &domain.LlmModelAlias{ID: "a-1", Revision: rev}
				err := NewAliasesRepository(db).Update(ctx, a)
				return a.Revision, err
			},
		},
		{
			name: "alias UpdateForOrganization", resource: "alias", notFound: "alias not found",
			updateSQL: queryAliasUpdateForOrganization, revisionSQL: queryAliasRevisionByIDForOrganization,
			expectedRevision: revision, revisionArgIndex: 6, updateArgCount: 8, probeArgs: []any{"a-1", organization},
			run: func(ctx context.Context, db *sql.DB, rev int64) (int64, error) {
				a := &domain.LlmModelAlias{ID: "a-1", Revision: rev}
				err := NewAliasesRepository(db).UpdateForOrganization(ctx, a, organization)
				return a.Revision, err
			},
		},
		{
			name: "route Update", resource: "route", notFound: "route not found",
			updateSQL: queryRouteUpdate, revisionSQL: queryRouteRevisionByID,
			expectedRevision: revision, revisionArgIndex: 7, updateArgCount: 8, probeArgs: []any{"r-1"},
			run: func(ctx context.Context, db *sql.DB, rev int64) (int64, error) {
				rt := &domain.LlmRoute{ID: "r-1", Revision: rev}
				err := NewRoutesRepository(db).Update(ctx, rt)
				return rt.Revision, err
			},
		},
		{
			name: "api key Update", resource: "api key", notFound: "api key not found",
			updateSQL: queryAPIKeyUpdate, revisionSQL: queryAPIKeyRevisionByID,
			expectedRevision: revision, revisionArgIndex: 12, updateArgCount: 13, probeArgs: []any{"k-1"},
			run: func(ctx context.Context, db *sql.DB, rev int64) (int64, error) {
				k := &domain.LlmApiKey{ID: "k-1", Revision: rev}
				err := NewApiKeysRepository(db).Update(ctx, k)
				return k.Revision, err
			},
		},
		{
			name: "quota Update", resource: "quota policy", notFound: "quota policy not found",
			updateSQL: queryQuotaPolicyUpdate, revisionSQL: queryQuotaPolicyRevisionByID,
			expectedRevision: revision, revisionArgIndex: 9, updateArgCount: 10, probeArgs: []any{"q-1"},
			run: func(ctx context.Context, db *sql.DB, rev int64) (int64, error) {
				q := &domain.LlmQuotaPolicy{ID: "q-1", Revision: rev}
				err := NewQuotaPoliciesRepository(db).Update(ctx, q)
				return q.Revision, err
			},
		},
		{
			name: "quota UpdateForOrganization", resource: "quota policy", notFound: "quota policy not found",
			updateSQL: queryQuotaPolicyUpdateForOrganization, revisionSQL: queryQuotaPolicyRevisionByIDForOrganization,
			expectedRevision: revision, revisionArgIndex: 9, updateArgCount: 11, probeArgs: []any{"q-1", organization},
			run: func(ctx context.Context, db *sql.DB, rev int64) (int64, error) {
				q := &domain.LlmQuotaPolicy{ID: "q-1", Revision: rev}
				err := NewQuotaPoliciesRepository(db).UpdateForOrganization(ctx, q, organization)
				return q.Revision, err
			},
		},
		{
			name: "price version UpdateForOrganization", resource: "price version", notFound: "price version not found",
			updateSQL: queryPriceVersionUpdateForOrganization, revisionSQL: queryPriceVersionRevisionByIDForOrganization,
			expectedRevision: revision, revisionArgIndex: 7, updateArgCount: 9, probeArgs: []any{"pv-1", organization},
			run: func(ctx context.Context, db *sql.DB, rev int64) (int64, error) {
				v := &domain.LlmPriceVersion{ID: "pv-1", Revision: rev}
				err := NewPriceVersionsRepository(db).UpdateForOrganization(ctx, v, organization)
				return v.Revision, err
			},
		},
	}
}

func TestMySQLCASRevisionClassification(t *testing.T) {
	const inputRevision int64 = 7
	for _, tc := range mysqlCASCases() {
		for _, mode := range []string{"stale", "missing", "noop"} {
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				db, mock := newTenantModelMock(t)
				updateArgs := make([]driver.Value, tc.updateArgCount)
				for i := range updateArgs {
					updateArgs[i] = sqlmock.AnyArg()
				}
				updateArgs[tc.revisionArgIndex] = tc.expectedRevision
				mock.ExpectExec(regexp.QuoteMeta(tc.updateSQL)).
					WithArgs(updateArgs...).
					WillReturnResult(sqlmock.NewResult(0, 0))

				currentRevision := int64(11)
				probe := mock.ExpectQuery(regexp.QuoteMeta(tc.revisionSQL)).
					WithArgs(mysqlDriverValues(tc.probeArgs)...)
				switch mode {
				case "missing":
					probe.WillReturnError(sql.ErrNoRows)
				case "stale":
					probe.WillReturnRows(sqlmock.NewRows([]string{"revision"}).AddRow(currentRevision))
				case "noop":
					currentRevision = tc.expectedRevision
					probe.WillReturnRows(sqlmock.NewRows([]string{"revision"}).AddRow(currentRevision))
					mock.ExpectQuery(regexp.QuoteMeta(tc.revisionSQL)).
						WithArgs(mysqlDriverValues(tc.probeArgs)...).
						WillReturnRows(sqlmock.NewRows([]string{"revision"}).AddRow(currentRevision))
				}

				afterRevision, err := tc.run(context.Background(), db, inputRevision)
				switch mode {
				case "stale":
					appErr := apperrors.FromError(err)
					require.NotNil(t, appErr)
					assert.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
					assert.Equal(t, 412, appErr.HTTPStatus())
					assert.Equal(t, currentRevision, appErr.Meta["revision"])
					assert.Equal(t, tc.resource+" revision mismatch", appErr.Message)
				case "missing":
					appErr := apperrors.FromError(err)
					require.NotNil(t, appErr)
					assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
					assert.Equal(t, tc.notFound, appErr.Message)
				case "noop":
					require.NoError(t, err)
					assert.Equal(t, currentRevision, afterRevision)
				}
				require.NoError(t, mock.ExpectationsWereMet())
			})
		}
	}
}

func TestProvidersRepository_UpdateSuccessKeepsPreincrementedRevision(t *testing.T) {
	db, mock := newTenantModelMock(t)
	args := make([]driver.Value, 19)
	for i := range args {
		args[i] = sqlmock.AnyArg()
	}
	args[18] = int64(6)
	mock.ExpectExec(regexp.QuoteMeta(queryProviderUpdate)).
		WithArgs(args...).
		WillReturnResult(sqlmock.NewResult(0, 1))

	p := &domain.LlmProvider{ID: "p-1", Revision: 7}
	require.NoError(t, NewProvidersRepository(db).Update(context.Background(), p))
	assert.Equal(t, int64(7), p.Revision)
	require.NoError(t, mock.ExpectationsWereMet())
}

func mysqlDriverValues(args []any) []driver.Value {
	values := make([]driver.Value, len(args))
	for i, arg := range args {
		values[i] = arg
	}
	return values
}
