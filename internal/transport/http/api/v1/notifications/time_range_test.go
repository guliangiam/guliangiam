package notifications

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseRFC3339Timestamp(t *testing.T) {
	from := "2026-01-01T00:00:00Z"
	parsedFrom, err := parseRFC3339Timestamp(&from, "createdFrom")
	require.NoError(t, err)
	require.NotNil(t, parsedFrom)
	assert.Equal(t, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), *parsedFrom)

	// 缺省表示该侧不限。
	missing, err := parseRFC3339Timestamp(nil, "createdTo")
	require.NoError(t, err)
	assert.Nil(t, missing)

	invalid := "2026-01-01"
	_, err = parseRFC3339Timestamp(&invalid, "createdTo")
	require.Error(t, err, "非 RFC3339 必须报错，不能静默忽略")
}
