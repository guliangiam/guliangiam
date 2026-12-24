package actions

import (
	"context"
	"testing"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// F8：合法 UUID 但不存在（或跨租户）必须落成 404 not_found。
// 仓储把 pgx.ErrNoRows / sql.ErrNoRows 原样上抛，翻译必须发生在 app 层，
// 否则 route.WriteError 只能给 500。

func TestServiceGet_MissingActionIsNotFound(t *testing.T) {
	svc, repo, _ := newRunFixture(fxEchoIdle)
	repo.action = nil

	_, err := svc.Get(context.Background(), runOrgID, runActionID)

	require.Error(t, err)
	appErr := apperrors.FromError(err)
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
	assert.Equal(t, "action not found", appErr.Message)
}

func TestServiceGet_CrossOrganizationIsNotFound(t *testing.T) {
	svc, repo, _ := newRunFixture(fxEchoIdle)
	repo.action.OrganizationID = "99999999-9999-9999-9999-999999999999"

	_, err := svc.Get(context.Background(), runOrgID, runActionID)

	require.Error(t, err)
	assert.Equal(t, apperrors.CodeNotFound, apperrors.FromError(err).Code)
}

func TestServiceRun_MissingActionIsNotFound(t *testing.T) {
	svc, repo, uow := newRunFixture(fxEchoIdle)
	repo.action = nil

	_, err := svc.Run(runContext(), runOrgID, runActionID, nil)

	require.Error(t, err)
	assert.Equal(t, apperrors.CodeNotFound, apperrors.FromError(err).Code)
	assert.Empty(t, repo.created, "不存在时不得落执行日志")
	assert.Empty(t, uow.records.created)
	assert.Empty(t, uow.outbox.events)
}

func TestServicePublishVersion_MissingActionIsNotFound(t *testing.T) {
	svc, repo, _ := newRunFixture(fxEchoIdle)
	repo.action = nil

	_, err := svc.PublishVersion(context.Background(), PublishVersionCommand{
		OrganizationID: runOrgID,
		ActionID:       runActionID,
		Code:           "export default () => 1",
	})

	require.Error(t, err)
	assert.Equal(t, apperrors.CodeNotFound, apperrors.FromError(err).Code)
}
