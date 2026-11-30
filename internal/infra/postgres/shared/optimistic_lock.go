package shared

import (
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

var ErrConcurrentModification = apperrors.New(apperrors.CodePreconditionFailed, "concurrent modification detected: revision mismatch")

func CheckAffectedRows(rowsAffected int64) error {
	if rowsAffected == 0 {
		return apperrors.New(apperrors.CodePreconditionFailed, "revision conflict: record was modified by another transaction")
	}
	return nil
}
