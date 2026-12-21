package notificationledger

import (
	"errors"

	mysqldriver "github.com/go-sql-driver/mysql"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// mapWriteError 把 MySQL 约束错误翻译成稳定的应用错误，避免 500 泄露 SQL 细节。
//
//	1062 duplicate entry            → conflict
//	1451/1452 外键（删除受限/引用不存在）→ invalid argument
//	3819 check constraint violated  → invalid argument
func mapWriteError(err error, message string) error {
	var mysqlErr *mysqldriver.MySQLError
	if errors.As(err, &mysqlErr) {
		switch mysqlErr.Number {
		case 1062: // ER_DUP_ENTRY
			return apperrors.WrapConflict(err, message+": duplicate key")
		case 1451, 1452, 3819: // ER_ROW_IS_REFERENCED_2 / ER_NO_REFERENCED_ROW_2 / ER_CHECK_CONSTRAINT_VIOLATED
			return apperrors.WrapInvalidArgument(err, message)
		}
	}
	return apperrors.WrapInternal(err, message)
}
