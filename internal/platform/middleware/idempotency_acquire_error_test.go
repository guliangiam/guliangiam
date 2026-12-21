package middleware

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// F8：幂等 gate 的 fail-closed 语义只适用于「基础设施故障」。
// 仓储已经把「目标资源不存在」翻译成带类型的平台错误（例如组织外键 23503 →
// 404），中间件必须原样下传；无条件改写成 500 会把 404 吞掉。

func TestIdempotencyMiddleware_TypedAcquireErrorKeepsContractStatusCode(t *testing.T) {
	repo := &stubIdempotencyRepository{acquireErr: apperrors.NewNotFound("organization not found")}

	recorder := serveIdempotency(repo, strings.NewReader(`{}`), "req-typed")

	require.Equal(t, http.StatusNotFound, recorder.Code, recorder.Body.String())
	var payload map[string]any
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
	errBody, ok := payload["error"].(map[string]any)
	require.True(t, ok, recorder.Body.String())
	assert.Equal(t, string(apperrors.CodeNotFound), errBody["code"])
	assert.Equal(t, "organization not found", errBody["message"])
}

func TestIdempotencyMiddleware_UntypedAcquireErrorFailsClosedAsInternal(t *testing.T) {
	repo := &stubIdempotencyRepository{acquireErr: errors.New("dial tcp 10.0.0.1: connection refused")}

	recorder := serveIdempotency(repo, strings.NewReader(`{}`), "req-untyped")

	require.Equal(t, http.StatusInternalServerError, recorder.Code, recorder.Body.String())
	assert.NotContains(t, recorder.Body.String(), "connection refused", "驱动细节不得外泄")
}
