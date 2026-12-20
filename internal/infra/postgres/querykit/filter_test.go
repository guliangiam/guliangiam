package querykit_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/infra/postgres/querykit"
)

func TestFilterScalarOperators(t *testing.T) {
	cases := []struct {
		name   string
		build  func(f *querykit.Filter)
		clause string
		args   []any
		next   int
	}{
		{"eq", func(f *querykit.Filter) { f.Eq("organization_id", "org-1") }, "organization_id = $1", []any{"org-1"}, 2},
		{"ne", func(f *querykit.Filter) { f.Ne("status", "deleted") }, "status <> $1", []any{"deleted"}, 2},
		{"gt", func(f *querykit.Filter) { f.Gt("revision", 3) }, "revision > $1", []any{3}, 2},
		{"gte", func(f *querykit.Filter) { f.Gte("created_at", "2026-01-01") }, "created_at >= $1", []any{"2026-01-01"}, 2},
		{"lt", func(f *querykit.Filter) { f.Lt("revision", 9) }, "revision < $1", []any{9}, 2},
		{"lte", func(f *querykit.Filter) { f.Lte("revision", 9) }, "revision <= $1", []any{9}, 2},
		{"like", func(f *querykit.Filter) { f.Like("name", "adm%") }, "name LIKE $1", []any{"adm%"}, 2},
		{"ilike", func(f *querykit.Filter) { f.ILike("name", "ADM%") }, "name ILIKE $1", []any{"ADM%"}, 2},
		{"in", func(f *querykit.Filter) { f.In("status", "a", "b") }, "status IN ($1, $2)", []any{"a", "b"}, 3},
		{"not in", func(f *querykit.Filter) { f.NotIn("status", "a") }, "status NOT IN ($1)", []any{"a"}, 2},
		{"is null", func(f *querykit.Filter) { f.IsNull("deleted_at") }, "deleted_at IS NULL", nil, 1},
		{"is not null", func(f *querykit.Filter) { f.IsNotNull("deleted_at") }, "deleted_at IS NOT NULL", nil, 1},
		{"ilike contains", func(f *querykit.Filter) { f.ILikeContains("name", "adm") }, "name ILIKE '%' || $1 || '%'", []any{"adm"}, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			filter := querykit.NewFilter()
			tc.build(filter)
			require.NoError(t, filter.Err())
			clause, args, next := filter.SQL(1)
			require.Equal(t, tc.clause, clause)
			require.Equal(t, tc.args, args)
			require.Equal(t, tc.next, next)
		})
	}
}

func TestFilterCombinesWithAndAndOrdinalOffset(t *testing.T) {
	filter := querykit.NewFilter().
		Eq("organization_id", "org-1").
		EqNonEmpty("action", "").
		EqNonEmpty("resource_type", "user").
		Gte("created_at", 10)
	require.NoError(t, filter.Err())

	clause, args, next := filter.SQL(3)
	require.Equal(t, "organization_id = $3 AND resource_type = $4 AND created_at >= $5", clause)
	require.Equal(t, []any{"org-1", "user", 10}, args)
	require.Equal(t, 6, next)
}

func TestFilterEmptyInBecomesConstant(t *testing.T) {
	filter := querykit.NewFilter().In("id")
	clause, args, next := filter.SQL(1)
	require.Equal(t, "FALSE", clause)
	require.Empty(t, args)
	require.Equal(t, 1, next)

	filter = querykit.NewFilter().NotIn("id")
	clause, _, _ = filter.SQL(1)
	require.Equal(t, "TRUE", clause)
}

func TestFilterRejectsUnknownColumnAndBadArity(t *testing.T) {
	require.Error(t, querykit.NewFilter().Eq("bad column", 1).Err())
	require.Error(t, querykit.NewFilter().Add("name", querykit.OpEq).Err(), "Eq takes exactly one value")
	require.Error(t, querykit.NewFilter().Add("name", querykit.OpEq, "a", "b").Err(), "Eq takes exactly one value")
	require.Error(t, querykit.NewFilter().Add("name", querykit.OpIsNull, "x").Err())
}

func TestFilterEqPtrSkipsNilAndEmpty(t *testing.T) {
	empty := ""
	value := "user"
	filter := querykit.NewFilter().EqPtr("subject", nil).EqPtr("subject", &empty).EqPtr("subject", &value)
	clause, args, _ := filter.SQL(1)
	require.Equal(t, "subject = $1", clause)
	require.Equal(t, []any{"user"}, args)
}

func TestNilFilterIsEmpty(t *testing.T) {
	var filter *querykit.Filter
	clause, args, next := filter.SQL(1)
	require.Empty(t, clause)
	require.Nil(t, args)
	require.Equal(t, 1, next)
	require.NoError(t, filter.Err())
	require.Zero(t, filter.Len())
}
