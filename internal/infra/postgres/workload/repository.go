package workload

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	domain "github.com/guliangiam/guliangiam/internal/domain/workload"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/querykit"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

type Repository struct{ db shared.DBTX }

func NewRepository(db shared.DBTX) Repository { return Repository{db: db} }

var _ domain.Repository = Repository{}

type scannable interface {
	Scan(dest ...any) error
}

func (r Repository) ListPools(ctx context.Context, q domain.ListPoolsQuery) ([]*domain.Pool, int64, error) {
	page := querykit.NewPage(q.Page, q.PageSize)
	result, err := querykit.List(ctx, r.db, querykit.Query{
		Table:   identityPools,
		Select:  poolSelect,
		Filter:  querykit.NewFilter().Eq("organization_id", q.OrganizationID),
		OrderBy: "ORDER BY name DESC, id ASC",
		Page:    &page,
	}, func(rows pgx.Rows) (*domain.Pool, error) {
		var p domain.Pool
		if err := rows.Scan(&p.ID, &p.OrganizationID, &p.Name, &p.DisplayName, &p.Description, &p.CreatedAt, &p.UpdatedAt, &p.Revision); err != nil {
			return nil, err
		}
		return &p, nil
	})
	if err != nil {
		return nil, 0, err
	}
	return result.Items, result.Total, nil
}

func (r Repository) GetPool(ctx context.Context, id, orgID string) (*domain.Pool, error) {
	return querykit.Get(ctx, r.db, querykit.Query{
		Table:  identityPools,
		Select: poolSelect,
		Filter: querykit.NewFilter().Eq("id", id).Eq("organization_id", orgID),
	}, func(row pgx.Row) (*domain.Pool, error) {
		var p domain.Pool
		if err := row.Scan(&p.ID, &p.OrganizationID, &p.Name, &p.DisplayName, &p.Description, &p.CreatedAt, &p.UpdatedAt, &p.Revision); err != nil {
			return nil, err
		}
		return &p, nil
	})
}

func (r Repository) CreatePool(ctx context.Context, p *domain.Pool) error {
	_, err := r.db.Exec(ctx, qInsertPool, p.ID, p.OrganizationID, p.Name, p.DisplayName, p.Description)
	return err
}

func (r Repository) ListTrusts(ctx context.Context, q domain.ListTrustsQuery) ([]*domain.FederationTrust, int64, error) {
	// 省略的过滤条件（空串）不加谓词，因此不再需要 `$1 = '' OR ...` 的
	// NULLIF 写法，参数个数也随条件变化。
	filter := querykit.NewFilter().
		EqNonEmpty("organization_id", q.OrganizationID).
		EqNonEmpty("pool_id", q.PoolID)
	page := querykit.NewPage(q.Page, q.PageSize)
	result, err := querykit.List(ctx, r.db, querykit.Query{
		Table:   federationTrusts,
		Select:  trustSelect,
		Filter:  filter,
		OrderBy: "ORDER BY name DESC, id ASC",
		Page:    &page,
	}, func(rows pgx.Rows) (*domain.FederationTrust, error) {
		return scanTrustRow(rows)
	})
	if err != nil {
		return nil, 0, err
	}
	return result.Items, result.Total, nil
}

func (r Repository) GetTrust(ctx context.Context, id, orgID string) (*domain.FederationTrust, error) {
	return querykit.Get(ctx, r.db, querykit.Query{
		Table:  federationTrusts,
		Select: trustSelect,
		Filter: querykit.NewFilter().Eq("id", id).Eq("organization_id", orgID),
	}, func(row pgx.Row) (*domain.FederationTrust, error) {
		return scanTrustRow(row)
	})
}

func (r Repository) FindActiveTrustsByIssuer(ctx context.Context, issuer string) ([]*domain.FederationTrust, error) {
	built := querykit.Query{
		Table:   federationTrusts,
		Select:  trustSelect,
		Filter:  querykit.NewFilter().Eq("issuer", issuer).Eq("status", "active"),
		OrderBy: "ORDER BY name DESC, id ASC",
	}
	statement, args, err := built.SelectSQL()
	if err != nil {
		return nil, err
	}
	rows, err := r.db.Query(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []*domain.FederationTrust{}
	for rows.Next() {
		t, err := scanTrustRow(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, t)
	}
	return items, rows.Err()
}

func (r Repository) CreateTrust(ctx context.Context, t *domain.FederationTrust) error {
	_, err := r.db.Exec(ctx, qInsertTrust, t.ID, t.OrganizationID, t.PoolID, t.Name, t.Issuer, t.JWKSURI, t.Audience, t.Subjects)
	return err
}

func scanTrustRow(s scannable) (*domain.FederationTrust, error) {
	var t domain.FederationTrust
	var status string
	if err := s.Scan(&t.ID, &t.OrganizationID, &t.PoolID, &t.Name, &t.Issuer, &t.JWKSURI, &t.Audience, &t.Subjects, &status, &t.CreatedAt, &t.UpdatedAt, &t.Revision); err != nil {
		return nil, err
	}
	t.Status = domain.FederationTrustStatus(status)
	return &t, nil
}

func (r Repository) SetTrustStatus(ctx context.Context, id, orgID string, newStatus domain.FederationTrustStatus) error {
	if newStatus != domain.TrustStatusActive && newStatus != domain.TrustStatusDisabled {
		return apperrors.NewInvalidArgument("trust status must be active or disabled")
	}
	result, err := r.db.Exec(ctx, qUpdateTrustStatus, string(newStatus), id, orgID)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return apperrors.NewConflict("federation trust status conflict")
	}
	return nil
}

func (r Repository) DeleteTrust(ctx context.Context, id, orgID string) error {
	result, err := r.db.Exec(ctx, qDeleteTrust, id, orgID)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return apperrors.NewConflict("federation trust delete conflict")
	}
	return nil
}

func (r Repository) ListAccounts(ctx context.Context, q domain.ListAccountsQuery) ([]*domain.ServiceAccount, int64, error) {
	page := querykit.NewPage(q.Page, q.PageSize)
	result, err := querykit.List(ctx, r.db, querykit.Query{
		Table:   serviceAccounts,
		Select:  accountSelect,
		Filter:  querykit.NewFilter().Eq("organization_id", q.OrganizationID).Eq("pool_id", q.PoolID),
		OrderBy: "ORDER BY name DESC, id ASC",
		Page:    &page,
	}, func(rows pgx.Rows) (*domain.ServiceAccount, error) {
		return scanAccountRow(rows)
	})
	if err != nil {
		return nil, 0, err
	}
	return result.Items, result.Total, nil
}

func (r Repository) GetAccount(ctx context.Context, id, orgID string) (*domain.ServiceAccount, error) {
	return querykit.Get(ctx, r.db, querykit.Query{
		Table:  serviceAccounts,
		Select: accountSelect,
		Filter: querykit.NewFilter().Eq("id", id).Eq("organization_id", orgID),
	}, func(row pgx.Row) (*domain.ServiceAccount, error) {
		return scanAccountRow(row)
	})
}

func (r Repository) GetAccountByClientID(ctx context.Context, clientID string) (*domain.ServiceAccount, error) {
	return querykit.Get(ctx, r.db, querykit.Query{
		Table:  serviceAccounts,
		Select: accountSelect,
		Filter: querykit.NewFilter().Eq("client_id", clientID),
	}, func(row pgx.Row) (*domain.ServiceAccount, error) {
		return scanAccountRow(row)
	})
}

func (r Repository) GetAccountByName(ctx context.Context, orgID, name string) (*domain.ServiceAccount, error) {
	return querykit.Get(ctx, r.db, querykit.Query{
		Table:  serviceAccounts,
		Select: accountSelect,
		Filter: querykit.NewFilter().Eq("organization_id", orgID).Eq("name", name),
	}, func(row pgx.Row) (*domain.ServiceAccount, error) {
		return scanAccountRow(row)
	})
}

func (r Repository) CreateAccount(ctx context.Context, a *domain.ServiceAccount) error {
	_, err := r.db.Exec(ctx, qInsertAccount, a.ID, a.OrganizationID, a.PoolID, a.Name, a.Description, a.ClientID, a.ClientSecretHash, a.Scopes, a.AccessTokenTTLSeconds)
	return err
}

func scanAccountRow(s scannable) (*domain.ServiceAccount, error) {
	var a domain.ServiceAccount
	var status string
	if err := s.Scan(&a.ID, &a.OrganizationID, &a.PoolID, &a.Name, &a.Description, &a.ClientID, &a.ClientSecretHash, &a.Scopes, &a.AccessTokenTTLSeconds, &a.LastRotatedAt, &status, &a.CreatedAt, &a.UpdatedAt, &a.Revision); err != nil {
		return nil, err
	}
	a.Status = domain.ServiceAccountStatus(status)
	return &a, nil
}

func (r Repository) SetAccountStatus(ctx context.Context, id, orgID string, newStatus domain.ServiceAccountStatus, expectedRevision int64) error {
	if newStatus != domain.SAStatusActive && newStatus != domain.SAStatusDisabled {
		return apperrors.NewInvalidArgument("service account status must be active or disabled")
	}
	result, err := r.db.Exec(ctx, qUpdateAccountStatus, string(newStatus), id, orgID, expectedRevision)
	if err != nil {
		return err
	}
	return shared.CheckAffectedRows(result.RowsAffected())
}

func (r Repository) RotateAccountSecret(ctx context.Context, id, orgID, secretHash string, rotatedAt time.Time, expectedRevision int64) error {
	result, err := r.db.Exec(ctx, qRotateAccountSecret, secretHash, rotatedAt, id, orgID, expectedRevision)
	if err != nil {
		return err
	}
	return shared.CheckAffectedRows(result.RowsAffected())
}

func (r Repository) DeleteAccount(ctx context.Context, id, orgID string, expectedRevision int64) error {
	result, err := r.db.Exec(ctx, qDeleteAccount, id, orgID, expectedRevision)
	if err != nil {
		return err
	}
	return shared.CheckAffectedRows(result.RowsAffected())
}
