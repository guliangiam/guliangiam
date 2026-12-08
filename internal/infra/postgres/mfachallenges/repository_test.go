package mfachallenges

import (
	"context"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/mfachallenges"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRepositoryConsumeUsesRevisionAndState(t *testing.T) {
	for _, tc := range []struct {
		name     string
		tag      string
		wantCode apperrors.Code
	}{
		{name: "success", tag: "DELETE 1"},
		{name: "stale revision or state", tag: "DELETE 0", wantCode: apperrors.CodeConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			db := &shared.MockDBTX{ExecFn: func(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
				calls++
				assert.Equal(t, queryConsumeChallenge, query)
				assert.Equal(t, []any{"challenge-1", int64(7), "approved"}, args)
				return pgconn.NewCommandTag(tc.tag), nil
			}}
			repo := NewRepository(db)
			err := repo.Consume(context.Background(), &domain.Challenge{ID: "challenge-1", Revision: 7, State: "approved"})
			if tc.wantCode == "" {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
				assert.Equal(t, tc.wantCode, apperrors.FromError(err).Code)
			}
			assert.Equal(t, 1, calls)
		})
	}
}

func TestNewRepository(t *testing.T) {
	repo := NewRepository(nil)
	assert.NotNil(t, repo)
	assert.Nil(t, repo.db)
}
