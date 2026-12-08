package shared

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

var ErrConcurrentModification = apperrors.New(apperrors.CodePreconditionFailed, "concurrent modification detected: revision mismatch")

func CheckAffectedRows(rowsAffected int64) error {
	if rowsAffected == 0 {
		return apperrors.New(apperrors.CodePreconditionFailed, "revision conflict: record was modified by another transaction")
	}
	return nil
}

// ClassifyRevisionZeroRows resolves an ambiguous CAS zero-row result inside
// the same transaction/connection. currentRevisionQuery must select exactly
// one revision and carry the same tenant/soft-delete visibility predicates as
// the UPDATE. A missing row stays NotFound; an existing row whose revision is
// not the expected pre-update value is 412 with Meta.revision.
//
// expectedRevision is the revision used in the UPDATE WHERE clause, not the
// incremented value held by the aggregate. Equal revisions return nil for
// dialects whose RowsAffected can be zero for a no-op update; callers may then
// perform their normal revision readback.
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
	err := db.QueryRow(ctx, currentRevisionQuery, args...).Scan(&currentRevision)
	if errors.Is(err, pgx.ErrNoRows) {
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

// ReadCurrentRevision performs the no-op readback after ClassifyRevisionZeroRows
// has confirmed that the row still carries the expected revision. It uses the
// same scoped query and arguments as the classifier so a concurrent disappearance
// between the two reads is still reported as NotFound rather than a driver error.
func ReadCurrentRevision(
	ctx context.Context,
	db DBTX,
	currentRevisionQuery string,
	notFoundMessage string,
	args ...any,
) (int64, error) {
	var currentRevision int64
	err := db.QueryRow(ctx, currentRevisionQuery, args...).Scan(&currentRevision)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, apperrors.NewNotFound(notFoundMessage)
	}
	if err != nil {
		return 0, err
	}
	return currentRevision, nil
}
