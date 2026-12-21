package idempotency

import (
	stderrors "errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// F8：目标组织不存在时，幂等 gate 的 INSERT 会因 organization_id 外键以 23503 失败。
// 这是「调用方指向的资源不存在」→ 404，不是基础设施故障 → 500。

func TestClassifyAcquireFailure_OrganizationForeignKeyIsNotFound(t *testing.T) {
	err := &pgconn.PgError{
		Code:           "23503",
		ConstraintName: orgForeignKeyConstraint,
		Detail:         `Key (organization_id)=(11111111-1111-7111-8111-111111111111) is not present in table "organizations".`,
	}

	got := classifyAcquireFailure(err, "idempotency: try acquire")

	appErr := apperrors.FromError(got)
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
	assert.Equal(t, "organization not found", appErr.Message)
}

// 其他外键/其他唯一冲突不得被误判成 404（保持既有 internal 语义）。
func TestClassifyAcquireFailure_OtherForeignKeyStaysInternal(t *testing.T) {
	err := &pgconn.PgError{Code: "23503", ConstraintName: "fk_something_else"}

	got := classifyAcquireFailure(err, "idempotency: try acquire")

	assert.Equal(t, apperrors.CodeInternal, apperrors.FromError(got).Code)
}

func TestClassifyAcquireFailure_WrappedDriverErrorStillClassified(t *testing.T) {
	wrapped := stderrors.Join(&pgconn.PgError{Code: "23503", ConstraintName: orgForeignKeyConstraint}, stderrors.New("context"))

	got := classifyAcquireFailure(wrapped, "idempotency: try acquire")

	assert.Equal(t, apperrors.CodeNotFound, apperrors.FromError(got).Code)
}

func TestClassifyAcquireFailure_TransportErrorStaysInternal(t *testing.T) {
	got := classifyAcquireFailure(stderrors.New("dial tcp: connection refused"), "idempotency: try acquire")

	assert.Equal(t, apperrors.CodeInternal, apperrors.FromError(got).Code)
}
