package shared

import (
	"context"
	"database/sql"
	"errors"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// TransactionOptions aligns MySQL's default REPEATABLE READ with PostgreSQL
// READ COMMITTED for optimistic-lock classification. An UPDATE is a current
// read, but the subsequent existence/revision probe must observe a concurrent
// winner's committed row; an RR snapshot established by an earlier app pre-read
// could otherwise report the stale expected revision as a no-op.
var TransactionOptions = &sql.TxOptions{Isolation: sql.LevelReadCommitted}

// ClassifyRevisionZeroRows is the MySQL counterpart of
// postgres/shared.ClassifyRevisionZeroRows. The query uses '?' placeholders
// and must preserve the UPDATE's tenant/soft-delete visibility predicates.
func ClassifyRevisionZeroRows(
	ctx context.Context,
	db DBTX,
	currentRevisionQuery string,
	resource string,
	notFoundMessage string,
	expectedRevision int64,
	args ...any,
) error {
	var currentRevision int64
	err := db.QueryRowContext(ctx, currentRevisionQuery, args...).Scan(&currentRevision)
	if errors.Is(err, sql.ErrNoRows) {
		return apperrors.NewNotFound(notFoundMessage)
	}
	if err != nil {
		return err
	}
	if currentRevision == expectedRevision {
		return nil
	}
	return apperrors.NewRevisionMismatch(resource, currentRevision)
}
