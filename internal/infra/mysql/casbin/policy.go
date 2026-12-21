package casbin

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"

	"github.com/casbin/casbin/v3/model"
	mysqlshared "github.com/guliangiam/guliangiam/internal/infra/mysql/shared"
	"github.com/guliangiam/guliangiam/internal/platform/casbinmetrics"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// LoadPolicy 加载非 JIT 的 p/g 规则到内存模型。
func (s Store) LoadPolicy(m model.Model) error {
	rows, err := s.db.QueryContext(context.Background(), qLoadPolicy, s.enforcerID)
	if err != nil {
		return apperrors.WrapInternalf(err, "query casbin rules")
	}
	defer rows.Close()

	skippedPtypes := 0
	trimmedRules := 0
	shiftedRows := 0
	for rows.Next() {
		var ptype, v0, v1, v2, v3, v4, v5 string
		if err := rows.Scan(&ptype, &v0, &v1, &v2, &v3, &v4, &v5); err != nil {
			return apperrors.WrapInternalf(err, "scan casbin rule")
		}
		if isShiftedPolicyType(v0) {
			// 与 PG 同源：F6 写入侧把 ptype 落成 v0，行永远匹配不到真实请求。
			// 只计数不跳过，subject 恰好等于 p/g2 的合法行不能被静默丢弃。
			shiftedRows++
			casbinmetrics.PolicyLoadSkippedRowsTotal.WithLabelValues("shifted_ptype").Inc()
		}
		sec := "p"
		if ptype != "" && ptype[0] == 'g' {
			sec = "g"
		}
		if _, ok := m[sec][ptype]; !ok {
			// 旧模型残留的 ptype 单行跳过，避免整库 LoadPolicy 失败导致该租户 503。
			skippedPtypes++
			casbinmetrics.PolicyLoadSkippedRowsTotal.WithLabelValues("unknown_ptype").Inc()
			continue
		}
		vals := []string{v0, v1, v2, v3, v4, v5}
		var rule []string
		if sec == "g" {
			// g 行按列位取 v0..v5（保留中间空列），不能先 nonEmpty 压缩：
			// 压缩会把 v2 的 domain 顶到 v1 的 role 位，生成错误的角色链接。
			rule = padGroupingRule(m, ptype, vals)
		} else {
			// p 行同样按列位对齐：v1（organization）为空时压缩会生成 3 元规则，
			// casbin v3.11 Enforce 报 "invalid policy size" → 管理面 503（PG 同源缺陷）。
			var dropped int
			rule, dropped = padPolicyRule(m, ptype, vals)
			if dropped > 0 {
				trimmedRules++
				casbinmetrics.PolicyLoadSkippedRowsTotal.WithLabelValues("trimmed_tail").Inc()
			}
		}
		if err := m.AddPolicy(sec, ptype, rule); err != nil {
			return apperrors.WrapInternalf(err, "add policy to casbin model")
		}
	}
	if skippedPtypes > 0 || trimmedRules > 0 || shiftedRows > 0 {
		slog.Warn("casbin policy load normalized rows",
			"enforcer_id", s.enforcerID,
			"skipped_ptypes", skippedPtypes,
			"trimmed_rules", trimmedRules,
			"shifted_rows", shiftedRows)
	}
	return rows.Err()
}

// SavePolicy 在事务内清空该 enforcer 的规则并全量写入模型内容。
func (s Store) SavePolicy(m model.Model) error {
	beginner, ok := s.db.(mysqlshared.Beginner)
	if !ok {
		return apperrors.NewInternal("casbin policy store requires a transaction-capable handle")
	}
	ctx := context.Background()
	tx, err := beginner.BeginTx(ctx, nil)
	if err != nil {
		return apperrors.WrapInternal(err, "begin casbin save transaction")
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, qDeleteAllRules, s.enforcerID); err != nil {
		return apperrors.WrapInternal(err, "clear casbin rules")
	}
	for _, assertionMap := range m {
		for ptype, ast := range assertionMap {
			for _, policy := range ast.Policy {
				if err := s.insertRuleTx(ctx, tx, ptype, policy); err != nil {
					return err
				}
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return apperrors.WrapInternal(err, "commit casbin save transaction")
	}
	return nil
}

// AddPolicy 追加一条规则。
func (s Store) AddPolicy(_, ptype string, rule []string) error {
	id, err := platformuuid.V7Generator{}.NewString()
	if err != nil {
		return apperrors.WrapInternal(err, "generate casbin rule id")
	}
	_, err = s.db.ExecContext(context.Background(), qInsertRule,
		id, s.enforcerID, ptype,
		field(rule, 0), field(rule, 1), field(rule, 2),
		field(rule, 3), field(rule, 4), field(rule, 5))
	if err != nil {
		return apperrors.WrapInternal(err, "insert casbin rule")
	}
	return nil
}

// RemovePolicy 删除一条精确规则（空字段视为通配，与 PG 版一致）。
func (s Store) RemovePolicy(_, ptype string, rule []string) error {
	v0, v1, v2, v3, v4, v5 := field(rule, 0), field(rule, 1), field(rule, 2), field(rule, 3), field(rule, 4), field(rule, 5)
	_, err := s.db.ExecContext(context.Background(), qDeleteRule,
		s.enforcerID, ptype,
		v0, v1,
		v2, v2, v3, v3, v4, v4, v5, v5)
	if err != nil {
		return apperrors.WrapInternal(err, "delete casbin rule")
	}
	return nil
}

// RemoveFilteredPolicy 按字段前缀过滤删除。
func (s Store) RemoveFilteredPolicy(_, ptype string, fieldIndex int, fieldValues ...string) error {
	query := qDeleteFilteredBase
	args := []any{s.enforcerID, ptype}
	fields := [6]string{}
	for i := range fields {
		if i >= fieldIndex && i < fieldIndex+len(fieldValues) {
			fields[i] = fieldValues[i-fieldIndex]
		}
	}
	for i, v := range fields {
		if v == "" {
			continue
		}
		query += fmt.Sprintf(" AND v%d = ?", i)
		args = append(args, v)
	}
	_, err := s.db.ExecContext(context.Background(), query, args...)
	if err != nil {
		return apperrors.WrapInternal(err, "delete filtered casbin rules")
	}
	return nil
}

// RemoveDeletedRoleGroupings mirrors the PostgreSQL cleanup for terminal role
// deletion: user→name edges plus legacy role-ID parent/child edges.
func (s Store) RemoveDeletedRoleGroupings(ctx context.Context, enforcerID, roleID, roleName string) error {
	if s.db == nil || enforcerID == "" || roleID == "" {
		return nil
	}
	statements := make([]struct {
		query string
		args  []any
	}, 0, 2)
	if roleName != "" {
		statements = append(statements, struct {
			query string
			args  []any
		}{
			`DELETE FROM ` + "`casbin_rules`" + ` WHERE enforcer_id = ? AND ptype = 'g' AND v1 = ? AND v3 = ''`,
			[]any{enforcerID, roleName},
		})
	}
	statements = append(statements, struct {
		query string
		args  []any
	}{
		`DELETE FROM ` + "`casbin_rules`" + ` WHERE enforcer_id = ? AND ptype = 'g' AND (v0 = ? OR v1 = ?)`,
		[]any{enforcerID, roleID, roleID},
	})
	for _, statement := range statements {
		if _, err := s.db.ExecContext(ctx, statement.query, statement.args...); err != nil {
			return apperrors.WrapInternal(err, "delete deleted-role groupings")
		}
	}
	return nil
}

func (s Store) insertRuleTx(ctx context.Context, tx mysqlshared.DBTX, ptype string, rule []string) error {
	id, err := platformuuid.V7Generator{}.NewString()
	if err != nil {
		return apperrors.WrapInternal(err, "generate casbin rule id")
	}
	if _, err := tx.ExecContext(ctx, qInsertRule,
		id, s.enforcerID, ptype,
		field(rule, 0), field(rule, 1), field(rule, 2),
		field(rule, 3), field(rule, 4), field(rule, 5)); err != nil {
		return apperrors.WrapInternal(err, "insert casbin rule")
	}
	return nil
}

func field(rule []string, idx int) string {
	if idx < len(rule) {
		return rule[idx]
	}
	return ""
}

func nonEmpty(vals ...string) []string {
	result := make([]string, 0, len(vals))
	for _, v := range vals {
		if v != "" {
			result = append(result, v)
		}
	}
	return result
}

// 与 PG 版一致：casbin v3.11 的 buildRoleLinks 拒绝短于角色定义元数的 g 行，
// 历史无 domain 的 2 元 g 行补空 domain 后再入模型，避免整库 LoadPolicy 失败。
// vals 按列位排列（含中间空列），按模型元数补空/截断，不得压缩空列。
// shiftedPolicyTypePattern 匹配 casbin 的策略类型（p、g、p2…g2…）。F6 写入
// 缺陷会把 ptype 当成规则首列，落库成 v0='p'，因此 v0 命中该模式即视为错位行。
var shiftedPolicyTypePattern = regexp.MustCompile(`^[pg][0-9]*$`)

// isShiftedPolicyType 报告 v0 是否是策略类型被误写进规则首列的形态。
func isShiftedPolicyType(v0 string) bool {
	return shiftedPolicyTypePattern.MatchString(v0)
}

// padPolicyRule 把 p 行按模型 policy 元数对齐（保留中间空列、截断元数据尾列）。
// 返回被截断的非空尾列数量，供加载期告警。
func padPolicyRule(m model.Model, ptype string, vals []string) ([]string, int) {
	ast, ok := m["p"][ptype]
	if !ok {
		return nonEmpty(vals...), 0
	}
	arity := len(ast.Tokens)
	rule := make([]string, arity)
	dropped := 0
	for i := range rule {
		if i < len(vals) {
			rule[i] = vals[i]
		}
	}
	for _, extra := range vals[min(len(vals), arity):] {
		if extra != "" {
			dropped++
		}
	}
	return rule, dropped
}

func padGroupingRule(m model.Model, ptype string, vals []string) []string {
	ast, ok := m["g"][ptype]
	if !ok {
		return nonEmpty(vals...)
	}
	arity := strings.Count(ast.Value, "_")
	rule := make([]string, arity)
	for i := range rule {
		if i < len(vals) {
			rule[i] = vals[i]
		}
	}
	return rule
}
