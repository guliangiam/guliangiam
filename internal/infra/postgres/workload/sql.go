package workload

import "github.com/guliangiam/guliangiam/internal/infra/postgres/querykit"

// 读模型（DBP-11）：身份池/联邦信任/服务账号的投影里含 COALESCE 归一，过去只能
// 写成整条 SQL 常量。现在投影由 querykit.SelectItem 描述——列名经受控校验，
// COALESCE 的回退值是 Literal 常量，谓词由 Filter 生成，分页由 Page 绑定。
// 写入语句仍是 SQL 常量（它们没有动态部分）。
var (
	identityPools = querykit.MustTable("guliangiam", "identity_pools")
	poolSelect    = []querykit.SelectItem{
		querykit.MustCol("id"),
		querykit.MustCol("organization_id"),
		querykit.MustCol("name"),
		querykit.MustCol("display_name"),
		querykit.Coalesce(querykit.MustCol("description"), querykit.EmptyString),
		querykit.MustCol("created_at"),
		querykit.MustCol("updated_at"),
		querykit.MustCol("revision"),
	}

	federationTrusts = querykit.MustTable("guliangiam", "federation_trusts")
	trustSelect      = []querykit.SelectItem{
		querykit.MustCol("id"),
		querykit.MustCol("organization_id"),
		querykit.MustCol("pool_id"),
		querykit.MustCol("name"),
		querykit.MustCol("issuer"),
		querykit.Coalesce(querykit.MustCol("jwks_uri"), querykit.EmptyString),
		querykit.MustCol("audience"),
		querykit.MustCol("subjects"),
		querykit.MustCol("status"),
		querykit.MustCol("created_at"),
		querykit.MustCol("updated_at"),
		querykit.MustCol("revision"),
	}

	serviceAccounts = querykit.MustTable("guliangiam", "service_accounts")
	accountSelect   = []querykit.SelectItem{
		querykit.MustCol("id"),
		querykit.MustCol("organization_id"),
		querykit.Coalesce(querykit.Text(querykit.MustCol("pool_id")), querykit.EmptyString),
		querykit.MustCol("name"),
		querykit.Coalesce(querykit.MustCol("description"), querykit.EmptyString),
		querykit.MustCol("client_id"),
		querykit.Coalesce(querykit.MustCol("client_secret_hash"), querykit.EmptyString),
		querykit.MustCol("scopes"),
		querykit.MustCol("access_token_ttl_seconds"),
		querykit.MustCol("last_rotated_at"),
		querykit.MustCol("status"),
		querykit.MustCol("created_at"),
		querykit.MustCol("updated_at"),
		querykit.MustCol("revision"),
	}
)

const (
	qInsertPool = `INSERT INTO guliangiam.identity_pools (id, organization_id, name, display_name, description) VALUES ($1, $2, $3, $4, $5)`

	qInsertTrust = `INSERT INTO guliangiam.federation_trusts (id, organization_id, pool_id, name, issuer, jwks_uri, audience, subjects, status) VALUES ($1, $2, $3, $4, $5, $6, $7::text[], $8::text[], 'active')`

	qInsertAccount = `INSERT INTO guliangiam.service_accounts (id, organization_id, pool_id, name, description, client_id, client_secret_hash, scopes, access_token_ttl_seconds) VALUES ($1, $2, $3, $4, $5, $6, $7, $8::text[], $9)`

	qUpdateTrustStatus = `UPDATE guliangiam.federation_trusts
	SET status = $1, updated_at = NOW()
	WHERE id = $2 AND organization_id = $3 AND status <> 'deleted'`
	qDeleteTrust = `UPDATE guliangiam.federation_trusts
	SET status = 'deleted', updated_at = NOW()
	WHERE id = $1 AND organization_id = $2 AND status <> 'deleted'`
	qUpdateAccountStatus = `UPDATE guliangiam.service_accounts
	SET status = $1, updated_at = NOW(), revision = revision + 1
	WHERE id = $2 AND organization_id = $3 AND revision = $4 AND status <> 'deleted'`
	qRotateAccountSecret = `UPDATE guliangiam.service_accounts
	SET client_secret_hash = $1, last_rotated_at = $2, updated_at = NOW(), revision = revision + 1
	WHERE id = $3 AND organization_id = $4 AND revision = $5 AND status <> 'deleted'`
	qDeleteAccount = `UPDATE guliangiam.service_accounts
	SET status = 'deleted', updated_at = NOW(), revision = revision + 1
	WHERE id = $1 AND organization_id = $2 AND revision = $3 AND status = 'disabled'`
)
