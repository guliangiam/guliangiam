package tickets

import (
	"context"
	"errors"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/tickets"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeDBTX struct {
	execQuery string
	execArgs  []any
	execTag   pgconn.CommandTag
	execErr   error
	queryRow  pgx.Row
}

func (f *fakeDBTX) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	f.execQuery = query
	f.execArgs = args
	return f.execTag, f.execErr
}

func (f *fakeDBTX) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected Query call")
}

func (f *fakeDBTX) QueryRow(context.Context, string, ...any) pgx.Row {
	return f.queryRow
}

type rowFunc func(...any) error

func (f rowFunc) Scan(dest ...any) error { return f(dest...) }

func updateTicket() *domain.Ticket {
	return &domain.Ticket{
		ID:             "00000000-0000-0000-0000-000000000002",
		OrganizationID: "00000000-0000-0000-0000-000000000001",
		DisplayName:    "Updated Ticket",
		Type:           "bug",
		Status:         "resolved",
		Priority:       "P2",
		Assignee:       "00000000-0000-0000-0000-000000000003",
		Description:    "fixed",
		UpdatedAt:      time.Date(2026, 9, 24, 10, 0, 0, 0, time.UTC),
		Revision:       2,
	}
}

func TestNewRepository(t *testing.T) {
	repo := NewRepository(nil)
	assert.NotNil(t, repo)
	assert.Nil(t, repo.db)
}

func TestRepositoryUpdatePinsReadRevision(t *testing.T) {
	db := &fakeDBTX{execTag: pgconn.NewCommandTag("UPDATE 1")}
	repo := NewRepository(db)

	require.NoError(t, repo.Update(context.Background(), updateTicket()))
	assert.Contains(t, db.execQuery, "AND revision=$13")
	require.Len(t, db.execArgs, 13)
	assert.Equal(t, int64(1), db.execArgs[12])
}

func TestRepositoryUpdateRevisionConflict(t *testing.T) {
	db := &fakeDBTX{
		execTag: pgconn.NewCommandTag("UPDATE 0"),
		queryRow: rowFunc(func(dest ...any) error {
			*(dest[14].(*int64)) = 3
			return nil
		}),
	}
	repo := NewRepository(db)

	err := repo.Update(context.Background(), updateTicket())
	require.Error(t, err)
	appErr := apperrors.FromError(err)
	assert.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
	assert.Equal(t, int64(3), appErr.Meta["revision"])
}

func TestRepositoryUpdateNotFound(t *testing.T) {
	db := &fakeDBTX{
		execTag:  pgconn.NewCommandTag("UPDATE 0"),
		queryRow: rowFunc(func(...any) error { return pgx.ErrNoRows }),
	}
	repo := NewRepository(db)

	err := repo.Update(context.Background(), updateTicket())
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeNotFound, apperrors.FromError(err).Code)
}

func TestRepositoryUpdateDoesNotMaskLookupFailure(t *testing.T) {
	lookupErr := errors.New("lookup failed")
	db := &fakeDBTX{
		execTag:  pgconn.NewCommandTag("UPDATE 0"),
		queryRow: rowFunc(func(...any) error { return lookupErr }),
	}
	repo := NewRepository(db)

	err := repo.Update(context.Background(), updateTicket())
	require.Error(t, err)
	assert.ErrorIs(t, err, lookupErr)
}
