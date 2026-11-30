package users

import (
	"errors"
	"strings"
	"testing"

	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/passwordhistory"
)

func TestValidatePasswordComplexity_Valid(t *testing.T) {
	err := validatePasswordComplexity("Str0ng!Passw0rd", "testuser", orgdomain.DefaultPasswordPolicy())
	if err != nil {
		t.Errorf("expected valid password, got error: %v", err)
	}
}

// 组织策略 min=12 时，8 位密码必须被拒且 meta 指向 12。
func TestValidatePasswordComplexity_OrganizationMinLength(t *testing.T) {
	policy := orgdomain.DefaultPasswordPolicy()
	policy.MinLength = 12

	err := validatePasswordComplexity("Str0ng!8", "testuser", policy)
	appErr := assertUsersAppError(t, err, apperrors.CodeUnprocessableEntity)
	if appErr.Meta["min"] != 12 {
		t.Fatalf("meta = %v, want min=12", appErr.Meta)
	}

	err = validatePasswordComplexity("Str0ng!Pass1", "testuser", policy)
	if err != nil {
		t.Errorf("expected 12-character password to pass policy, got error: %v", err)
	}
}

func TestValidatePasswordComplexity_TooLong(t *testing.T) {
	longPass := ""
	for i := 0; i < 129; i++ {
		longPass += "a"
	}
	err := validatePasswordComplexity("A1!"+longPass, "testuser", orgdomain.DefaultPasswordPolicy())
	appErr := assertUsersAppError(t, err, apperrors.CodeUnprocessableEntity)
	if appErr.Meta["max"] != 128 {
		t.Fatalf("meta = %v, want max=128", appErr.Meta)
	}
}

func TestValidatePasswordComplexity_MissingUppercase(t *testing.T) {
	err := validatePasswordComplexity("alllowercase1!", "testuser", orgdomain.DefaultPasswordPolicy())
	appErr := assertUsersAppError(t, err, apperrors.CodeUnprocessableEntity)
	if appErr.Meta["field"] != "password" {
		t.Fatalf("meta = %v, want field=password", appErr.Meta)
	}
}

func TestValidatePasswordComplexity_MissingLowercase(t *testing.T) {
	err := validatePasswordComplexity("ALLUPPERCASE1!", "testuser", orgdomain.DefaultPasswordPolicy())
	assertUsersAppError(t, err, apperrors.CodeUnprocessableEntity)
}

func TestValidatePasswordComplexity_MissingDigit(t *testing.T) {
	err := validatePasswordComplexity("NoDigitsHere!", "testuser", orgdomain.DefaultPasswordPolicy())
	assertUsersAppError(t, err, apperrors.CodeUnprocessableEntity)
}

func TestValidatePasswordComplexity_MissingSpecial(t *testing.T) {
	err := validatePasswordComplexity("NoSpecial123", "testuser", orgdomain.DefaultPasswordPolicy())
	assertUsersAppError(t, err, apperrors.CodeUnprocessableEntity)
}

func TestValidatePasswordComplexity_ContainsUsername(t *testing.T) {
	err := validatePasswordComplexity("Testuser123!@", "testuser", orgdomain.DefaultPasswordPolicy())
	appErr := assertUsersAppError(t, err, apperrors.CodeUnprocessableEntity)
	if _, leaked := appErr.Meta["value"]; leaked {
		t.Fatalf("password value leaked into meta: %v", appErr.Meta)
	}
}

func TestValidatePasswordComplexity_EmptyUsername(t *testing.T) {
	err := validatePasswordComplexity("Str0ng!Passw0rd", "", orgdomain.DefaultPasswordPolicy())
	if err != nil {
		t.Errorf("expected valid when username is empty, got error: %v", err)
	}
}

func TestCheckPasswordHistoryMatchBeforeCorruptionFailsClosed(t *testing.T) {
	matchingHash, err := passwordhistory.Hash("Hist0ry!A2026Lp4$")
	if err != nil {
		t.Fatal(err)
	}
	entries := []userdomain.PasswordHistoryEntry{
		{PasswordHash: matchingHash, PasswordAlgo: userdomain.PasswordAlgorithmArgon2ID},
		{PasswordHash: "", PasswordAlgo: userdomain.PasswordAlgorithmArgon2ID},
	}
	err = checkPasswordHistoryAgainstEntries(entries, "Hist0ry!A2026Lp4$", 5)
	var appErr *apperrors.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("error = %v, want *apperrors.Error", err)
	}
	if appErr.Code != apperrors.CodeInternal {
		t.Fatalf("code = %v, want internal", appErr.Code)
	}
}

func TestCheckPasswordHistoryAgainstEntriesFailsClosedOnUnverifiableEntry(t *testing.T) {
	const password = "Hist0ry!A2026Lp4$"
	validHash, err := passwordhistory.Hash(password)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		entry userdomain.PasswordHistoryEntry
	}{
		{name: "empty hash", entry: userdomain.PasswordHistoryEntry{PasswordAlgo: userdomain.PasswordAlgorithmArgon2ID}},
		{name: "malformed legacy hash", entry: userdomain.PasswordHistoryEntry{PasswordAlgo: userdomain.PasswordAlgorithmArgon2ID, PasswordHash: strings.Repeat("z", 64)}},
		{name: "malformed argon2id hash", entry: userdomain.PasswordHistoryEntry{PasswordAlgo: userdomain.PasswordAlgorithmArgon2ID, PasswordHash: "$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$%%%"}},
		{name: "unknown algorithm", entry: userdomain.PasswordHistoryEntry{PasswordAlgo: "unknown", PasswordHash: validHash}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entries := []userdomain.PasswordHistoryEntry{
				tt.entry,
				{PasswordAlgo: userdomain.PasswordAlgorithmArgon2ID, PasswordHash: validHash},
			}
			err := checkPasswordHistoryAgainstEntries(entries, password, 5)
			var appErr *apperrors.Error
			if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeInternal {
				t.Fatalf("error = %v, want 500 internal before checking the matching entry", err)
			}
		})
	}
}
