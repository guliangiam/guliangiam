package applications

import "testing"

// DES-015 §4.5 测试矩阵（五条必测）：空数组允许 / 含口令允许 / 显式 SSO-only /
// 停用态 / 未知值 fail-close。四态判定只允许一个入口，用例直接钉死投影字段，
// 避免前端或协议侧再各自推导。
func TestDeriveSigninState_FiveRequiredCases(t *testing.T) {
	tests := []struct {
		name             string
		orgDisable       bool
		appDisable       bool
		methods          []string
		wantState        SigninState
		wantPassword     bool
		wantLocal        bool
		wantPolicy       bool
		wantMFA          bool
		wantDisabledFrom SigninDisabledSource
	}{
		{
			name:             "空数组允许",
			methods:          nil,
			wantState:        SigninStateUnconfigured,
			wantPassword:     true,
			wantLocal:        true,
			wantPolicy:       true,
			wantMFA:          false,
			wantDisabledFrom: SigninDisabledSourceNone,
		},
		{
			name:             "含口令允许",
			methods:          []string{"password", "oidc"},
			wantState:        SigninStateMixed,
			wantPassword:     true,
			wantLocal:        true,
			wantPolicy:       true,
			wantMFA:          false,
			wantDisabledFrom: SigninDisabledSourceNone,
		},
		{
			name:             "显式 SSO-only",
			methods:          []string{"oidc"},
			wantState:        SigninStateSSOOnly,
			wantPassword:     false,
			wantLocal:        false,
			wantPolicy:       false,
			wantMFA:          true,
			wantDisabledFrom: SigninDisabledSourceNone,
		},
		{
			name:             "停用态",
			appDisable:       true,
			methods:          []string{"password"},
			wantState:        SigninStateDisabled,
			wantPassword:     false,
			wantLocal:        false,
			wantPolicy:       false,
			wantMFA:          false,
			wantDisabledFrom: SigninDisabledSourceApplication,
		},
		{
			name:             "未知值 fail-close",
			methods:          []string{"Passwrod"},
			wantState:        SigninStateSSOOnly,
			wantPassword:     false,
			wantLocal:        false,
			wantPolicy:       false,
			wantMFA:          true,
			wantDisabledFrom: SigninDisabledSourceNone,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := DeriveSigninState(tc.orgDisable, tc.appDisable, tc.methods)
			if got.State != tc.wantState {
				t.Fatalf("state = %q, want %q", got.State, tc.wantState)
			}
			if got.PasswordAllowed != tc.wantPassword {
				t.Errorf("passwordAllowed = %v, want %v", got.PasswordAllowed, tc.wantPassword)
			}
			if got.LocalCredential != tc.wantLocal {
				t.Errorf("localCredential = %v, want %v", got.LocalCredential, tc.wantLocal)
			}
			if got.PasswordPolicyApplies != tc.wantPolicy {
				t.Errorf("passwordPolicyApplies = %v, want %v", got.PasswordPolicyApplies, tc.wantPolicy)
			}
			if got.MFARequired != tc.wantMFA {
				t.Errorf("mfaRequired = %v, want %v", got.MFARequired, tc.wantMFA)
			}
			if got.DisabledSource != tc.wantDisabledFrom {
				t.Errorf("disabledSource = %q, want %q", got.DisabledSource, tc.wantDisabledFrom)
			}
		})
	}
}

func TestDeriveSigninState_UnknownMethodReported(t *testing.T) {
	got := DeriveSigninState(false, false, []string{"Passwrod", "password"})
	if len(got.UnknownMethods) != 1 || got.UnknownMethods[0] != "Passwrod" {
		t.Fatalf("unknownMethods = %v, want [Passwrod]", got.UnknownMethods)
	}
	// 拼错的键不得被猜成 password：口令能力只由已登记键提供。
	if got.State != SigninStateMixed || !got.PasswordAllowed {
		t.Fatalf("state = %q passwordAllowed = %v", got.State, got.PasswordAllowed)
	}
}

func TestDeriveSigninState_AliasesNormalize(t *testing.T) {
	// 存量数据的展示值（大小写/首尾空白）必须与规范键等价。
	got := DeriveSigninState(false, false, []string{"  Password  "})
	if got.State != SigninStateMixed || !got.PasswordAllowed {
		t.Fatalf("state = %q passwordAllowed = %v", got.State, got.PasswordAllowed)
	}
	if len(got.UnknownMethods) != 0 {
		t.Fatalf("unknownMethods = %v, want empty", got.UnknownMethods)
	}
}

func TestDeriveSigninState_LDAPIsPasswordBasedWithoutLocalCredential(t *testing.T) {
	// LDAP 口令在外部目录：口令可用，但本地无凭据，强制改密/口令过期不适用。
	got := DeriveSigninState(false, false, []string{"LDAP"})
	if got.State != SigninStateMixed || !got.PasswordAllowed {
		t.Fatalf("state = %q passwordAllowed = %v", got.State, got.PasswordAllowed)
	}
	if got.LocalCredential || got.PasswordPolicyApplies {
		t.Fatalf("localCredential = %v policy = %v, want both false", got.LocalCredential, got.PasswordPolicyApplies)
	}
}

func TestDeriveSigninState_WebAuthnIsNotPasswordBased(t *testing.T) {
	// webauthn 使用公钥凭据而非口令：它是 SSO-only 之外的一个真实回归点。
	got := DeriveSigninState(false, false, []string{"webauthn"})
	if got.State != SigninStateSSOOnly || got.PasswordAllowed {
		t.Fatalf("state = %q passwordAllowed = %v", got.State, got.PasswordAllowed)
	}
	if !got.MFARequired {
		t.Fatalf("mfaRequired = false, want true (no password-based method)")
	}
}

func TestDeriveSigninState_DisableSourceTakesStricterLayer(t *testing.T) {
	both := DeriveSigninState(true, true, []string{"password"})
	if both.DisabledSource != SigninDisabledSourceOrganizationAndApplication {
		t.Fatalf("disabledSource = %q", both.DisabledSource)
	}
	orgOnly := DeriveSigninState(true, false, nil)
	if orgOnly.State != SigninStateDisabled || orgOnly.DisabledSource != SigninDisabledSourceOrganization {
		t.Fatalf("state = %q source = %q", orgOnly.State, orgOnly.DisabledSource)
	}
}

func TestApplicationPasswordLoginEnabled_TreatsEmptyAsAllowed(t *testing.T) {
	app := Application{}
	if !app.PasswordLoginEnabled() {
		t.Fatal("empty signin_methods must allow password login (存量行为)")
	}
	app.SigninMethods = []string{"oidc"}
	if app.PasswordLoginEnabled() {
		t.Fatal("explicit non-empty without password must be SSO-only")
	}
	app.SigninMethods = []string{"Password"}
	if !app.PasswordLoginEnabled() {
		t.Fatal("legacy display value must normalize to the canonical key")
	}
}
