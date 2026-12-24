package privacy

import (
	"strings"
	"testing"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewDsarListFilter_EmptyIsNoFilter(t *testing.T) {
	filter, err := NewDsarListFilter("  ", "", "\t", "")
	require.NoError(t, err)
	assert.True(t, filter.IsEmpty())
}

func TestNewDsarListFilter_ValidEnumsNormalized(t *testing.T) {
	filter, err := NewDsarListFilter(" received ", " access ", " user ", "  alice ")
	require.NoError(t, err)
	assert.Equal(t, StateReceived, filter.State)
	assert.Equal(t, RequestTypeAccess, filter.RequestType)
	assert.Equal(t, SubjectTypeUser, filter.SubjectType)
	assert.Equal(t, "alice", filter.Keyword)
	assert.False(t, filter.IsEmpty())
}

func TestNewDsarListFilter_InvalidEnumsAre422WithAllowed(t *testing.T) {
	cases := []struct {
		name        string
		state       string
		requestType string
		subjectType string
		field       string
	}{
		{"state", "archived", "", "", "state"},
		{"requestType", "", "delete-everything", "", "requestType"},
		{"subjectType", "", "", "service-account", "subjectType"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewDsarListFilter(tc.state, tc.requestType, tc.subjectType, "")
			require.Error(t, err)
			assert.Equal(t, apperrors.CodeUnprocessableEntity, apperrors.FromError(err).Code)
			assert.Equal(t, tc.field, apperrors.FromError(err).Meta["field"])
			allowed, ok := apperrors.FromError(err).Meta["allowed"].([]string)
			assert.True(t, ok, "meta.allowed should be []string")
			assert.NotEmpty(t, allowed)
		})
	}
}

func TestNewDsarListFilter_KeywordLengthBound(t *testing.T) {
	_, err := NewDsarListFilter("", "", "", strings.Repeat("x", 101))
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeUnprocessableEntity, apperrors.FromError(err).Code)

	filter, err := NewDsarListFilter("", "", "", strings.Repeat("x", 100))
	require.NoError(t, err)
	assert.Len(t, filter.Keyword, 100)
}

func TestDsarListFilter_KeywordLikePatternEscapes(t *testing.T) {
	filter := DsarListFilter{Keyword: `100%_a\b`}
	assert.Equal(t, `%100\%\_a\\b%`, filter.KeywordLikePattern())
	assert.Empty(t, (DsarListFilter{}).KeywordLikePattern())
}
