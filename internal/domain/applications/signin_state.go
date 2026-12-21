package applications

import "sort"

// SigninState 是登录方式的四态判定结果（DES-015 §4.5）。四态分离的理由是处理路径
// 完全不同：停用要展示停用提示、未配置等同存量允许口令、仅 SSO 要隐藏口令表单并
// 强制 MFA、mixed 按常规策略。用同一个布尔表达会让文案与安全动作互相串线。
type SigninState string

const (
	SigninStateDisabled     SigninState = "disabled"
	SigninStateUnconfigured SigninState = "unconfigured"
	SigninStateSSOOnly      SigninState = "sso_only"
	SigninStateMixed        SigninState = "mixed"
)

// SigninDisabledSource 标注停用态来自哪一层，便于排障（组织 / 应用 / 两者同时）。
type SigninDisabledSource string

const (
	SigninDisabledSourceNone                       SigninDisabledSource = "none"
	SigninDisabledSourceOrganization               SigninDisabledSource = "organization"
	SigninDisabledSourceApplication                SigninDisabledSource = "application"
	SigninDisabledSourceOrganizationAndApplication SigninDisabledSource = "organization_and_application"
)

// SigninStateProjection 是四态判定的完整投影。前端只消费它，不重复实现判定。
//
//   - PasswordAllowed：是否允许口令登录（决定是否渲染口令表单与口令类 Tab）。
//   - LocalCredential：是否存在本地凭据（决定 MFA 是否必须强制）。
//   - PasswordPolicyApplies：强制改密与口令过期是否适用。
//   - MFARequired：SSO-only 无本地凭据来源，必须强制第二因素。
//   - UnknownMethods：既不规范也无别名映射的存储值，按 fail-close 处理并上报。
type SigninStateProjection struct {
	State                 SigninState          `json:"state"`
	PasswordAllowed       bool                 `json:"passwordAllowed"`
	LocalCredential       bool                 `json:"localCredential"`
	PasswordPolicyApplies bool                 `json:"passwordPolicyApplies"`
	MFARequired           bool                 `json:"mfaRequired"`
	DisabledSource        SigninDisabledSource `json:"disabledSource"`
	UnknownMethods        []string             `json:"unknownMethods,omitempty"`
}

// DeriveSigninState 是四态判定的唯一入口（DES-015 §4.4/§4.5 同源）。
//
// 判定顺序（命中即停，不允许同时命中两个状态）：
//  1. 组织级或应用级 disable_signin 为真 → disabled（取更严格者）。
//  2. signin_methods 为空数组 → unconfigured（等同存量允许口令）。
//  3. 已知方法里存在 password_based=true → mixed。
//  4. 其余（显式非空但无口令方法，或全部值未知而 fail-close）→ sso_only。
func DeriveSigninState(
	organizationDisableSignin bool,
	applicationDisableSignin bool,
	signinMethods []string,
) SigninStateProjection {
	passwordBased := false
	localCredential := false
	unknown := make([]string, 0)
	seenUnknown := make(map[string]struct{})

	for _, raw := range signinMethods {
		if raw == "" {
			continue
		}
		key, ok := NormalizeSigninMethod(raw)
		if !ok {
			// 未知值 fail-close：不计入口令能力，也不猜测相似键；原样上报供人工核对。
			if _, dup := seenUnknown[raw]; !dup {
				seenUnknown[raw] = struct{}{}
				unknown = append(unknown, raw)
			}
			continue
		}
		spec, ok := signinMethodSpecs[key]
		if !ok {
			continue
		}
		if spec.PasswordBased {
			passwordBased = true
		}
		if spec.LocalCredential {
			localCredential = true
		}
	}
	sort.Strings(unknown)

	projection := SigninStateProjection{
		DisabledSource: SigninDisabledSourceNone,
		UnknownMethods: unknown,
	}

	switch {
	case organizationDisableSignin && applicationDisableSignin:
		projection.State = SigninStateDisabled
		projection.DisabledSource = SigninDisabledSourceOrganizationAndApplication
		return projection
	case organizationDisableSignin:
		projection.State = SigninStateDisabled
		projection.DisabledSource = SigninDisabledSourceOrganization
		return projection
	case applicationDisableSignin:
		projection.State = SigninStateDisabled
		projection.DisabledSource = SigninDisabledSourceApplication
		return projection
	}

	configured := false
	for _, raw := range signinMethods {
		if raw != "" {
			configured = true
			break
		}
	}

	if !configured {
		// 空数组不视为「显式禁用」：等同存量行为，口令可用且口令生命周期规则照常适用。
		projection.State = SigninStateUnconfigured
		projection.PasswordAllowed = true
		projection.LocalCredential = true
		projection.PasswordPolicyApplies = true
		return projection
	}

	if passwordBased {
		projection.State = SigninStateMixed
		projection.PasswordAllowed = true
		projection.LocalCredential = localCredential
		// 只有存在本地凭据时强制改密/口令过期才有意义（LDAP 口令在外部目录）。
		projection.PasswordPolicyApplies = localCredential
		return projection
	}

	// 显式非空且无任何 password_based 方法（含全部值未知的 fail-close 情形）。
	projection.State = SigninStateSSOOnly
	projection.PasswordAllowed = false
	projection.LocalCredential = false
	projection.PasswordPolicyApplies = false
	projection.MFARequired = true
	return projection
}
