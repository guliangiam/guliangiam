package config

import (
	"strings"
	"testing"
)

const softwareKEKRefusal = "Production requires KMS/HSM, or explicitly set ALLOW_SOFTWARE_KEK_IN_PROD=true"

// 生产 + 软件 KEK + 开关缺失/false → 拒绝启动，错误文案固定（设计 §3.1/§7.1）。
func TestResolveSoftwareKEKPolicy_ProductionSoftwareRefusedByDefault(t *testing.T) {
	for _, provider := range []string{"", "env", "environment", "none", "disabled", "  ENV\t", "NoNe"} {
		for _, allow := range []string{"", "false", "0", "no", "off", "FALSE"} {
			policy, err := ResolveSoftwareKEKPolicy(true, provider, allow)
			if err == nil {
				t.Fatalf("provider=%q allow=%q: production software KEK must be refused by default", provider, allow)
			}
			if !strings.Contains(err.Error(), softwareKEKRefusal) {
				t.Fatalf("provider=%q allow=%q: err=%q, want fixed refusal %q", provider, allow, err.Error(), softwareKEKRefusal)
			}
			if policy.Allowed || policy.Escaped {
				t.Fatalf("provider=%q allow=%q: refused policy must not be Allowed/Escaped: %+v", provider, allow, policy)
			}
		}
	}
}

// 生产 + 软件 KEK + 开关 true → 放行且 Escaped（设计 §3.1/§7.2）。
func TestResolveSoftwareKEKPolicy_ProductionSoftwareEscapedWhenOptedIn(t *testing.T) {
	for _, provider := range []string{"", "env", "none", "disabled"} {
		for _, allow := range []string{"true", "1", "yes", "on", "TRUE", " True "} {
			policy, err := ResolveSoftwareKEKPolicy(true, provider, allow)
			if err != nil {
				t.Fatalf("provider=%q allow=%q: explicit opt-in must allow startup: %v", provider, allow, err)
			}
			if !policy.Allowed || !policy.Escaped {
				t.Fatalf("provider=%q allow=%q: want Allowed+Escaped, got %+v", provider, allow, policy)
			}
		}
	}
}

// 非法布尔字面量在生产 fail-close，不静默当作 false 放行或当作 true 降级（设计 §3.2/§7.3）。
func TestResolveSoftwareKEKPolicy_InvalidLiteralFailsCloseInProduction(t *testing.T) {
	for _, allow := range []string{"ture", "enabled", "2", "maybe", "truthy"} {
		policy, err := ResolveSoftwareKEKPolicy(true, "env", allow)
		if err == nil {
			t.Fatalf("allow=%q: invalid literal must fail closed in production", allow)
		}
		if policy.Allowed || policy.Escaped {
			t.Fatalf("allow=%q: invalid literal must not allow/escape: %+v", allow, policy)
		}
		if !strings.Contains(err.Error(), "ALLOW_SOFTWARE_KEK_IN_PROD") {
			t.Fatalf("allow=%q: err=%q must name the switch", allow, err.Error())
		}
	}
}

// vault 托管 KEK 不受开关影响：生产任意开关取值都放行且不 Escaped（设计 §3.1/§7.4）。
func TestResolveSoftwareKEKPolicy_VaultManagedUnaffected(t *testing.T) {
	for _, allow := range []string{"", "false", "true", "garbage"} {
		policy, err := ResolveSoftwareKEKPolicy(true, "vault", allow)
		if err != nil {
			t.Fatalf("allow=%q: vault managed KEK must not be gated by the switch: %v", allow, err)
		}
		if !policy.Allowed || policy.Escaped {
			t.Fatalf("allow=%q: vault want Allowed without Escaped, got %+v", allow, policy)
		}
	}
}

// 非 production 软件 KEK 本就允许，开关任意取值不阻断也不 Escaped（设计 §3.1/§7.5）。
func TestResolveSoftwareKEKPolicy_NonProductionUnconstrained(t *testing.T) {
	for _, allow := range []string{"", "false", "true", "garbage"} {
		policy, err := ResolveSoftwareKEKPolicy(false, "none", allow)
		if err != nil {
			t.Fatalf("allow=%q: non-production must not be gated: %v", allow, err)
		}
		if !policy.Allowed || policy.Escaped {
			t.Fatalf("allow=%q: non-production want Allowed without Escaped, got %+v", allow, policy)
		}
	}
}
