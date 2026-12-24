package ssrf

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// RuntimeAllowPrivateTargetsEnv 是非 HTTP 运行时出站（RADIUS、运行时 SMTP
// 中继、Syslog TCP/UDP）的部署级私网例外开关。默认未设置/false 时这些出站与
// HTTP 客户端一样严格：仅公网可达；显式 true/1 才套用 runtime.private_targets
// 注册网段。云元数据/链路本地在任何取值下都保持阻断。
const RuntimeAllowPrivateTargetsEnv = "RUNTIME_ALLOW_PRIVATE_TARGETS"

// runtimePrivateTargetsEntry 是运行时非 HTTP 出站复用的注册条目名。
const runtimePrivateTargetsEntry = "runtime.private_targets"

// AllowlistEntry 描述一个被 SSRF 防护系统**显式放行**的业务场景。
//
// 集中管理目的：
//  1. 审计可见 —— 一眼看到「谁、为什么、放哪些网段」
//  2. 与默认阻断行为形成对照（IsSafeIP 默认断私有网段，这里显式放行是例外）
//  3. 后续可加环境变量强制禁用某条（CSP 模式）
type AllowlistEntry struct {
	// Name 业务名（唯一标识符，用于日志 + 审计）
	Name string
	// Description 业务理由（必须解释为什么这个业务需要放行）
	Description string
	// CIDRs 放行的网段（"10.0.0.0/8" 等）
	CIDRs []string
}

// allowlistRegistry 集中注册所有 SSRF 放行场景。
// 任何业务如果需要放行私有网段，**必须**在此处注册，而不是在业务代码里硬编码。
//
// 审查红线：每个 Entry 必须回答两个问题 ——
//
//	a) 为什么这个业务需要访问私有网段（业务合法性）？
//	b) 放哪些网段（最小原则）？
//
// 例：内网扫描是合法业务，但只放 RFC1918 / loopback / ULA，绝对不放 metadata 169.254.0.0/16。
var allowlistRegistry = []AllowlistEntry{
	{
		Name:        "scim.private_targets",
		Description: "自托管 SCIM 连接器显式开启 SCIM_ALLOW_PRIVATE_TARGETS 后允许回环/RFC1918/ULA；链路本地元数据始终阻断",
		CIDRs: []string{
			"127.0.0.0/8",
			"10.0.0.0/8",
			"172.16.0.0/12",
			"192.168.0.0/16",
			"::1/128",
			"fc00::/7",
		},
	},
	{
		Name:        "mcpservers.intranet_scan",
		Description: "合法内网资产发现：扫 RFC1918 + loopback + ULA，不放 metadata 段（169.254.0.0/16 始终阻断）",
		CIDRs: []string{
			"10.0.0.0/8",
			"172.16.0.0/12",
			"192.168.0.0/16",
			"127.0.0.0/8",
			"::1/128",
			"fc00::/7", // ULA
		},
	},
	{
		Name:        runtimePrivateTargetsEntry,
		Description: "非 HTTP 运行时出站（RADIUS、运行时 SMTP 中继、Syslog TCP/TLS/UDP）在部署级 RUNTIME_ALLOW_PRIVATE_TARGETS=true 后允许回环/RFC1918/ULA；链路本地元数据始终阻断。AI Gateway upstream 复用同一最小网段集合，但由 PROVIDER_ALLOW_PRIVATE_TARGETS 独立开关控制",
		CIDRs: []string{
			"127.0.0.0/8",
			"10.0.0.0/8",
			"172.16.0.0/12",
			"192.168.0.0/16",
			"::1/128",
			"fc00::/7", // ULA
		},
	},
}

// EnvAllowsPrivateTargets 解析一个部署级私网例外开关。仅大小写不敏感的
// true/1 视为显式开启（与 SCIM/PROVIDER/RUNTIME 三个 *_ALLOW_PRIVATE_TARGETS
// 开关的严格默认一致）；未设置、false、0 或任何无法识别的值都保持严格默认，
// 避免拼写错误意外放开内网。
func EnvAllowsPrivateTargets(envName string) bool {
	return parsePrivateTargetsSwitch(os.Getenv(envName))
}

// parsePrivateTargetsSwitch 对已读取的环境变量值做严格布尔判定。
func parsePrivateTargetsSwitch(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "1":
		return true
	default:
		return false
	}
}

// AllowlistRuntimePrivateTargets 返回运行时非 HTTP 出站（RADIUS/SMTP/Syslog）
// 当前生效的私网例外网段。默认（开关未开）返回 nil，即严格公网-only；显式
// RUNTIME_ALLOW_PRIVATE_TARGETS=true/1 时返回 runtime.private_targets 注册
// 网段副本。调用方应把结果传给 SafeDialContext 或 CheckDestination。
func AllowlistRuntimePrivateTargets() []string {
	// 直接以导出的环境变量名常量作为 os.Getenv 首参，便于环境变量注册表的
	// 静态读取点扫描把 RUNTIME_ALLOW_PRIVATE_TARGETS 绑定到真实 Go 读取点。
	if !parsePrivateTargetsSwitch(os.Getenv(RuntimeAllowPrivateTargetsEnv)) {
		return nil
	}
	return CIDRsFor(runtimePrivateTargetsEntry)
}

// AllowlistProviderPrivateTargets 返回 AI Gateway / Provider 出站当前生效的
// 私网例外网段，由 PROVIDER_ALLOW_PRIVATE_TARGETS 独立控制（与管理面连接测试、
// AI upstream 共用同一显式授权语义）。默认 nil（严格公网-only）。
func AllowlistProviderPrivateTargets() []string {
	const envName = "PROVIDER_ALLOW_PRIVATE_TARGETS"
	if !parsePrivateTargetsSwitch(os.Getenv(envName)) {
		return nil
	}
	return CIDRsFor(runtimePrivateTargetsEntry)
}

// CIDRsFor 返回 named entry 的 CIDR 列表。未注册返回 nil（零值 = 默认严格阻断）。
//
// 业务代码调用示例：
//
//	client := ssrf.SafeHTTPClientWithAllowlist(5*time.Second, ssrf.CIDRsFor("mcpservers.intranet_scan"))
func CIDRsFor(name string) []string {
	for _, e := range allowlistRegistry {
		if e.Name == name {
			// 返回副本，防止业务代码修改注册表
			out := make([]string, len(e.CIDRs))
			copy(out, e.CIDRs)
			return out
		}
	}
	return nil
}

// ListAllowlistEntries 返回当前所有注册的 allowlist 条目（用于健康检查 / 运维诊断）。
func ListAllowlistEntries() []AllowlistEntry {
	out := make([]AllowlistEntry, len(allowlistRegistry))
	copy(out, allowlistRegistry)
	return out
}

// HasEntry 返回指定业务是否有 SSRF allowlist 注册。
func HasEntry(name string) bool {
	for _, e := range allowlistRegistry {
		if e.Name == name {
			return true
		}
	}
	return false
}

// NamedHTTPClient 返回一个带 SSRF 防护 + 指定业务 allowlist 的 *http.Client。
// name 未注册时 allowlist 为 nil（严格阻断模式）。
func NamedHTTPClient(name string, timeout time.Duration) *http.Client {
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	return SafeHTTPClientWithAllowlist(timeout, CIDRsFor(name))
}

// NamedHTTPClientOrDie 返回带 allowlist 的 client；name 未注册时 panic。
// 用于启动期检查（如果业务声明需要 allowlist 却没注册，进程应在启动时就失败）。
func NamedHTTPClientOrDie(name string, timeout time.Duration) *http.Client {
	if !HasEntry(name) {
		panic("ssrf: allowlist entry not registered for " + name +
			" — add to allowlistRegistry or use SafeHTTPClient")
	}
	return NamedHTTPClient(name, timeout)
}

// ValidateRegistry 在启动时调用，拒绝非法 CIDR（防止 typo 导致放行/阻断错位）。
func ValidateRegistry() error {
	for _, e := range allowlistRegistry {
		if strings.TrimSpace(e.Name) == "" {
			return apperrors.NewInvalidArgument("allowlist: entry has empty Name")
		}
		if strings.TrimSpace(e.Description) == "" {
			return apperrors.NewInvalidArgument(fmt.Sprintf("allowlist: entry %q has empty Description", e.Name))
		}
		if len(e.CIDRs) == 0 {
			return apperrors.NewInvalidArgument(fmt.Sprintf("allowlist: entry %q has empty CIDRs", e.Name))
		}
		// metadata 段禁止出现在任何 allowlist
		for _, c := range e.CIDRs {
			if c == "169.254.0.0/16" || strings.HasPrefix(c, "169.254.") {
				return apperrors.NewInvalidArgument(fmt.Sprintf("allowlist: entry %q must not include metadata CIDR 169.254.0.0/16", e.Name))
			}
		}
	}
	return nil
}
