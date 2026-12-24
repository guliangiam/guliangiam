package platform_admins

import (
	"context"
	"testing"

	platformadmins "github.com/guliangiam/guliangiam/internal/domain/platform_admins"
	platformerrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// F8：POST /api/v1/platform-admin-scopes/{id}:approve 对合法但不存在的 scope
// 必须返回 404 not_found。修复前 ApproveScope 无条件 WrapInternal 仓储错误，
// 把仓储已经翻译好的 NotFound 重新包成 CodeInternal → 500。

func pendingScope(ownerID string) *platformadmins.PlatformAdminScope {
	return &platformadmins.PlatformAdminScope{
		ID:              "scope-1",
		PlatformAdminID: ownerID,
		ScopeType:       platformadmins.ScopeTypeAll,
	}
}

func TestApproveScope_MissingScopeIsNotFound(t *testing.T) {
	svc := newScopeTestService(t, scopeTestAdmins(), &scopeRepoStub{})

	err := svc.ApproveScope(context.Background(), ApproveScopeCommand{
		ScopeID:    "11111111-1111-7111-8111-111111111111",
		ApproverID: "user-2",
	})

	require.Error(t, err)
	var pe *platformerrors.Error
	require.ErrorAs(t, err, &pe)
	assert.Equal(t, platformerrors.CodeNotFound, pe.Code)
	assert.Equal(t, "scope not found", pe.Message)
}

func TestApproveScope_MissingOwnerIsNotFound(t *testing.T) {
	scopes := &scopeRepoStub{scope: pendingScope("pa-missing")}
	svc := newScopeTestService(t, scopeTestAdmins(), scopes)

	err := svc.ApproveScope(context.Background(), ApproveScopeCommand{
		ScopeID:    "scope-1",
		ApproverID: "user-2",
	})

	require.Error(t, err)
	var pe *platformerrors.Error
	require.ErrorAs(t, err, &pe)
	assert.Equal(t, platformerrors.CodeNotFound, pe.Code)
	assert.False(t, scopes.approveCall, "审批失败时不得落库")
}

func TestApproveScope_MissingApproverIsNotFound(t *testing.T) {
	scopes := &scopeRepoStub{scope: pendingScope("pa-1")}
	svc := newScopeTestService(t, scopeTestAdmins(), scopes)

	err := svc.ApproveScope(context.Background(), ApproveScopeCommand{
		ScopeID:    "scope-1",
		ApproverID: "user-outsider",
	})

	require.Error(t, err)
	var pe *platformerrors.Error
	require.ErrorAs(t, err, &pe)
	assert.Equal(t, platformerrors.CodeNotFound, pe.Code)
	assert.False(t, scopes.approveCall)
}
