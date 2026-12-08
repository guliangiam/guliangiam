package db

import (
	"context"
	"strings"
	"testing"
)

func TestConfirmProductionRollback(t *testing.T) {
	t.Setenv("ALLOW_PRODUCTION_ROLLBACK", "")
	if err := ConfirmProductionRollback("development"); err != nil {
		t.Fatalf("development rollback should not require production switch: %v", err)
	}
	if err := ConfirmProductionRollback("production"); err == nil {
		t.Fatal("production rollback without explicit approval must fail")
	}
	t.Setenv("ALLOW_PRODUCTION_ROLLBACK", "1")
	if err := ConfirmProductionRollback("production"); err != nil {
		t.Fatalf("production rollback with approval should pass: %v", err)
	}
}

func TestRollbackMigrationValidationDoesNotTouchDatabase(t *testing.T) {
	migrations := []Migration{
		structure(1, "baseline", "SELECT 1"),
		{Kind: KindStructure, Version: 2, Name: "v2", SQL: "SELECT 2", DownSQL: "SELECT -2"},
		structure(3, "v3-no-down", "SELECT 3"),
	}
	tests := []struct {
		name    string
		version int64
		want    string
	}{
		{name: "baseline forbidden", version: 1, want: "frozen baseline"},
		{name: "missing version", version: 99, want: "not present"},
		{name: "missing down artifact", version: 3, want: "no embedded down artifact"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// nil pool proves validation returns before any DB access.
			err := RollbackMigration(context.Background(), nil, migrations, tc.version)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("RollbackMigration error = %v, want substring %q", err, tc.want)
			}
		})
	}
}
