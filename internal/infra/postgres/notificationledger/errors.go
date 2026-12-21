package notificationledger

import (
	"errors"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/jackc/pgx/v5/pgconn"
)

// mapWriteError 把数据库约束错误翻译成稳定的应用错误，避免 500 泄露 SQL 细节。
func mapWriteError(err error, message string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505": // unique_violation
			return apperrors.WrapConflict(err, message+": duplicate key")
		case "23503", "23514", "23502": // fk / check / not-null
			return apperrors.WrapInvalidArgument(err, message)
		}
	}
	return apperrors.WrapInternal(err, message)
}
