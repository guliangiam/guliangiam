package ssrf

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
)

func TestAllowlistRegistry_Validate(t *testing.T) {
	if err := ValidateRegistry(); err != nil {
		t.Fatalf("ValidateRegistry() = %v, want nil", err)
	}
}

func TestAllowlistRegistry_HasKnownEntries(t *testing.T) {
	// mcpservers.intranet_scan 是已知注册条目
	if !HasEntry("mcpservers.intranet_scan") {
		t.Error("HasEntry(mcpservers.intranet_scan) = false, want true")
	}
	// 未注册条目返回 false
	if HasEntry("unknown.biz") {
		t.Error("HasEntry(unknown.biz) = true, want false")
	}
}

func TestAllowlistRegistry_CIDRsForReturnsCopy(t *testing.T) {
	original := CIDRsFor("mcpservers.intranet_scan")
	if len(original) == 0 {
		t.Fatal("CIDRsFor returned empty slice")
	}
	// 修改返回值不应影响注册表
	original[0] = "HACKED"
	again := CIDRsFor("mcpservers.intranet_scan")
	if again[0] == "HACKED" {
		t.Errorf("CIDRsFor returns shared slice — mutation leaks into registry!")
	}
}

func TestAllowlistRegistry_NoMetadataCIDR(t *testing.T) {
	for _, e := range ListAllowlistEntries() {
		for _, c := range e.CIDRs {
			if c == "169.254.0.0/16" {
				t.Errorf("entry %q contains metadata CIDR 169.254.0.0/16", e.Name)
			}
		}
	}
}

func TestAllowlistRegistry_EntriesHaveDescriptions(t *testing.T) {
	for _, e := range ListAllowlistEntries() {
		if e.Description == "" {
			t.Errorf("entry %q has empty Description", e.Name)
		}
	}
}

func TestNamedHTTPClient_UnregisteredReturnsStrictClient(t *testing.T) {
	c := NamedHTTPClient("totally.unregistered.biz", 5*1000*1000*1000)
	if c == nil {
		t.Fatal("NamedHTTPClient returned nil")
	}
	// transport 必须存在且是 SafeTransport
	if c.Transport == nil {
		t.Error("NamedHTTPClient has nil Transport")
	}
}

// go test -v -run Allowlist
func TestAllowlistRegistry(t *testing.T) {
	t.Run("Validate", TestAllowlistRegistry_Validate)
	t.Run("HasKnownEntries", TestAllowlistRegistry_HasKnownEntries)
	t.Run("CIDRsForReturnsCopy", TestAllowlistRegistry_CIDRsForReturnsCopy)
	t.Run("NoMetadataCIDR", TestAllowlistRegistry_NoMetadataCIDR)
	t.Run("EntriesHaveDescriptions", TestAllowlistRegistry_EntriesHaveDescriptions)
	t.Run("UnregisteredReturnsStrictClient", TestNamedHTTPClient_UnregisteredReturnsStrictClient)
}

// ── 出站目的地预检（S-02/S-03/S-04 收敛） ───────────────────────────────

func TestIsIPAllowed_DefaultDenyPrivateLoopbackMetadata(t *testing.T) {
	private := []string{
		"127.0.0.1", "10.0.0.1", "172.16.0.1", "172.31.255.255",
		"192.168.1.1", "169.254.169.254", "169.254.1.1", "::1",
		"fc00::1", "fe80::1",
	}
	for _, raw := range private {
		if IsIPAllowed(net.ParseIP(raw), nil) {
			t.Errorf("IsIPAllowed(%s, nil) = true, want default deny", raw)
		}
	}
	public := []string{"8.8.8.8", "1.1.1.1", "2606:4700:4700::1111"}
	for _, raw := range public {
		if !IsIPAllowed(net.ParseIP(raw), nil) {
			t.Errorf("IsIPAllowed(%s, nil) = false, want public allowed", raw)
		}
	}
	if IsIPAllowed(nil, nil) {
		t.Error("IsIPAllowed(nil, nil) = true, want false")
	}
}

func TestIsIPAllowed_ExplicitAllowlistStillBlocksMetadata(t *testing.T) {
	allow := CIDRsFor(runtimePrivateTargetsEntry)
	for _, raw := range []string{"127.0.0.1", "10.2.3.4", "172.16.5.6", "192.168.9.10", "::1", "fc00::1"} {
		if !IsIPAllowed(net.ParseIP(raw), allow) {
			t.Errorf("IsIPAllowed(%s, runtime allowlist) = false, want allowed", raw)
		}
	}
	// 云元数据 / 链路本地永不进入任何 allowlist，即使打开私网开关也仍拒绝。
	for _, raw := range []string{"169.254.169.254", "169.254.10.10", "fe80::1"} {
		if IsIPAllowed(net.ParseIP(raw), allow) {
			t.Errorf("IsIPAllowed(%s, runtime allowlist) = true, metadata/link-local must stay blocked", raw)
		}
	}
}

func TestCheckDestination_DefaultDenyLoopbackPrivateMetadata(t *testing.T) {
	ctx := context.Background()
	blocked := []string{
		"127.0.0.1:1812", "10.0.0.1:514", "172.16.0.1:25",
		"192.168.1.1:80", "169.254.169.254:80", "[::1]:514",
	}
	for _, dest := range blocked {
		err := CheckDestination(ctx, "udp", dest, nil)
		if !errors.Is(err, ErrDestinationBlocked) {
			t.Errorf("CheckDestination(udp, %s, nil) = %v, want ErrDestinationBlocked", dest, err)
		}
	}
	// 公网字面 IP 只做解析与判定，不真正发 UDP，因此应无错误。
	if err := CheckDestination(ctx, "udp", "8.8.8.8:53", nil); err != nil {
		t.Errorf("CheckDestination(udp, 8.8.8.8:53, nil) = %v, want nil", err)
	}
}

func TestCheckDestination_RuntimeAllowlist(t *testing.T) {
	ctx := context.Background()
	allow := CIDRsFor(runtimePrivateTargetsEntry)
	for _, dest := range []string{"127.0.0.1:1812", "10.0.0.1:514", "192.168.1.1:25", "[::1]:514"} {
		if err := CheckDestination(ctx, "udp", dest, allow); err != nil {
			t.Errorf("CheckDestination(udp, %s, runtime allow) = %v, want nil", dest, err)
		}
	}
	// 元数据即便在显式私网 allowlist 下也必须拒绝。
	for _, dest := range []string{"169.254.169.254:80", "169.254.0.1:80"} {
		if err := CheckDestination(ctx, "tcp", dest, allow); !errors.Is(err, ErrDestinationBlocked) {
			t.Errorf("CheckDestination(tcp, %s, runtime allow) = %v, want ErrDestinationBlocked", dest, err)
		}
	}
}

func TestCheckDestination_RejectsInvalidInput(t *testing.T) {
	ctx := context.Background()
	if err := CheckDestination(ctx, "icmp", "8.8.8.8:53", nil); err == nil {
		t.Error("unsupported network must be rejected")
	}
	if err := CheckDestination(ctx, "udp", "no-port", nil); err == nil {
		t.Error("destination without port must be rejected")
	}
	if err := CheckDestination(ctx, "udp", "127.0.0.1:notaport", nil); err == nil {
		t.Error("non-numeric port must be rejected")
	}
}

func TestEnvAllowsPrivateTargets_StrictDefault(t *testing.T) {
	for _, name := range []string{"TEST_SSRF_BOOL_UNSET", "RUNTIME_ALLOW_PRIVATE_TARGETS", "PROVIDER_ALLOW_PRIVATE_TARGETS"} {
		t.Setenv(name, "")
	}
	cases := []struct {
		value string
		want  bool
	}{
		{"", false},
		{"false", false},
		{"0", false},
		{"no", false},
		{"TRUE", true},
		{"True", true},
		{"1", true},
		// 首尾空白在解析前 trim，" true " 必须视为开启。
		{" true ", true},
	}
	for _, tc := range cases {
		t.Setenv("TEST_SSRF_BOOL", tc.value)
		if got := EnvAllowsPrivateTargets("TEST_SSRF_BOOL"); got != tc.want {
			t.Errorf("EnvAllowsPrivateTargets(%q) with value %q = %v, want %v", "TEST_SSRF_BOOL", tc.value, got, tc.want)
		}
	}
}

func TestAllowlistRuntimePrivateTargets_EnvGate(t *testing.T) {
	t.Setenv(RuntimeAllowPrivateTargetsEnv, "")
	if got := AllowlistRuntimePrivateTargets(); got != nil {
		t.Errorf("default runtime allowlist = %v, want nil (strict)", got)
	}
	t.Setenv(RuntimeAllowPrivateTargetsEnv, "true")
	got := AllowlistRuntimePrivateTargets()
	if len(got) == 0 {
		t.Fatal("runtime allowlist must be non-empty when switch enabled")
	}
	joined := strings.Join(got, ";")
	if !strings.Contains(joined, "127.0.0.0/8") || !strings.Contains(joined, "10.0.0.0/8") {
		t.Errorf("runtime allowlist %v must include loopback/RFC1918", got)
	}
	for _, c := range got {
		if strings.HasPrefix(c, "169.254.") {
			t.Fatalf("runtime allowlist must never include metadata CIDR: %v", got)
		}
	}
}

func TestAllowlistProviderPrivateTargets_IndependentEnvGate(t *testing.T) {
	// RUNTIME 开关不能替代 PROVIDER 开关（两个信任域独立）。
	t.Setenv("RUNTIME_ALLOW_PRIVATE_TARGETS", "true")
	t.Setenv("PROVIDER_ALLOW_PRIVATE_TARGETS", "")
	if got := AllowlistProviderPrivateTargets(); got != nil {
		t.Errorf("provider allowlist must stay nil when only runtime switch is on, got %v", got)
	}
	t.Setenv("PROVIDER_ALLOW_PRIVATE_TARGETS", "1")
	if got := AllowlistProviderPrivateTargets(); len(got) == 0 {
		t.Error("provider allowlist must be non-empty when PROVIDER_ALLOW_PRIVATE_TARGETS=1")
	}
}
