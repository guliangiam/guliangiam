package organizations

import "testing"

func TestEffectivePasswordPolicy_DefaultWhenUnset(t *testing.T) {
	policy := EffectivePasswordPolicy(nil)
	if policy.MinLength != DefaultPasswordMinLength {
		t.Fatalf("MinLength = %d, want %d", policy.MinLength, DefaultPasswordMinLength)
	}
	if policy.MaxLength != DefaultPasswordMaxLength {
		t.Fatalf("MaxLength = %d, want %d", policy.MaxLength, DefaultPasswordMaxLength)
	}
	if policy.PasswordHistoryCount != 5 {
		t.Fatalf("PasswordHistoryCount = %d, want 5", policy.PasswordHistoryCount)
	}
	if policy.PasswordMaxAgeDays != 90 {
		t.Fatalf("PasswordMaxAgeDays = %d, want 90", policy.PasswordMaxAgeDays)
	}

	org := &Organization{}
	policy = EffectivePasswordPolicy(org)
	if policy != DefaultPasswordPolicy() {
		t.Fatalf("policy = %+v, want default %+v", policy, DefaultPasswordPolicy())
	}
}

func TestEffectivePasswordPolicy_OrganizationOverrides(t *testing.T) {
	org := &Organization{}
	org.Security.PasswordPolicy = map[string]any{
		"minLength":            16,
		"maxLength":            64,
		"requireSpecial":       true,
		"passwordHistoryCount": 10,
		"passwordMaxAgeDays":   30,
	}

	policy := EffectivePasswordPolicy(org)
	if policy.MinLength != 16 {
		t.Fatalf("MinLength = %d, want 16", policy.MinLength)
	}
	if policy.MaxLength != 64 {
		t.Fatalf("MaxLength = %d, want 64", policy.MaxLength)
	}
	if !policy.RequireSpecial {
		t.Fatal("RequireSpecial = false, want true")
	}
	if policy.PasswordHistoryCount != 10 {
		t.Fatalf("PasswordHistoryCount = %d, want 10", policy.PasswordHistoryCount)
	}
	if policy.PasswordMaxAgeDays != 30 {
		t.Fatalf("PasswordMaxAgeDays = %d, want 30", policy.PasswordMaxAgeDays)
	}
	// 未配置的字段仍沿用默认值。
	if !policy.RequireUppercase || !policy.RequireDigit {
		t.Fatal("unspecified character-class requirements should keep defaults")
	}
}

func TestEffectivePasswordPolicy_FractionalLegacyValuesUseBaseline(t *testing.T) {
	org := &Organization{}
	org.Security.PasswordPolicy = map[string]any{
		"minLength":            16.5,
		"maxLength":            64.5,
		"passwordHistoryCount": 5.5,
		"passwordMaxAgeDays":   30.5,
	}

	policy := EffectivePasswordPolicy(org)
	if policy != DefaultPasswordPolicy() {
		t.Fatalf("fractional legacy policy must use the platform baseline: got %+v, want %+v", policy, DefaultPasswordPolicy())
	}
}

func TestEffectivePasswordPolicy_CannotWeakenPlatformBaseline(t *testing.T) {
	org := &Organization{}
	org.Security.PasswordPolicy = map[string]any{
		"minLength":             6,
		"maxLength":             256,
		"requireUppercase":      false,
		"requireLowercase":      false,
		"requireDigit":          false,
		"requireSpecial":        false,
		"rejectCommonPasswords": false,
		"rejectUsername":        false,
		"passwordHistoryCount":  100,
		"passwordMaxAgeDays":    0,
	}

	policy := EffectivePasswordPolicy(org)
	if policy != DefaultPasswordPolicy() {
		t.Fatalf("legacy weak policy must normalize to the platform baseline: got %+v, want %+v", policy, DefaultPasswordPolicy())
	}
}
