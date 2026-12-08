package records

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/records"
)

func TestAuditDisplayNamesPostgres(t *testing.T) {
	dsn := os.Getenv("GIAM_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("GIAM_TEST_PG_DSN is not set; skipping real PostgreSQL audit-display test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()
	require.NoError(t, pool.Ping(ctx))

	orgID := uuid.NewString()
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), time.Minute)
		defer cleanupCancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM guliangiam.records WHERE organization_id = $1::uuid`, orgID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM guliangiam.organizations WHERE id = $1::uuid`, orgID)
	})
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name) VALUES ($1::uuid, $2, 'Audit Display Org')`, orgID, "audit-display-"+orgID)
	require.NoError(t, err)
	actorID, appID, roleID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.users (id, organization_id, username) VALUES ($1::uuid, $2::uuid, 'audit-actor')`, actorID, orgID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.user_profiles (user_id, display_name) VALUES ($1::uuid, 'Audit Actor')`, actorID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.applications (id, organization_id, slug, display_name) VALUES ($1::uuid, $2::uuid, 'audit-portal', 'Audit Portal')`, appID, orgID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.roles (id, organization_id, name, display_name) VALUES ($1::uuid, $2::uuid, 'auditor', 'Auditor')`, roleID, orgID)
	require.NoError(t, err)

	repo := NewRepository(pool)
	now := time.Now().UTC()
	for _, record := range []*domain.Record{
		{ID: uuid.NewString(), OrganizationID: orgID, ActorID: actorID, Action: "role.updated", ResourceType: "role", ResourceID: roleID, CreatedAt: now},
		{ID: uuid.NewString(), OrganizationID: orgID, ActorID: actorID, Action: "application.update.failed", ResourceType: "Application", ResourceID: appID, CreatedAt: now.Add(time.Second)},
		{ID: uuid.NewString(), OrganizationID: orgID, ActorID: actorID, Action: "missing.updated", ResourceType: "role", ResourceID: uuid.NewString(), CreatedAt: now.Add(2 * time.Second)},
		{ID: uuid.NewString(), OrganizationID: orgID, ActorID: actorID, Action: "auth.login.failed", ResourceType: "session", ResourceID: "", Metadata: map[string]any{"username": "unknown-user", "applicationId": appID}, CreatedAt: now.Add(3 * time.Second)},
	} {
		require.NoError(t, repo.Create(ctx, record))
	}

	t.Run("raw record list projects names without changing identifiers", func(t *testing.T) {
		items, total, err := repo.List(ctx, domain.ListQuery{OrganizationID: orgID, Action: "role.updated", Page: 1, PageSize: 10})
		require.NoError(t, err)
		require.Equal(t, int64(1), total)
		require.Len(t, items, 1)
		assert.Equal(t, actorID, items[0].ActorID)
		assert.Equal(t, "Audit Actor", items[0].ActorName)
		assert.Equal(t, roleID, items[0].ResourceID)
		assert.Equal(t, "Auditor", items[0].ResourceName)
	})

	t.Run("raw record search projects application names", func(t *testing.T) {
		items, total, err := repo.Search(ctx, domain.SearchCriteria{OrganizationID: orgID, Action: "application.update.failed", Page: 1, PageSize: 10})
		require.NoError(t, err)
		require.Equal(t, int64(1), total)
		require.Len(t, items, 1)
		assert.Equal(t, appID, items[0].ApplicationID)
		assert.Equal(t, "Audit Portal", items[0].ApplicationName)
	})

	t.Run("operation projects actor organization and target names", func(t *testing.T) {
		items, total, err := repo.ListAuditLogs(ctx, domain.AuditLogQuery{OrganizationID: orgID, Category: domain.AuditCategoryOperation, Keyword: "role.updated", Page: 1, PageSize: 10})
		require.NoError(t, err)
		require.Equal(t, int64(1), total)
		require.Len(t, items, 1)
		assert.Equal(t, "Audit Actor", items[0].ActorName)
		assert.Equal(t, "Audit Display Org", items[0].OrganizationName)
		assert.Equal(t, "Auditor", items[0].ResourceName)
	})

	t.Run("application filter accepts singular capitalized resource type", func(t *testing.T) {
		items, total, err := repo.ListAuditLogs(ctx, domain.AuditLogQuery{OrganizationID: orgID, Category: domain.AuditCategoryError, ApplicationID: appID, Page: 1, PageSize: 10})
		require.NoError(t, err)
		require.Equal(t, int64(2), total)
		require.Len(t, items, 2)
		actions := []string{items[0].Action, items[1].Action}
		assert.ElementsMatch(t, []string{"application.update.failed", "auth.login.failed"}, actions)
		for _, item := range items {
			assert.Equal(t, appID, item.ApplicationID)
			assert.Equal(t, "Audit Portal", item.ApplicationName)
		}
	})

	t.Run("deleted target retains identifier", func(t *testing.T) {
		items, _, err := repo.ListAuditLogs(ctx, domain.AuditLogQuery{OrganizationID: orgID, Category: domain.AuditCategoryOperation, Keyword: "missing.updated", Page: 1, PageSize: 10})
		require.NoError(t, err)
		require.Len(t, items, 1)
		assert.Equal(t, "Audit Actor", items[0].ActorName)
		assert.NotEmpty(t, items[0].ResourceID)
		assert.Empty(t, items[0].ResourceName)
	})

	t.Run("non-time sort keeps pagination deterministic across display joins", func(t *testing.T) {
		firstID, secondID := uuid.NewString(), uuid.NewString()
		for _, id := range []string{firstID, secondID} {
			require.NoError(t, repo.Create(ctx, &domain.Record{
				ID: id, OrganizationID: orgID, ActorID: actorID, Action: "sort.same",
				ResourceType: "role", ResourceID: roleID, CreatedAt: now.Add(4 * time.Second),
			}))
		}
		if firstID > secondID {
			firstID, secondID = secondID, firstID
		}

		for _, tc := range []struct {
			name string
			read func(page int) ([]*domain.Record, error)
		}{
			{
				name: "list",
				read: func(page int) ([]*domain.Record, error) {
					items, _, err := repo.List(ctx, domain.ListQuery{
						OrganizationID: orgID, Action: "sort.same", Page: page, PageSize: 1,
						SortField: "action", SortOrder: "asc",
					})
					return items, err
				},
			},
			{
				name: "search",
				read: func(page int) ([]*domain.Record, error) {
					items, _, err := repo.Search(ctx, domain.SearchCriteria{
						OrganizationID: orgID, Action: "sort.same", Page: page, PageSize: 1,
						SortField: "action", SortOrder: "asc",
					})
					return items, err
				},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				firstPage, err := tc.read(1)
				require.NoError(t, err)
				require.Len(t, firstPage, 1)
				assert.Equal(t, firstID, firstPage[0].ID)
				secondPage, err := tc.read(2)
				require.NoError(t, err)
				require.Len(t, secondPage, 1)
				assert.Equal(t, secondID, secondPage[0].ID)
			})
		}
	})

	t.Run("failed login resolves metadata application name", func(t *testing.T) {
		items, total, err := repo.ListLoginLogs(ctx, domain.LoginLogQuery{OrganizationID: orgID, Result: domain.AuditResultFailure, ApplicationID: appID, Page: 1, PageSize: 10})
		require.NoError(t, err)
		require.Equal(t, int64(1), total)
		require.Len(t, items, 1)
		assert.Equal(t, "Audit Portal", items[0].ApplicationName)
		assert.Equal(t, "Audit Display Org", items[0].OrganizationName)
	})
}
