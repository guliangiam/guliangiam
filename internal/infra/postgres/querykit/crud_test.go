package querykit_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/infra/postgres/querykit"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func TestInsertRendersParameterizedStatement(t *testing.T) {
	db := &fakeExecer{tags: []pgconn.CommandTag{pgconn.NewCommandTag("INSERT 0 1")}}
	tag, err := querykit.Insert(context.Background(), db, mustTable(t, "users"),
		querykit.MustCols("id", "username"), []any{"id-1", "admin"})
	require.NoError(t, err)
	require.Equal(t, int64(1), tag.RowsAffected())
	require.Equal(t, "INSERT INTO guliangiam.users (id, username) VALUES ($1, $2)", db.sqls[0])
	require.Equal(t, []any{"id-1", "admin"}, db.args[0])
}

func TestInsertRejectsMismatchedValues(t *testing.T) {
	_, err := querykit.Insert(context.Background(), &fakeExecer{}, mustTable(t, "users"),
		querykit.MustCols("id", "username"), []any{"id-1"})
	require.Error(t, err)
}

func TestAssignmentsRenderSetList(t *testing.T) {
	clause, args, next := querykit.NewAssignments().
		Set("display_name", "Admin").
		Set("revision", 4).
		SQL(3)
	require.Equal(t, "display_name = $3, revision = $4", clause)
	require.Equal(t, []any{"Admin", 4}, args)
	require.Equal(t, 5, next)
	require.Error(t, querykit.NewAssignments().Set("bad column", 1).Err())
}

func TestUpdateRequiresPredicate(t *testing.T) {
	_, err := querykit.Update(context.Background(), &fakeExecer{}, mustTable(t, "users"),
		querykit.NewAssignments().Set("revision", 2), querykit.NewFilter())
	require.Error(t, err)

	_, err = querykit.Update(context.Background(), &fakeExecer{}, mustTable(t, "users"),
		querykit.NewAssignments(), querykit.NewFilter().Eq("id", "x"))
	require.Error(t, err)
}

func TestUpdateRendersSetThenWhere(t *testing.T) {
	db := &fakeExecer{tags: []pgconn.CommandTag{pgconn.NewCommandTag("UPDATE 1")}}
	affected, err := querykit.Update(context.Background(), db, mustTable(t, "users"),
		querykit.NewAssignments().Set("display_name", "Admin"),
		querykit.NewFilter().Eq("id", "id-1").Eq("organization_id", "org-1"))
	require.NoError(t, err)
	require.Equal(t, int64(1), affected)
	require.Equal(t,
		"UPDATE guliangiam.users SET display_name = $1 WHERE id = $2 AND organization_id = $3",
		db.sqls[0])
	require.Equal(t, []any{"Admin", "id-1", "org-1"}, db.args[0])
}

func TestDeleteRequiresPredicateAndMapsErrors(t *testing.T) {
	_, err := querykit.Delete(context.Background(), &fakeExecer{}, mustTable(t, "users"), querykit.NewFilter())
	require.Error(t, err)

	db := &fakeExecer{errs: []error{errors.New("boom")}}
	_, err = querykit.Delete(context.Background(), db, mustTable(t, "users"),
		querykit.NewFilter().Eq("id", "id-1"))
	require.Error(t, err)
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodeInternal, appErr.Code)
}

func TestUpdateMapsConstraintViolation(t *testing.T) {
	db := &fakeExecer{errs: []error{&pgconn.PgError{Code: "23514"}}}
	_, err := querykit.Update(context.Background(), db, mustTable(t, "users"),
		querykit.NewAssignments().Set("revision", 2),
		querykit.NewFilter().Eq("id", "id-1"))
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodeUnprocessableEntity, appErr.Code)
}
