package privacy

import (
	"fmt"
	"strings"

	domain "github.com/guliangiam/guliangiam/internal/domain/privacy"
	"github.com/guliangiam/guliangiam/internal/platform/sorting"
)

// dsarRequestSelectColumns 是 DSAR 行扫描顺序的唯一列清单，必须与
// scanDsarRequest 的 Scan 目标一一对应（Get/List/Overdue 共用）。
const dsarRequestSelectColumns = `id, organization_id, subject_type, subject_id, request_type, state, sla_due_at, closed_at, cooling_until, rejection_reason, created_by, created_at, updated_at, revision`

// dsarListSortSpec 是 DSAR 列表的排序白名单（手册 §4.8.1）：
// 键为 API camelCase 字段，值为物理列；白名单外字段/非法方向由
// sorting.Spec.Resolve 直接返回 422，绝不静默回退。每条 ORDER BY 追加
// id 唯一键兜底，保证分页在相同 created_at 行之间不重不漏。
var dsarListSortSpec = sorting.NewSpec(map[string]string{
	"createdAt": "created_at",
	"slaDueAt":  "sla_due_at",
})

// buildDsarListStatements 按白名单筛选构造 count/list 两条参数化语句。
//
// 参数编号约定：$1 恒为 organization_id（显式租户谓词，不依赖 RLS），其后
// 依次为筛选参数；list 语句末尾的 LIMIT/OFFSET 编号由调用方按返回 args 长度
// 追加。关键字以同一个占位符在 subject_id/id 两列上复用（pgx 允许同一编号
// 出现多次）。所有外部值只进入 args，不进入 SQL 文本；只有白名单物理列与
// 固定子句可以拼接。
func buildDsarListStatements(
	organizationID string,
	filter domain.DsarListFilter,
	sortField, sortOrder string,
) (countSQL, listSQL string, args []any, limitOrdinal, offsetOrdinal int, err error) {
	clauses := []string{"organization_id = $1::uuid"}
	args = []any{organizationID}

	addEquality := func(column string, value any) {
		ordinal := len(args) + 1
		clauses = append(clauses, fmt.Sprintf("%s = $%d", column, ordinal))
		args = append(args, value)
	}

	if filter.State != "" {
		addEquality("state", filter.State)
	}
	if filter.RequestType != "" {
		addEquality("request_type", filter.RequestType)
	}
	if filter.SubjectType != "" {
		addEquality("subject_type", filter.SubjectType)
	}
	if pattern := filter.KeywordLikePattern(); pattern != "" {
		ordinal := len(args) + 1
		clauses = append(clauses, fmt.Sprintf(
			"(subject_id::text ILIKE $%[1]d ESCAPE '\\' OR id::text ILIKE $%[1]d ESCAPE '\\')",
			ordinal,
		))
		args = append(args, pattern)
	}

	where := strings.Join(clauses, " AND ")

	// 缺省列表（字段与方向都未提供）保持 DSAR 历史行为 created_at DESC（最新
	// 优先）；一旦调用方显式给出 sortField，缺省方向按平台排序契约为 ASC。
	effectiveField, effectiveOrder := sortField, sortOrder
	if strings.TrimSpace(effectiveField) == "" && strings.TrimSpace(effectiveOrder) == "" {
		effectiveOrder = "desc"
	}
	orderBy, err := dsarListSortSpec.Resolve(effectiveField, effectiveOrder, "created_at")
	if err != nil {
		return "", "", nil, 0, 0, err
	}

	// 筛选参数占 $1..$N，LIMIT/OFFSET 紧随其后。
	limitOrdinal = len(args) + 1
	offsetOrdinal = len(args) + 2

	countSQL = `
SELECT COUNT(*)
FROM guliangiam.dsar_requests
WHERE ` + where

	listSQL = `
SELECT ` + dsarRequestSelectColumns + `
FROM guliangiam.dsar_requests
WHERE ` + where + `
` + orderBy + fmt.Sprintf(`
LIMIT $%d OFFSET $%d`, limitOrdinal, offsetOrdinal)

	return countSQL, listSQL, args, limitOrdinal, offsetOrdinal, nil
}
