package records

import (
	"context"
	"strings"

	mysqlshared "github.com/guliangiam/guliangiam/internal/infra/mysql/shared"
	platformsorting "github.com/guliangiam/guliangiam/internal/platform/sorting"

	domain "github.com/guliangiam/guliangiam/internal/domain/records"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/requestmeta"
)

// Repository 是 MySQL 8.0+ 实现的 records 存储层。
type Repository struct {
	db mysqlshared.DBTX
}

// NewRepository 接受 *sql.DB 或 *sql.Tx 构造 Repository。
func NewRepository(db mysqlshared.DBTX) Repository {
	return Repository{db: db}
}

// recordSortSpec 是 GET /api/v1/audit/records 和 POST /api/v1/audit/records:search 的排序白名单。
var recordSortSpec = platformsorting.NewSpec(map[string]string{
	"createdAt":    "created_at",
	"action":       "action",
	"resourceType": "resource_type",
	"surface":      "surface",
})

func renderRecordQuery(template, orderBy string) string {
	outerOrderBy := strings.Replace(orderBy, "ORDER BY ", "ORDER BY r.", 1)
	outerOrderBy = strings.Replace(outerOrderBy, ", id ASC", ", r.id ASC", 1)
	return strings.NewReplacer("{ORDER_BY}", orderBy, "{OUTER_ORDER_BY}", outerOrderBy).Replace(template)
}

// scanRecordRow 扫描单条 records 行（List / Search 共用）。
// 列顺序必须与 sql.go queryListRecords / querySearchRecords 的 SELECT 严格一致（18 列）。
func scanRecordRow(s interface{ Scan(dest ...any) error }) (recordRow, error) {
	var row recordRow
	err := s.Scan(
		&row.ID, &row.OrganizationID, &row.ActorID, &row.Action, &row.ResourceType,
		&row.ResourceID, &row.IP, &row.UserAgent, &row.Surface, &row.RequestID,
		&row.TraceID, &row.Metadata, &row.CreatedAt,
		&row.ActorName, &row.OrganizationName, &row.ApplicationID, &row.ApplicationName, &row.ResourceName,
	)
	return row, err
}

// Create 插入审计记录。
// MySQL 版按 ADR-031「MySQL 不参与合规审计链计算」处理：不写 prev_hash/entry_hash，
// chain_status 保持默认 pending。但 records 表对 (organization_id, chain_id,
// chain_seq) 有唯一约束；若所有未入链记录都写 chain_id=''、chain_seq=0，同一组织
// 的第二条审计记录就会触发 Error 1062 并回滚业务事务（登录在 session.created
// 审计处失败）。因此每条 pending 记录使用以记录 ID 区分的占位 chain_id，明确
// 表示它不属于任何可校验链，而不是伪造一条 chain_id='' 的链。
// 参数：17 个 ?（metadata 传 JSON bytes）
func (r Repository) Create(ctx context.Context, record *domain.Record) error {
	// 列宽防御：与 PostgreSQL 方言一致，user_agent / request_id / trace_id 均为
	// VARCHAR(255)，超长会让 INSERT 失败并回滚调用方的业务事务。
	record.UserAgent = requestmeta.TruncateRunes(record.UserAgent, requestmeta.MaxUserAgentLen)
	record.RequestID = requestmeta.TruncateRunes(record.RequestID, requestmeta.MaxRequestIDLen)
	record.TraceID = requestmeta.TruncateRunes(record.TraceID, requestmeta.MaxTraceIDLen)

	// 与 PG 一致：匿名事件的空 actor_id 必须写 NULL；MySQL 的 actor_id 是
	// 可空 FK，空字符串不是合法用户，会触发 Error 1452。
	var actorID any
	if record.ActorID != "" {
		actorID = record.ActorID
	}

	metadataJSON, err := mysqlshared.MarshalJSON(record.Metadata)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, queryCreateRecord,
		record.ID, record.OrganizationID, actorID, record.Action, record.ResourceType,
		record.ResourceID, record.IP, record.UserAgent, domain.NormalizeSurface(record.Surface),
		record.RequestID, record.TraceID, metadataJSON, record.CreatedAt,
		"pending:"+record.ID, int64(0), nil, nil, // chain_id 逐记录唯一；不写链哈希
	)
	return err
}

// keywordArgs 返回 n 个 keyword 值的 slice。
// MySQL 版 recordsKeyword 包含 6 个 ?（1 个 CASE WHEN + 5 个 LIKE CONCAT，每个 CONCAT 只有 1 个 ?）。
func keywordArgs(k string) []interface{} {
	args := make([]interface{}, 6)
	for i := range args {
		args[i] = k
	}
	return args
}

// List 分页列出审计记录。
// MySQL 版参数绑定（占位符重复）：
//
//	recordsFilter: org_id×2(2), actor_id×2(2), action×2(2), resource_type×2(2) = 8
//	recordsKeyword: keyword×6
//	limit, offset = 2
//	总计：16 个参数；Count 去掉 limit/offset = 14
func (r Repository) List(ctx context.Context, q domain.ListQuery) ([]*domain.Record, int64, error) {
	offset := mysqlshared.PageOffset(q.Page, q.PageSize)
	limit := mysqlshared.ClampPageSize(q.PageSize)

	orderBy, err := recordSortSpec.Resolve(q.SortField, q.SortOrder, "created_at")
	if err != nil {
		return nil, 0, err
	}

	listSQL := renderRecordQuery(queryListRecords, orderBy)
	args := make([]interface{}, 0, 16)
	args = append(args,
		q.OrganizationID, q.OrganizationID,
		q.ActorID, q.ActorID,
		q.Action, q.Action,
		q.ResourceType, q.ResourceType,
	)
	args = append(args, keywordArgs(q.Keyword)...)
	args = append(args, limit, offset)

	rows, err := r.db.QueryContext(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]*domain.Record, 0)
	for rows.Next() {
		row, err := scanRecordRow(rows)
		if err != nil {
			return nil, 0, err
		}
		record, err := toRecord(row)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, record)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, 0, rowsErr
	}

	// Count 参数：去掉 limit/offset
	countArgs := make([]interface{}, 0, 14)
	countArgs = append(countArgs,
		q.OrganizationID, q.OrganizationID,
		q.ActorID, q.ActorID,
		q.Action, q.Action,
		q.ResourceType, q.ResourceType,
	)
	countArgs = append(countArgs, keywordArgs(q.Keyword)...)

	var total int64
	if err := r.db.QueryRowContext(ctx, queryCountRecords, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	return items, total, nil
}

// Search 高级搜索审计记录。
// MySQL 版参数绑定（占位符重复）：
//
//	recordsFilter: org_id×2(2), actor_id×2(2), action×2(2), resource_type×2(2) = 8
//	resource_id: ×2
//	recordsTimeRange: start_time×2(2), end_time×2(2) = 4
//	recordsKeyword: keyword×6
//	limit, offset = 2
//	总计：22 个参数；Count 去掉 limit/offset = 20
func (r Repository) Search(ctx context.Context, c domain.SearchCriteria) ([]*domain.Record, int64, error) {
	offset := mysqlshared.PageOffset(c.Page, c.PageSize)
	limit := mysqlshared.ClampPageSize(c.PageSize)

	orderBy, err := recordSortSpec.Resolve(c.SortField, c.SortOrder, "created_at")
	if err != nil {
		return nil, 0, err
	}

	searchSQL := renderRecordQuery(querySearchRecords, orderBy)
	args := make([]interface{}, 0, 20)
	args = append(args,
		c.OrganizationID, c.OrganizationID,
		c.ActorID, c.ActorID,
		c.Action, c.Action,
		c.ResourceType, c.ResourceType,
		c.ResourceID, c.ResourceID,
		c.StartTime, c.StartTime,
		c.EndTime, c.EndTime,
	)
	args = append(args, keywordArgs(c.Keyword)...)
	args = append(args, limit, offset)

	rows, err := r.db.QueryContext(ctx, searchSQL, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]*domain.Record, 0)
	for rows.Next() {
		row, err := scanRecordRow(rows)
		if err != nil {
			return nil, 0, err
		}
		record, err := toRecord(row)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, record)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, 0, rowsErr
	}

	// Count 参数：去掉 limit/offset
	countArgs := make([]interface{}, 0, 18)
	countArgs = append(countArgs,
		c.OrganizationID, c.OrganizationID,
		c.ActorID, c.ActorID,
		c.Action, c.Action,
		c.ResourceType, c.ResourceType,
		c.ResourceID, c.ResourceID,
		c.StartTime, c.StartTime,
		c.EndTime, c.EndTime,
	)
	countArgs = append(countArgs, keywordArgs(c.Keyword)...)

	var total int64
	if err := r.db.QueryRowContext(ctx, queryCountSearchRecords, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	return items, total, nil
}

// ── 哈希链维护 — mysql 后端不支持审计链（Postgres 专属 hash-chain） ──

func (r Repository) LoadLastChainEntry(ctx context.Context, chainID string) (seqOut int64, hashOut []byte, err error) {
	return 0, nil, apperrors.NewUnimplemented("records.LoadLastChainEntry 在 MySQL 驱动上尚未实现（Postgres hash-chain）")
}

func (r Repository) LoadAnchorSeq(ctx context.Context, organizationID, chainID string) (int64, error) {
	return 0, apperrors.NewUnimplemented("records.LoadAnchorSeq 在 MySQL 驱动上尚未实现（Postgres hash-chain）")
}

func (r Repository) InsertAnchor(ctx context.Context, anchor *domain.ChainAnchor) error {
	return apperrors.NewUnimplemented("records.InsertAnchor 在 MySQL 驱动上尚未实现（Postgres hash-chain）")
}

func (r Repository) ListChainEntries(ctx context.Context, chainID string) ([]domain.ChainEntry, error) {
	return nil, apperrors.NewUnimplemented("records.ListChainEntries 在 MySQL 驱动上尚未实现（Postgres hash-chain）")
}

// 编译期接口断言
var _ domain.Repository = Repository{}
