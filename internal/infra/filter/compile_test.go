package filter

import (
	"testing"
	"time"

	domainquery "github.com/guliangiam/guliangiam/internal/domain/query"
	"github.com/guliangiam/guliangiam/internal/infra/dialect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testUUID = "550e8400-e29b-41d4-a716-446655440000"

func testFields() map[string]Field {
	return map[string]Field{
		"status":  {Column: "status", Kind: String},
		"active":  {Column: "is_active", Kind: Boolean},
		"created": {Column: "created_at", Kind: Timestamp},
		"uid":     {Column: "user_id", Kind: UUID},
		"tags": {
			Column: "tag", Kind: String, Array: true,
			ArraySource: "user_tags", ArrayLength: "array_length(tags, 1)",
		},
		"tags_no_length": {Column: "tag", Kind: String, Array: true, ArraySource: "user_tags"},
		"tags_no_source": {Column: "tag", Kind: String, Array: true, ArrayLength: "array_length(tags, 1)"},
		"archived":       {Column: "archived_at", Kind: String, Negated: true},
		"broken":         {Column: "status)", Kind: String},
		"weird":          {Column: "weird_col", Kind: Kind("mystery")},
	}
}

func pgCompiler() *Compiler {
	return New(dialect.PostgresDialect{}, testFields())
}

func cmp(op domainquery.Operator, attr, value string) *domainquery.Expression {
	return &domainquery.Expression{Operator: op, Attribute: attr, Value: value}
}

// TestCompile_NilExpression：nil 谓词不得产生任何 SQL 片段，调用方据此跳过 AND 拼接。
func TestCompile_NilExpression(t *testing.T) {
	clause, args, err := pgCompiler().Compile(nil, 1)
	require.NoError(t, err)
	assert.Equal(t, "", clause)
	assert.Nil(t, args)
}

// TestCompile_StringComparisons：字符串比较统一走 LOWER 两侧，保证大小写不敏感。
func TestCompile_StringComparisons(t *testing.T) {
	tests := []struct {
		name string
		expr *domainquery.Expression
		want string
		arg  any
	}{
		{
			name: "eq 属性名大小写不敏感",
			expr: cmp(domainquery.Eq, "STATUS", "Active"),
			want: " AND (status IS NOT NULL AND LOWER(status) = LOWER($1))",
			arg:  "Active",
		},
		{
			name: "ne",
			expr: cmp(domainquery.Ne, "status", "active"),
			want: " AND (status IS NOT NULL AND LOWER(status) <> LOWER($1))",
			arg:  "active",
		},
		{
			name: "sw 转义 LIKE 通配符",
			expr: cmp(domainquery.Sw, "status", "100%"),
			want: " AND (status IS NOT NULL AND LOWER(status) LIKE LOWER($1) ESCAPE '!')",
			arg:  "100!%%",
		},
		{
			name: "ew",
			expr: cmp(domainquery.Ew, "status", "foo_bar"),
			want: " AND (status IS NOT NULL AND LOWER(status) LIKE LOWER($1) ESCAPE '!')",
			arg:  "%foo!_bar",
		},
		{
			name: "co 同时转义 ! 与 %",
			expr: cmp(domainquery.Co, "status", "a!b%c"),
			want: " AND (status IS NOT NULL AND LOWER(status) LIKE LOWER($1) ESCAPE '!')",
			arg:  "%a!!b!%c%",
		},
		{
			name: "gt",
			expr: cmp(domainquery.Gt, "status", "m"),
			want: " AND (status IS NOT NULL AND LOWER(status) > LOWER($1))",
			arg:  "m",
		},
		{
			name: "lt",
			expr: cmp(domainquery.Lt, "status", "m"),
			want: " AND (status IS NOT NULL AND LOWER(status) < LOWER($1))",
			arg:  "m",
		},
		{
			name: "ge",
			expr: cmp(domainquery.Ge, "status", "m"),
			want: " AND (status IS NOT NULL AND LOWER(status) >= LOWER($1))",
			arg:  "m",
		},
		{
			name: "le",
			expr: cmp(domainquery.Le, "status", "m"),
			want: " AND (status IS NOT NULL AND LOWER(status) <= LOWER($1))",
			arg:  "m",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clause, args, err := pgCompiler().Compile(tc.expr, 1)
			require.NoError(t, err)
			assert.Equal(t, tc.want, clause)
			assert.Equal(t, []any{tc.arg}, args)
		})
	}
}

// TestCompile_Boolean：boolean 不做 LOWER 包装，也不需要 IS NOT NULL 前缀；
// 非 true/false 的值必须在编译期拒绝，而不是把原始字符串透传给数据库。
func TestCompile_Boolean(t *testing.T) {
	clause, args, err := pgCompiler().Compile(cmp(domainquery.Eq, "active", "TRUE"), 1)
	require.NoError(t, err)
	assert.Equal(t, " AND is_active = $1", clause)
	assert.Equal(t, []any{true}, args)

	clause, args, err = pgCompiler().Compile(cmp(domainquery.Ne, "active", "false"), 2)
	require.NoError(t, err)
	assert.Equal(t, " AND is_active <> $2", clause)
	assert.Equal(t, []any{false}, args)

	_, _, err = pgCompiler().Compile(cmp(domainquery.Eq, "active", "yes"), 1)
	assert.Error(t, err)

	_, _, err = pgCompiler().Compile(cmp(domainquery.Gt, "active", "true"), 1)
	assert.Error(t, err)
}

// TestCompile_Timestamp：只接受 RFC3339Nano，解析后的 time.Time 直接参数化。
func TestCompile_Timestamp(t *testing.T) {
	want := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	clause, args, err := pgCompiler().Compile(cmp(domainquery.Eq, "created", "2026-01-02T03:04:05Z"), 1)
	require.NoError(t, err)
	assert.Equal(t, " AND (created_at IS NOT NULL AND created_at = $1)", clause)
	require.Len(t, args, 1)
	got, ok := args[0].(time.Time)
	require.True(t, ok, "timestamp 参数必须是 time.Time，实际 %T", args[0])
	assert.True(t, got.Equal(want))

	_, _, err = pgCompiler().Compile(cmp(domainquery.Gt, "created", "2026-01-02T03:04:05Z"), 1)
	assert.NoError(t, err)

	_, _, err = pgCompiler().Compile(cmp(domainquery.Eq, "created", "2026-01-02"), 1)
	assert.Error(t, err)

	// 时间戳不支持前后缀/包含匹配，必须报错而不是退化成字符串 LIKE。
	_, _, err = pgCompiler().Compile(cmp(domainquery.Co, "created", "2026"), 1)
	assert.Error(t, err)
}

// TestCompile_UUID：UUID 列按 dialect 转成文本再比较，输入非法 UUID 在编译期拒绝。
func TestCompile_UUID(t *testing.T) {
	clause, args, err := pgCompiler().Compile(cmp(domainquery.Eq, "uid", "550E8400-E29B-41D4-A716-446655440000"), 1)
	require.NoError(t, err)
	assert.Equal(t, " AND (user_id::text IS NOT NULL AND LOWER(user_id::text) = LOWER($1))", clause)
	assert.Equal(t, []any{testUUID}, args)

	clause, args, err = pgCompiler().Compile(cmp(domainquery.Sw, "uid", testUUID), 1)
	require.NoError(t, err)
	assert.Equal(t, " AND (user_id::text IS NOT NULL AND LOWER(user_id::text) LIKE LOWER($1) ESCAPE '!')", clause)
	assert.Equal(t, []any{testUUID + "%"}, args)

	_, _, err = pgCompiler().Compile(cmp(domainquery.Eq, "uid", "not-a-uuid"), 1)
	assert.Error(t, err)

	// UUID 前缀搜索无法参数化：值必须先能解析成完整 UUID，否则拒绝。
	_, _, err = pgCompiler().Compile(cmp(domainquery.Sw, "uid", "550e"), 1)
	assert.Error(t, err)
}

// TestCompile_Presence：pr 只判断存在性，array / string / 其他类型走不同形态。
func TestCompile_Presence(t *testing.T) {
	clause, args, err := pgCompiler().Compile(cmp(domainquery.Pr, "status", ""), 1)
	require.NoError(t, err)
	assert.Equal(t, " AND (status IS NOT NULL AND status <> '')", clause)
	assert.Nil(t, args)

	clause, args, err = pgCompiler().Compile(cmp(domainquery.Pr, "active", ""), 1)
	require.NoError(t, err)
	assert.Equal(t, " AND (is_active IS NOT NULL)", clause)
	assert.Nil(t, args)

	clause, args, err = pgCompiler().Compile(cmp(domainquery.Pr, "tags", ""), 1)
	require.NoError(t, err)
	assert.Equal(t, " AND (array_length(tags, 1) > 0)", clause)
	assert.Nil(t, args)

	// 数组映射缺少长度表达式时必须失败，否则会生成不可执行的 SQL。
	_, _, err = pgCompiler().Compile(cmp(domainquery.Pr, "tags_no_length", ""), 1)
	assert.Error(t, err)
}

// TestCompile_NegatedColumn：Negated 映射把整列包成 (NOT col)，比较与存在性都要保留。
func TestCompile_NegatedColumn(t *testing.T) {
	clause, args, err := pgCompiler().Compile(cmp(domainquery.Eq, "archived", "x"), 1)
	require.NoError(t, err)
	assert.Equal(t, " AND ((NOT archived_at) IS NOT NULL AND LOWER((NOT archived_at)) = LOWER($1))", clause)
	assert.Equal(t, []any{"x"}, args)

	clause, _, err = pgCompiler().Compile(cmp(domainquery.Pr, "archived", ""), 1)
	require.NoError(t, err)
	assert.Equal(t, " AND ((NOT archived_at) IS NOT NULL AND (NOT archived_at) <> '')", clause)
}

// TestCompile_ArrayExistence：多值属性比较必须包成 EXISTS 子查询，且缺少来源表时拒绝编译。
func TestCompile_ArrayExistence(t *testing.T) {
	clause, args, err := pgCompiler().Compile(cmp(domainquery.Eq, "tags", "vip"), 1)
	require.NoError(t, err)
	assert.Equal(t,
		" AND EXISTS (SELECT 1 FROM user_tags WHERE (tag IS NOT NULL AND LOWER(tag) = LOWER($1)))",
		clause)
	assert.Equal(t, []any{"vip"}, args)

	_, _, err = pgCompiler().Compile(cmp(domainquery.Eq, "tags_no_source", "vip"), 1)
	assert.Error(t, err)
}

// TestCompile_LogicalOperators：占位符序号随参数数量递增，父节点从 start 开始。
func TestCompile_LogicalOperators(t *testing.T) {
	expr := &domainquery.Expression{
		Operator: domainquery.And,
		Left:     cmp(domainquery.Eq, "status", "active"),
		Right: &domainquery.Expression{
			Operator: domainquery.Or,
			Left:     cmp(domainquery.Eq, "active", "true"),
			Right: &domainquery.Expression{
				Operator: domainquery.Not,
				Left:     cmp(domainquery.Eq, "uid", testUUID),
			},
		},
	}
	clause, args, err := pgCompiler().Compile(expr, 2)
	require.NoError(t, err)
	assert.Equal(t,
		" AND ((status IS NOT NULL AND LOWER(status) = LOWER($2)) AND "+
			"(is_active = $3 OR NOT ((user_id::text IS NOT NULL AND LOWER(user_id::text) = LOWER($4)))))",
		clause)
	assert.Equal(t, []any{"active", true, testUUID}, args)

	// 逻辑节点缺少操作数属于调用方缺陷，必须报错而不是生成半个谓词。
	_, _, err = pgCompiler().Compile(&domainquery.Expression{Operator: domainquery.And, Left: cmp(domainquery.Eq, "status", "a")}, 1)
	assert.Error(t, err)
	_, _, err = pgCompiler().Compile(&domainquery.Expression{Operator: domainquery.Or}, 1)
	assert.Error(t, err)
	_, _, err = pgCompiler().Compile(&domainquery.Expression{Operator: domainquery.Not}, 1)
	assert.Error(t, err)
}

// TestCompile_Rejections：白名单外的属性、非法列映射、未知操作符和未知类型全部 fail-close。
func TestCompile_Rejections(t *testing.T) {
	tests := []struct {
		name string
		expr *domainquery.Expression
	}{
		{name: "未知属性", expr: cmp(domainquery.Eq, "password", "x")},
		{name: "列名不符合标识符格式", expr: cmp(domainquery.Eq, "broken", "x")},
		{name: "未知操作符", expr: cmp(domainquery.Operator("xor"), "status", "x")},
		{name: "未知值类型", expr: cmp(domainquery.Eq, "weird", "x")},
		{name: "空操作符按比较处理", expr: &domainquery.Expression{Attribute: "status", Value: "x"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := pgCompiler().Compile(tc.expr, 1)
			assert.Error(t, err)
		})
	}
}

// TestCompile_MySQLPlaceholder：MySQL 忽略序号统一用 ?，UUID 列走 CAST(... AS LONGTEXT)。
func TestCompile_MySQLPlaceholder(t *testing.T) {
	c := New(dialect.MySQLDialect{}, testFields())

	clause, args, err := c.Compile(cmp(domainquery.Eq, "status", "Active"), 7)
	require.NoError(t, err)
	assert.Equal(t, " AND (status IS NOT NULL AND LOWER(status) = LOWER(?))", clause)
	assert.Equal(t, []any{"Active"}, args)

	clause, _, err = c.Compile(cmp(domainquery.Eq, "uid", testUUID), 3)
	require.NoError(t, err)
	assert.Equal(t,
		" AND (CAST(user_id AS LONGTEXT) IS NOT NULL AND LOWER(CAST(user_id AS LONGTEXT)) = LOWER(?))",
		clause)
}
