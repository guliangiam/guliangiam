package main

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	cryptotest "github.com/guliangiam/guliangiam/internal/platform/crypto/cryptotest"
	platformdb "github.com/guliangiam/guliangiam/internal/platform/db"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

func TestValidateReencryptRLSContext(t *testing.T) {
	cases := []struct {
		name    string
		allowed bool
		wantErr bool
	}{
		{name: "system role can see all tenants", allowed: true},
		{name: "restricted role cannot prove completion", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()

			mock.ExpectQuery(regexp.QuoteMeta(`SELECT guliangiam.is_super_admin()`)).
				WillReturnRows(sqlmock.NewRows([]string{"is_super_admin"}).AddRow(tc.allowed))

			err = validateReencryptRLSContext(context.Background(), db)
			if tc.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "system RLS context")
			} else {
				require.NoError(t, err)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestValidateReencryptRLSContext_QueryFailure(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	queryErr := errors.New("RLS lookup failed")
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT guliangiam.is_super_admin()`)).
		WillReturnError(queryErr)

	err = validateReencryptRLSContext(context.Background(), db)
	require.Error(t, err)
	assert.ErrorIs(t, err, queryErr)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestRunRejectsRestrictedRLSContextBeforeScan(t *testing.T) {
	t.Setenv("ENCRYPTION_KEY_CURRENT", cryptotest.Key)
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer sqlDB.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT guliangiam.is_super_admin()`)).
		WillReturnRows(sqlmock.NewRows([]string{"is_super_admin"}).AddRow(false))

	opened := false
	exitCode := runWithDatabaseOpener([]string{
		"-dsn", "postgres://worker@localhost/guliangiam",
		"-once", "-checkpoint", "",
	}, func(ctx context.Context, dsn string) (*sql.DB, func(), error) {
		opened = true
		assert.Equal(t, "postgres://worker@localhost/guliangiam", dsn)
		assert.Equal(t, tenantctx.TenantFilterSystem, tenantctx.TenantScopeFromContext(ctx).Mode)
		return sqlDB, func() {}, nil
	})

	assert.True(t, opened)
	assert.Equal(t, 1, exitCode)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestOpenReencryptDatabaseUsesGuardedPoolFactory(t *testing.T) {
	original := newReencryptPool
	t.Cleanup(func() { newReencryptPool = original })
	factoryErr := errors.New("guarded pool factory called")
	called := false
	newReencryptPool = func(ctx context.Context, cfg platformdb.PostgresConfig) (*pgxpool.Pool, error) {
		called = true
		assert.NoError(t, ctx.Err())
		assert.Equal(t, "postgres://worker@localhost/guliangiam", cfg.DataSourceName)
		return nil, factoryErr
	}

	_, _, err := openReencryptDatabase(context.Background(), "postgres://worker@localhost/guliangiam")
	require.ErrorIs(t, err, factoryErr)
	assert.True(t, called)
}

func TestOpenReencryptDatabaseSkipsAdminDatabase(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	_, _, err := openReencryptDatabase(ctx, "postgres://worker@127.0.0.1:1/guliangiam?sslmode=disable&connect_timeout=1")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "postgres admin database")
}
