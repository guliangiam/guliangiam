// Package shared holds infra-layer helpers shared across postgres repositories.
//
// AppendParamCondition 是所有 `extra += fmt.Sprintf("AND col = $N", len(args))`
// 模式的统一出口。列名经 querykit.Col 校验——未来维护者如果
// 把 DTO 字段直接塞进来，校验会直接拒绝而不是拼进 SQL。
package shared

import (
	"github.com/guliangiam/guliangiam/internal/infra/postgres/querykit"
)

// AppendParamCondition 安全地追加一个 `AND col = $N` 条件到 extra。
// col 必须是调用方传进来的编译期常量（不是字符串拼接）。
//
// 用法:
//
//	extra, args = shared.AppendParamCondition(extra, "status", string(*q.Status), args)
//	// extra 变成 " AND status = $5"，args 变成 [..., "active"]
//
// 返回值: (新 extra, 新 args)
// 列名校验失败时降级（extra 和 args 不变）——不会 panic，符合现有
// extra 模式的"条件不满足就不追加"语义。
//
// 占位符序号由 querykit 的 PostgreSQL formatter 生成，不再用 fmt.Sprintf 数
// 序号：序号只在这里出现一次，args 与 $N 不可能错位。
func AppendParamCondition(extra, col string, val any, args []any) (clauseOut string, argsOut []any) {
	column, err := querykit.Col(col)
	if err != nil {
		return extra, args // 降级，行为同"条件为 nil"
	}
	return extra + " AND " + column.String() + " = " + querykit.Postgres.Placeholder(len(args)+1), append(args, val)
}
