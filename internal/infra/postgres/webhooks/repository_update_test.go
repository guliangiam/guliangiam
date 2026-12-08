package webhooks

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"

	domain "github.com/guliangiam/guliangiam/internal/domain/webhooks"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func TestUpdate_QueryRowError(t *testing.T) {
	ctx := context.Background()
	webhook := &domain.Webhook{}
	mockDB := &shared.MockDBTX{
		QueryRowFn: func(ctx context.Context, sql string, args ...any) pgx.Row {
			return shared.NewMockRow(nil, fmt.Errorf("db error"))
		},
	}
	repo := NewRepository(mockDB)
	err := repo.Update(ctx, webhook)
	assert.Error(t, err)
}

func TestUpdate_RevisionConflict(t *testing.T) {
	ctx := context.Background()
	webhook := &domain.Webhook{ID: "webhook-1", OrganizationID: "org-1", Revision: 3}
	mockDB := &shared.MockDBTX{
		QueryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
			if sql == queryUpdateWebhook {
				return shared.NewMockRow(nil, pgx.ErrNoRows)
			}
			assert.Equal(t, querySelectWebhookRevision, sql)
			assert.Equal(t, []any{"webhook-1", "org-1"}, args)
			return shared.NewMockRow([]any{int64(9)}, nil)
		},
	}
	err := NewRepository(mockDB).Update(ctx, webhook)
	var appErr *apperrors.Error
	assert.ErrorAs(t, err, &appErr)
	if appErr != nil {
		assert.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
		assert.Equal(t, int64(9), appErr.Meta["revision"])
	}
}

func TestUpdate_Success(t *testing.T) {
	ctx := context.Background()
	webhook := &domain.Webhook{}
	mockDB := &shared.MockDBTX{
		QueryRowFn: func(ctx context.Context, sql string, args ...any) pgx.Row {
			return shared.NewMockRow([]any{int64(2)}, nil)
		},
	}
	repo := NewRepository(mockDB)
	err := repo.Update(ctx, webhook)
	assert.NoError(t, err)
	assert.Equal(t, int64(2), webhook.Revision)
}
