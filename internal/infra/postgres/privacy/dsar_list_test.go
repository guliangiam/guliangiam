package privacy

import (
	"strings"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/privacy"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildDsarListStatements_DefaultIsTenantScopedNewestFirst(t *testing.T) {
	countSQL, listSQL, args, limitOrd, offsetOrd, err := buildDsarListStatements(
		"org-1", domain.DsarListFilter{}, "", "")
	require.NoError(t, err)

	assert.Contains(t, countSQL, "SELECT COUNT(*)")
	assert.Contains(t, countSQL, "WHERE organization_id = $1::uuid")
	assert.NotContains(t, countSQL, "state =")

	// 缺省顺序保持历史 created_at DESC，并追加 id 唯一键兜底。
	assert.Contains(t, listSQL, "ORDER BY created_at DESC, id ASC")
	assert.Contains(t, listSQL, "LIMIT $2 OFFSET $3")
	assert.Equal(t, []any{"org-1"}, args)
	assert.Equal(t, 2, limitOrd)
	assert.Equal(t, 3, offsetOrd)
}

func TestBuildDsarListStatements_AllFiltersParameterized(t *testing.T) {
	filter, err := domain.NewDsarListFilter("received", "access", "user", "alice")
	require.NoError(t, err)

	countSQL, listSQL, args, limitOrd, offsetOrd, err := buildDsarListStatements(
		"org-1", filter, "slaDueAt", "asc")
	require.NoError(t, err)

	assert.Equal(t, []any{"org-1", "received", "access", "user", "%alice%"}, args)
	assert.Equal(t, 6, limitOrd)
	assert.Equal(t, 7, offsetOrd)

	// 等值谓词按固定顺序编号；关键字在两列复用同一个 $5 占位符。
	for _, fragment := range []string{
		"organization_id = $1::uuid",
		"state = $2",
		"request_type = $3",
		"subject_type = $4",
		"subject_id::text ILIKE $5 ESCAPE '\\'",
		"id::text ILIKE $5 ESCAPE '\\'",
		"ORDER BY sla_due_at ASC, id ASC",
		"LIMIT $6 OFFSET $7",
	} {
		assert.Contains(t, listSQL, fragment, "listSQL missing %q", fragment)
		assert.True(t, strings.Contains(countSQL, fragment) ||
			strings.HasPrefix(fragment, "ORDER BY") || strings.HasPrefix(fragment, "LIMIT"),
			"countSQL should contain filter fragment %q", fragment)
	}

	// 外部值绝不以字面量出现在 SQL 文本中。
	assert.NotContains(t, listSQL, "'received'")
	assert.NotContains(t, listSQL, "'alice'")
}

func TestBuildDsarListStatements_KeywordLikeEscapesWildcards(t *testing.T) {
	filter, err := domain.NewDsarListFilter("", "", "", `a%b_c\`)
	require.NoError(t, err)
	_, _, args, _, _, err := buildDsarListStatements("org-1", filter, "", "")
	require.NoError(t, err)
	require.Len(t, args, 2)
	assert.Equal(t, `%a\%b\_c\\%`, args[1])
}

func TestBuildDsarListStatements_SortWhitelistRejectsUnknownField(t *testing.T) {
	_, _, _, _, _, err := buildDsarListStatements(
		"org-1", domain.DsarListFilter{}, "passwordHash", "desc")
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeUnprocessableEntity, apperrors.FromError(err).Code)
}

func TestBuildDsarListStatements_SortRejectsBadDirection(t *testing.T) {
	_, _, _, _, _, err := buildDsarListStatements(
		"org-1", domain.DsarListFilter{}, "createdAt", "sideways")
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeUnprocessableEntity, apperrors.FromError(err).Code)
}

func TestBuildDsarListStatements_ExplicitFieldEmptyDirectionFollowsContract(t *testing.T) {
	// 显式字段 + 空方向：平台排序契约默认 ASC（区别于“全缺省”的历史 DESC）。
	_, listSQL, _, _, _, err := buildDsarListStatements(
		"org-1", domain.DsarListFilter{}, "createdAt", "")
	require.NoError(t, err)
	assert.Contains(t, listSQL, "ORDER BY created_at ASC, id ASC")
}
