package payments

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRepository_ScopedQueriesCarryTenantPredicate(t *testing.T) {
	assert.Contains(t, refundGetByIDForOrganization, "WHERE id = ? AND organization_id = ?")
	assert.Contains(t, refundListByPaymentForOrganization, "WHERE payment_id = ? AND organization_id = ?")
	assert.Contains(t, attemptGetByIDForOrganization, "WHERE id = ? AND organization_id = ?")
	assert.Contains(t, attemptListByPaymentForOrganization, "WHERE payment_id = ? AND organization_id = ?")
	assert.Contains(t, queryChannelConfigGetByIDForOrganization, "WHERE id = ? AND organization_id = ?")
	assert.Contains(t, queryChannelConfigUpdate, "WHERE id=? AND revision=? AND organization_id=?")
	assert.Contains(t, reconBatchGetByIDForOrganization, "WHERE id = ? AND organization_id = ?")
	assert.Contains(t, reconItemListForOrganization, "b.organization_id = ?")
	assert.Contains(t, reconItemResolveForOrganization, "b.organization_id = ?")
}

func TestReconItemQueriesMatchScannerProjection(t *testing.T) {
	for name, query := range map[string]string{
		"unscoped":     reconItemList,
		"organization": reconItemListForOrganization,
	} {
		t.Run(name, func(t *testing.T) {
			projection := strings.ReplaceAll(query, "i.", "")
			assert.Contains(t, projection, "resolved, resolution_state, approved_by, approved_at, resolved_by")
		})
	}
}

func TestChannelConfigsRepository_GetByIDForOrganization(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	columns := []string{
		"id", "organization_id", "provider_id", "channel", "environment",
		"config_sealed", "config_fingerprint", "config_set", "version_no", "status",
		"test_passed_at", "activated_at", "disabled_at", "created_at", "updated_at", "deleted_at", "revision",
	}
	mock.ExpectQuery(regexp.QuoteMeta(queryChannelConfigGetByIDForOrganization)).
		WithArgs(testPayID, testOrgID6).
		WillReturnRows(sqlmock.NewRows(columns).AddRow(
			testPayID, testOrgID6, nil, "alipay", "production",
			"sealed", "fingerprint", nil, 1, "draft",
			nil, nil, nil, fixedNow6, fixedNow6, nil, int64(1),
		))

	r := NewChannelConfigsRepository(db)
	cfg, err := r.GetByIDForOrganization(context.Background(), testPayID, testOrgID6)
	require.NoError(t, err)
	require.NotNil(t, cfg)
	assert.Equal(t, testOrgID6, cfg.OrganizationID)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestChannelConfigsRepository_UpdateZeroRowsClassifiesRevision(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(queryChannelConfigUpdate)).
		WithArgs("draft", sql.NullTime{}, sql.NullTime{}, sql.NullTime{}, sqlmock.AnyArg(),
			int64(2), "cfg-1", int64(1), testOrgID6).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta(queryChannelConfigRevision)).
		WithArgs("cfg-1", testOrgID6).
		WillReturnRows(sqlmock.NewRows([]string{"revision"}).AddRow(int64(3)))

	repo := NewChannelConfigsRepository(db)
	err := repo.Update(context.Background(), &domain.PayChannelConfig{
		ID: "cfg-1", OrganizationID: testOrgID6, Status: "draft", Revision: 1,
	})
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
	assert.Equal(t, int64(3), appErr.Meta["revision"])
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestReconRepository_UpdateBatchCarriesOrganization(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(reconBatchUpdate)).
		WithArgs("pending", 0, 0, 0, sqlmock.AnyArg(), int64(2), "batch-1", int64(1), testOrgID6).
		WillReturnResult(sqlmock.NewResult(0, 1))

	repo := NewReconRepository(db)
	batch := &domain.ReconBatch{ID: "batch-1", OrganizationID: testOrgID6, Status: "pending", Revision: 1}
	require.NoError(t, repo.UpdateBatch(context.Background(), batch))
	assert.Equal(t, int64(2), batch.Revision)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestReconRepository_GetBatchForOrganization(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	columns := []string{
		"id", "organization_id", "channel", "batch_date", "status",
		"diff_count", "total_local", "total_channel", "created_at", "updated_at", "deleted_at", "revision",
	}
	mock.ExpectQuery(regexp.QuoteMeta(reconBatchGetByIDForOrganization)).
		WithArgs("batch-1", testOrgID6).
		WillReturnRows(sqlmock.NewRows(columns).AddRow(
			"batch-1", testOrgID6, "alipay", fixedNow6, "pending",
			0, 0, 0, fixedNow6, fixedNow6, nil, int64(1),
		))

	r := NewReconRepository(db)
	b, err := r.GetBatchForOrganization(context.Background(), "batch-1", testOrgID6)
	require.NoError(t, err)
	require.NotNil(t, b)
	assert.Equal(t, testOrgID6, b.OrganizationID)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestReconRepository_ResolveItemForOrganization_ForeignTenantNotFound(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(reconItemResolveForOrganization)).
		WithArgs("ops", sqlmock.AnyArg(), sql.NullString{Valid: false}, "item-1", "foreign-org").
		WillReturnResult(sqlmock.NewResult(0, 0))

	r := NewReconRepository(db)
	err := r.ResolveItemForOrganization(context.Background(), "item-1", "foreign-org", "ops")
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
	assert.NoError(t, mock.ExpectationsWereMet())
}
