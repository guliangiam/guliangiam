package applications

import "strings"

// NormalizeSigninMethod 把存储值规范化为注册表规范键（DES-015 §4.5）。
//
// 读侧统一走这里：去首尾空白、折叠大小写、别名查表。既不是规范键也没有别名映射的
// 值返回 ok=false——调用方必须按「口令不可用」处理并告警，不得猜测相似键。
func NormalizeSigninMethod(value string) (string, bool) {
	normalized := strings.ToLower(strings.TrimSpace(value))
	if normalized == "" {
		return "", false
	}
	key, ok := signinMethodAliases[normalized]
	return key, ok
}

// HasSigninMethod reports whether the application enables name. name must be a
// canonical key or a registered alias; stored values are normalized first so
// console/API casing cannot drift.
func (a Application) HasSigninMethod(name string) bool {
	target, ok := NormalizeSigninMethod(name)
	if !ok {
		return false
	}
	for _, method := range a.SigninMethods {
		if key, ok := NormalizeSigninMethod(method); ok && key == target {
			return true
		}
	}
	return false
}

// PasswordEnabled reports whether the application explicitly lists Password.
// 它回答「配置里写了什么」，不回答「是否允许口令登录」——后者见 PasswordLoginEnabled
// 与 DeriveSigninState（空数组等同存量行为，应视为允许）。
func (a Application) PasswordEnabled() bool { return a.HasSigninMethod(SigninMethodPassword) }

// PasswordLoginEnabled reports whether password login is allowed, applying the
// single derivation used by the login page: 空数组视为允许，显式非空且不含口令
// 才是 SSO-only，未知值 fail-close。
func (a Application) PasswordLoginEnabled() bool {
	return DeriveSigninState(false, a.DisableSignin, a.SigninMethods).PasswordAllowed
}

func (a Application) CodeSigninEnabled() bool {
	return a.HasSigninMethod(SigninMethodVerificationCode)
}
func (a Application) WebAuthnEnabled() bool { return a.HasSigninMethod(SigninMethodWebAuthn) }
func (a Application) WeChatEnabled() bool   { return a.HasSigninMethod(SigninMethodWeChat) }
func (a Application) DingTalkEnabled() bool { return a.HasSigninMethod(SigninMethodDingTalk) }
func (a Application) LarkEnabled() bool     { return a.HasSigninMethod(SigninMethodLark) }
func (a Application) CASEnabled() bool      { return a.HasSigninMethod(SigninMethodCAS) }
