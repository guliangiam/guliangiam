package auth

import "strings"

// ProviderConfigUnifiedResource 是 DES-016 权限键收敛后的统一 Casbin obj。
//
// 验证码（captcha）、人脸识别（face-id）、通知渠道（notification）三类供应商
// 配置共用 provider-configs:{read,write,delete}。身份提供商（providers）不在
// 收敛范围：它的读写语义与生命周期独立，仍使用 providers:*。
const ProviderConfigUnifiedResource = "provider-configs"

// providerConfigLegacyKindScopes 是兼容窗口内的旧权限键 → 允许覆盖的 provider kind。
//
// 该表是运行期事实（PEP 回退判定的唯一依据），必须与
// contracts/registries/permissions.yaml 中对应条目的 kind_scope 保持一致；
// scripts/check-deprecated-permissions.py 会逐项比对并在漂移时失败。
var providerConfigLegacyKindScopes = map[string]string{
	"captcha-providers":      "captcha",
	"face-id-providers":      "face-id",
	"notification-providers": "notification",
}

// providerConfigKindFromPath 从请求路径推导供应商 kind。
//
// 路径首段即旧权限键（/api/v1/captcha-providers[/{id}] → captcha-providers），
// 因此 kind 与路径一一对应；无法映射时返回空串，调用方必须按 fail-close 处理，
// 不得把「未知 kind」当作「任意 kind」。
func providerConfigKindFromPath(path string) string {
	trimmed := strings.TrimPrefix(path, "/api/v1/")
	segment := strings.SplitN(trimmed, "/", 2)[0]
	if idx := strings.Index(segment, ":"); idx >= 0 {
		segment = segment[:idx]
	}
	return providerConfigLegacyKindScopes[segment]
}

// authorizationCandidate 是 Casbin 裁决的一对 (obj, act)。
type authorizationCandidate struct {
	resource string
	action   string
	// legacy 标记该候选来自兼容窗口的旧权限键，仅用于审计与测试断言。
	legacy bool
}

// buildAuthorizationCandidates 生成一次请求需要依次尝试的 Casbin 裁决候选。
//
// 普通资源：候选就是「路径资源 × 动作别名」，保持既有语义不变。
//
// 供应商配置类资源（DES-016 §权限键收敛）：
//  1. 先判统一键 provider-configs:{action}——收敛后的唯一授权入口；
//  2. 统一键未通过时回退旧键 {legacy}:{action}，但仅当请求 kind 命中该旧键的
//     kind_scope；kind 无法确定时旧键不进入候选（fail-close → 403），既不
//     允许旧键跨 kind 生效，也不给新键留下绕过 scope 的通道。
func buildAuthorizationCandidates(resource string, actions []string, requestPath string) []authorizationCandidate {
	legacyKey, isProviderConfig := legacyProviderConfigKey(resource)
	if !isProviderConfig {
		candidates := make([]authorizationCandidate, 0, len(actions))
		for _, action := range actions {
			candidates = append(candidates, authorizationCandidate{resource: resource, action: action})
		}
		return candidates
	}

	candidates := make([]authorizationCandidate, 0, len(actions)*2)
	for _, action := range actions {
		candidates = append(candidates, authorizationCandidate{
			resource: ProviderConfigUnifiedResource,
			action:   action,
		})
	}
	if kind := providerConfigKindFromPath(requestPath); kind != "" && kind == providerConfigLegacyKindScopes[legacyKey] {
		for _, action := range actions {
			candidates = append(candidates, authorizationCandidate{
				resource: legacyKey,
				action:   action,
				legacy:   true,
			})
		}
	}
	return candidates
}

// legacyProviderConfigKey 判断资源是否属于兼容窗口内的供应商配置旧键。
func legacyProviderConfigKey(resource string) (string, bool) {
	if _, ok := providerConfigLegacyKindScopes[resource]; ok {
		return resource, true
	}
	return "", false
}
