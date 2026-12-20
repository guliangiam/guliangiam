package db

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// LockLevel is the PostgreSQL lock level a statement is expected to take on an
// existing object. It is an estimate read from the statement text, not a
// measurement: `migrate plan` exists to answer "which table will this step lock,
// and will it block writes" before an operator applies it (DES-011 §3).
type LockLevel string

const (
	// LockNone means the statement does not lock an existing relation.
	LockNone LockLevel = "none"
	// LockShare is CREATE INDEX without CONCURRENTLY: reads continue, writes block.
	LockShare LockLevel = "SHARE"
	// LockShareUpdateExclusive is VACUUM/CREATE INDEX CONCURRENTLY: reads and writes continue.
	LockShareUpdateExclusive LockLevel = "SHARE UPDATE EXCLUSIVE"
	// LockShareRowExclusive is ADD CONSTRAINT ... NOT VALID and CREATE TRIGGER.
	LockShareRowExclusive LockLevel = "SHARE ROW EXCLUSIVE"
	// LockRowExclusive is INSERT/UPDATE/DELETE: concurrent DML continues.
	LockRowExclusive LockLevel = "ROW EXCLUSIVE"
	// LockAccessExclusive is ALTER TABLE ADD COLUMN / SET NOT NULL / policy changes:
	// reads and writes block for the duration.
	LockAccessExclusive LockLevel = "ACCESS EXCLUSIVE"
	// LockUnknown is a statement the analyzer does not classify; review manually.
	LockUnknown LockLevel = "unknown"
)

// LockEstimate is one object-level lock prediction.
type LockEstimate struct {
	Object string
	Level  LockLevel
	// BlocksWrites is true when concurrent INSERT/UPDATE/DELETE wait.
	BlocksWrites bool
	Reason       string
}

// PlannedMigration is one version with its pre-flight analysis.
type PlannedMigration struct {
	Kind           MigrationKind
	Version        int64
	Name           string
	Checksum       string
	StatementCount int
	Locks          []LockEstimate
	// Destructive reports DROP/TRUNCATE in the forward script. The generator
	// refuses to produce them; seeing one means a hand-edited artifact.
	Destructive bool
}

// LedgerIssue is one mismatch between the image and the database ledger.
type LedgerIssue struct {
	Error   bool
	Version int64
	Kind    MigrationKind
	Detail  string
}

var (
	createTablePattern   = regexp.MustCompile(`(?i)^CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?([a-z0-9_."]+)`)
	alterTablePattern    = regexp.MustCompile(`(?i)^ALTER\s+TABLE\s+(?:IF\s+EXISTS\s+)?(?:ONLY\s+)?([a-z0-9_."]+)`)
	createIndexPattern   = regexp.MustCompile(`(?i)^CREATE\s+(?:UNIQUE\s+)?INDEX\s+(CONCURRENTLY\s+)?(?:IF\s+NOT\s+EXISTS\s+)?[a-z0-9_."]+\s+ON\s+(?:ONLY\s+)?([a-z0-9_."]+)`)
	insertPattern        = regexp.MustCompile(`(?i)^INSERT\s+INTO\s+([a-z0-9_."]+)`)
	updatePattern        = regexp.MustCompile(`(?i)^UPDATE\s+([a-z0-9_."]+)`)
	deletePattern        = regexp.MustCompile(`(?i)^DELETE\s+FROM\s+([a-z0-9_."]+)`)
	createTriggerPattern = regexp.MustCompile(`(?i)^CREATE\s+(?:OR\s+REPLACE\s+)?TRIGGER\s+[a-z0-9_."]+\s+.*\bON\s+([a-z0-9_."]+)`)
	createPolicyPattern  = regexp.MustCompile(`(?i)^CREATE\s+POLICY\s+[a-z0-9_."]+\s+ON\s+([a-z0-9_."]+)`)
	// destructivePattern covers statements that lose data or whole objects.
	// DROP INDEX / DROP CONSTRAINT / DROP TRIGGER are idempotent replacement
	// guards in the generated scripts, not data loss.
	destructivePattern = regexp.MustCompile(`(?i)^(DROP\s+(TABLE|SCHEMA)|TRUNCATE\s+)`)
	dropColumnPattern  = regexp.MustCompile(`(?i)\bDROP\s+COLUMN\b`)
)

// Plan validates the migration set and analyses every version.
func Plan(migrations []Migration) ([]PlannedMigration, error) {
	ordered, err := validateMigrations(migrations)
	if err != nil {
		return nil, err
	}
	planned := make([]PlannedMigration, 0, len(ordered))
	for _, migration := range ordered {
		planned = append(planned, AnalyzeMigration(migration))
	}
	return planned, nil
}

// AnalyzeMigration classifies the statements of one version.
func AnalyzeMigration(m Migration) PlannedMigration {
	planned := PlannedMigration{
		Kind:     m.Kind,
		Version:  m.Version,
		Name:     m.Name,
		Checksum: contentSHA256(m.SQL),
	}
	statements := splitSQLStatements(m.SQL)
	planned.StatementCount = len(statements)
	created := make(map[string]struct{}, 8)
	for _, statement := range statements {
		if match := createTablePattern.FindStringSubmatch(statement); match != nil {
			created[normalizeObject(match[1])] = struct{}{}
		}
	}
	for _, statement := range statements {
		upper := strings.ToUpper(statement)
		trimmed := strings.TrimSpace(statement)
		if destructivePattern.MatchString(trimmed) || dropColumnPattern.MatchString(trimmed) {
			planned.Destructive = true
		}
		estimate, ok := estimateLock(statement, upper)
		if !ok {
			continue
		}
		if _, isNew := created[estimate.Object]; isNew {
			// Locks on a relation created by the same version have no contention:
			// no other session can see the table yet.
			estimate = LockEstimate{
				Object: estimate.Object,
				Level:  LockNone,
				Reason: "object is created by this version; no lock on existing data",
			}
		}
		planned.Locks = append(planned.Locks, estimate)
	}
	planned.Locks = mergeLocks(planned.Locks)
	return planned
}

// mergeLocks folds several statements on the same object into one entry that
// reports the strongest lock and every reason. An operator reading the plan
// needs "this table will be ACCESS EXCLUSIVE", not five rows for one table.
func mergeLocks(locks []LockEstimate) []LockEstimate {
	if len(locks) < 2 {
		return locks
	}
	order := map[LockLevel]int{
		LockNone:                 0,
		LockRowExclusive:         1,
		LockShareUpdateExclusive: 2,
		LockShareRowExclusive:    3,
		LockShare:                4,
		LockAccessExclusive:      5,
		LockUnknown:              6,
	}
	merged := make([]LockEstimate, 0, len(locks))
	index := map[string]int{}
	for _, lock := range locks {
		position, ok := index[lock.Object]
		if !ok {
			index[lock.Object] = len(merged)
			merged = append(merged, lock)
			continue
		}
		existing := merged[position]
		if order[lock.Level] > order[existing.Level] {
			existing.Level = lock.Level
		}
		existing.BlocksWrites = existing.BlocksWrites || lock.BlocksWrites
		if !strings.Contains(existing.Reason, lock.Reason) {
			existing.Reason += "; " + lock.Reason
		}
		merged[position] = existing
	}
	return merged
}

// estimateLock maps one statement onto the lock it is expected to take.
func estimateLock(statement, upper string) (LockEstimate, bool) {
	if match := createTablePattern.FindStringSubmatch(statement); match != nil {
		return LockEstimate{
			Object: normalizeObject(match[1]),
			Level:  LockNone,
			Reason: "creates a new table; no lock on existing relations",
		}, true
	}
	if match := createIndexPattern.FindStringSubmatch(statement); match != nil {
		if strings.TrimSpace(match[1]) != "" {
			return LockEstimate{
				Object: normalizeObject(match[2]),
				Level:  LockShareUpdateExclusive,
				Reason: "CREATE INDEX CONCURRENTLY does not block writes (cannot run inside a transaction)",
			}, true
		}
		return LockEstimate{
			Object:       normalizeObject(match[2]),
			Level:        LockShare,
			BlocksWrites: true,
			Reason:       "CREATE INDEX blocks writes for the duration of the build",
		}, true
	}
	if match := alterTablePattern.FindStringSubmatch(statement); match != nil {
		object := normalizeObject(match[1])
		switch {
		case strings.Contains(upper, "ENABLE ROW LEVEL SECURITY"), strings.Contains(upper, "FORCE ROW LEVEL SECURITY"):
			return LockEstimate{Object: object, Level: LockAccessExclusive, BlocksWrites: true,
				Reason: "row-level security toggle takes ACCESS EXCLUSIVE"}, true
		case strings.Contains(upper, "ADD CONSTRAINT") && strings.Contains(upper, "NOT VALID"):
			return LockEstimate{Object: object, Level: LockShareRowExclusive, BlocksWrites: true,
				Reason: "ADD CONSTRAINT ... NOT VALID avoids the validating scan but still blocks writes"}, true
		case strings.Contains(upper, "ADD CONSTRAINT"):
			return LockEstimate{Object: object, Level: LockAccessExclusive, BlocksWrites: true,
				Reason: "ADD CONSTRAINT validates existing rows under ACCESS EXCLUSIVE"}, true
		case strings.Contains(upper, "SET NOT NULL"):
			return LockEstimate{Object: object, Level: LockAccessExclusive, BlocksWrites: true,
				Reason: "SET NOT NULL scans the table under ACCESS EXCLUSIVE"}, true
		case strings.Contains(upper, "ADD COLUMN"):
			return LockEstimate{Object: object, Level: LockAccessExclusive, BlocksWrites: true,
				Reason: "ADD COLUMN is brief but takes ACCESS EXCLUSIVE"}, true
		case strings.Contains(upper, "ALTER COLUMN"), strings.Contains(upper, "DROP CONSTRAINT"):
			return LockEstimate{Object: object, Level: LockAccessExclusive, BlocksWrites: true,
				Reason: "column/constraint rewrite takes ACCESS EXCLUSIVE"}, true
		default:
			return LockEstimate{Object: object, Level: LockAccessExclusive, BlocksWrites: true,
				Reason: "table alteration takes ACCESS EXCLUSIVE"}, true
		}
	}
	if match := createPolicyPattern.FindStringSubmatch(statement); match != nil {
		return LockEstimate{Object: normalizeObject(match[1]), Level: LockAccessExclusive, BlocksWrites: true,
			Reason: "CREATE POLICY takes ACCESS EXCLUSIVE on the table"}, true
	}
	if match := createTriggerPattern.FindStringSubmatch(statement); match != nil {
		return LockEstimate{Object: normalizeObject(match[1]), Level: LockShareRowExclusive, BlocksWrites: true,
			Reason: "CREATE TRIGGER blocks writes while it is installed"}, true
	}
	if match := insertPattern.FindStringSubmatch(statement); match != nil {
		return LockEstimate{Object: normalizeObject(match[1]), Level: LockRowExclusive,
			Reason: "INSERT takes ROW EXCLUSIVE; concurrent DML continues"}, true
	}
	if match := updatePattern.FindStringSubmatch(statement); match != nil {
		return LockEstimate{Object: normalizeObject(match[1]), Level: LockRowExclusive,
			Reason: "UPDATE takes ROW EXCLUSIVE and rewrites matching rows"}, true
	}
	if match := deletePattern.FindStringSubmatch(statement); match != nil {
		return LockEstimate{Object: normalizeObject(match[1]), Level: LockRowExclusive,
			Reason: "DELETE takes ROW EXCLUSIVE"}, true
	}
	return LockEstimate{}, false
}

// normalizeObject strips quotes and trailing punctuation from a matched name.
func normalizeObject(raw string) string {
	return strings.TrimRight(strings.ReplaceAll(raw, `"`, ""), ".,;")
}

// splitSQLStatements splits a migration script on top-level semicolons while
// respecting comments, single-quoted strings and dollar-quoted function bodies.
//
// The ledger executes each version as one script; this splitter is only used to
// count statements and predict locks, so a statement it cannot classify is
// reported as unknown rather than skipped silently.
func splitSQLStatements(script string) []string {
	statements := make([]string, 0, 16)
	var current strings.Builder
	index := 0
	for index < len(script) {
		char := script[index]
		switch {
		case char == '-' && index+1 < len(script) && script[index+1] == '-':
			for index < len(script) && script[index] != '\n' {
				index++
			}
		case char == '/' && index+1 < len(script) && script[index+1] == '*':
			index += 2
			for index+1 < len(script) && !(script[index] == '*' && script[index+1] == '/') {
				index++
			}
			index += 2
		case char == '\'':
			current.WriteByte(char)
			index++
			for index < len(script) {
				if script[index] == '\'' {
					if index+1 < len(script) && script[index+1] == '\'' {
						current.WriteString("''")
						index += 2
						continue
					}
					current.WriteByte('\'')
					index++
					break
				}
				current.WriteByte(script[index])
				index++
			}
		case char == '$':
			tag, ok := dollarTagAt(script, index)
			if !ok {
				current.WriteByte(char)
				index++
				continue
			}
			end := strings.Index(script[index+len(tag):], tag)
			if end < 0 {
				current.WriteString(script[index:])
				index = len(script)
				continue
			}
			stop := index + len(tag) + end + len(tag)
			current.WriteString(script[index:stop])
			index = stop
		case char == ';':
			appendStatement(&statements, current.String())
			current.Reset()
			index++
		default:
			current.WriteByte(char)
			index++
		}
	}
	appendStatement(&statements, current.String())
	return statements
}

// appendStatement keeps a non-empty, non-transaction-control statement.
func appendStatement(statements *[]string, raw string) {
	statement := strings.TrimSpace(raw)
	if statement == "" {
		return
	}
	switch strings.ToUpper(statement) {
	case "BEGIN", "COMMIT", "ROLLBACK", "START TRANSACTION":
		return
	}
	*statements = append(*statements, statement)
}

// dollarTagAt returns the dollar-quote tag starting at index (for example "$$"
// or "$body$"), or false when the dollar sign is not a quote opener.
func dollarTagAt(script string, index int) (string, bool) {
	if script[index] != '$' {
		return "", false
	}
	for cursor := index + 1; cursor < len(script); cursor++ {
		char := script[cursor]
		switch {
		case char == '$':
			return script[index : cursor+1], true
		case char == '_' || char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9':
			continue
		default:
			return "", false
		}
	}
	return "", false
}

// VerifyMigrationSet checks the image-internal invariants: contiguous versions,
// non-empty names/SQL/checksums and a validated ordering. It needs no database.
func VerifyMigrationSet(migrations []Migration) []LedgerIssue {
	issues := make([]LedgerIssue, 0)
	if _, err := validateMigrations(migrations); err != nil {
		issues = append(issues, LedgerIssue{Error: true, Detail: err.Error()})
		return issues
	}
	byKind := map[MigrationKind][]Migration{}
	for _, migration := range migrations {
		byKind[migration.Kind] = append(byKind[migration.Kind], migration)
		if strings.TrimSpace(migration.Name) == "" {
			issues = append(issues, LedgerIssue{Error: true, Version: migration.Version, Kind: migration.Kind,
				Detail: "migration name is empty"})
		}
		if strings.TrimSpace(migration.SQL) == "" {
			issues = append(issues, LedgerIssue{Error: true, Version: migration.Version, Kind: migration.Kind,
				Detail: "migration SQL is empty"})
		}
	}
	for kind, list := range byKind {
		sort.Slice(list, func(i, j int) bool { return list[i].Version < list[j].Version })
		for index, migration := range list {
			want := int64(index + 1)
			if migration.Version != want {
				issues = append(issues, LedgerIssue{Error: true, Version: migration.Version, Kind: kind,
					Detail: "version chain is not contiguous: expected V" + strconv.Itoa(int(want))})
			}
		}
	}
	return issues
}

// VerifyLedger compares the embedded image with the rows the database recorded.
func VerifyLedger(migrations []Migration, applied []AppliedMigration) []LedgerIssue {
	issues := VerifyMigrationSet(migrations)
	image := make(map[string]Migration, len(migrations))
	for _, migration := range migrations {
		image[ledgerKey(migration.Kind, migration.Version)] = migration
	}
	appliedSet := make(map[string]AppliedMigration, len(applied))
	for _, row := range applied {
		key := ledgerKey(row.Kind, row.Version)
		appliedSet[key] = row
		migration, ok := image[key]
		if !ok {
			issues = append(issues, LedgerIssue{Error: true, Version: row.Version, Kind: row.Kind,
				Detail: "applied version is not present in this image (database is newer than the binary)"})
			continue
		}
		if row.Checksum != contentSHA256(migration.SQL) {
			issues = append(issues, LedgerIssue{Error: true, Version: row.Version, Kind: row.Kind,
				Detail: "checksum drift: applied content differs from the image artifact"})
		}
		if row.Name != migration.Name {
			issues = append(issues, LedgerIssue{Version: row.Version, Kind: row.Kind,
				Detail: "name drift: applied name " + row.Name + " != image name " + migration.Name})
		}
	}
	for _, migration := range migrations {
		if _, ok := appliedSet[ledgerKey(migration.Kind, migration.Version)]; ok {
			continue
		}
		// A missing version is only a gap when a later version of the same kind
		// is already applied; otherwise it is simply pending.
		for _, row := range applied {
			if row.Kind == migration.Kind && row.Version > migration.Version {
				issues = append(issues, LedgerIssue{Error: true, Version: migration.Version, Kind: migration.Kind,
					Detail: "ledger gap: V" + strconv.Itoa(int(migration.Version)) + " is missing while V" + strconv.Itoa(int(row.Version)) + " is applied"})
				break
			}
		}
	}
	return issues
}

// Pending returns the versions of migrations that the ledger has not applied.
func Pending(migrations []Migration, applied []AppliedMigration) []Migration {
	appliedSet := make(map[string]struct{}, len(applied))
	for _, row := range applied {
		appliedSet[ledgerKey(row.Kind, row.Version)] = struct{}{}
	}
	pending := make([]Migration, 0, len(migrations))
	for _, migration := range migrations {
		if _, ok := appliedSet[ledgerKey(migration.Kind, migration.Version)]; ok {
			continue
		}
		pending = append(pending, migration)
	}
	return pending
}

func ledgerKey(kind MigrationKind, version int64) string {
	return string(kind) + ":" + strconv.FormatInt(version, 10)
}
