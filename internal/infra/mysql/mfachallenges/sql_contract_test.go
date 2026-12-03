package mfachallenges

import (
	"io"
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestChallengeSQLUsesSchemaStatusColumn(t *testing.T) {
	file, err := os.Open("../../../../contracts/schema/40_session.yaml")
	require.NoError(t, err)
	defer file.Close()

	var statusColumn bool
	decoder := yaml.NewDecoder(file)
	for {
		var table struct {
			TableName string `yaml:"table_name"`
			Columns   []struct {
				Name string `yaml:"name"`
			} `yaml:"columns"`
		}
		err := decoder.Decode(&table)
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		if table.TableName != "guliangiam.login_challenges" {
			continue
		}
		for _, column := range table.Columns {
			if column.Name == "status" {
				statusColumn = true
			}
			require.NotEqual(t, "state", column.Name, "the schema has no state column")
		}
	}
	require.True(t, statusColumn, "login_challenges must expose the schema status column")
	require.Regexp(t, regexp.MustCompile(`(?i)\bdevice_info\b`), queryInsertChallenge,
		"the insert must supply the required device_info JSON column on every SQL dialect")

	for name, query := range map[string]string{
		"get":     queryGetChallengeByID,
		"insert":  queryInsertChallenge,
		"update":  queryUpdateChallenge,
		"consume": queryConsumeChallenge,
	} {
		t.Run(name, func(t *testing.T) {
			require.Regexp(t, regexp.MustCompile(`\bstatus\b`), query)
			require.NotRegexp(t, regexp.MustCompile(`\bstate\b`), query)
		})
	}
}
