// Package aiupstream implements the infrastructure layer that talks to
// upstream LLM providers. All adapters in this package talk to the Core
// exclusively through the domain.UpstreamAdapter Port.
package aiupstream

import (
	"context"
	"net"
	"net/http"
	"time"

	platformssrf "github.com/guliangiam/guliangiam/internal/platform/ssrf"
)

// aiUpstreamDialTimeout bounds the underlying TCP dial of an AI upstream call.
const aiUpstreamDialTimeout = 10 * time.Second

// NewSSRFClient returns an *http.Client whose DialContext enforces the unified
// outbound SSRF boundary for AI Gateway upstreams.
//
// 默认严格（出站 SSRF 收敛 S-04）：仅允许公网（globally routable）目标，环回、
// RFC1918 私网、链路本地与云元数据地址一律在拨号前拒绝——不再无条件放行
// loopback/private。仅当部署级 PROVIDER_ALLOW_PRIVATE_TARGETS=true/1 时，才套用
// platform/ssrf 注册的 runtime.private_targets 最小网段（环回/RFC1918/ULA），
// 且云元数据 169.254.0.0/16 与链路本地在任何取值下仍被硬阻断。
//
// 拨号统一委托 platformssrf.SafeDialContext：解析全部地址、逐 IP 校验后直拨已
// 固定的 numeric IP，消除「校验后再次解析」的 DNS rebinding 窗口；重定向复用
// 统一 CheckRedirect（逐跳校验 + 跨源剥离 Authorization 等敏感头）。
//
// Proxy 仍读取环境变量（显式部署的出站代理）；在代理模式下目的主机名由代理负责
// 连接，该信任边界属于已记录的 enableProxy/部署代理决策（OPEN-API-119），不在
// 本函数的本地拨号 IP 校验范围内。
func NewSSRFClient(timeout time.Duration) *http.Client {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		DialContext:           ssrfDialContext,
	}
	return &http.Client{
		Timeout:       timeout,
		Transport:     transport,
		CheckRedirect: platformssrf.CheckRedirect,
	}
}

// ssrfDialContext 是 http.Transport.DialContext 适配器，把 AI upstream 的拨号
// 收敛到平台统一 SSRF 闸门，并由 PROVIDER_ALLOW_PRIVATE_TARGETS 决定是否追加
// 注册私网例外。
func ssrfDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	return platformssrf.SafeDialContext(ctx, network, addr, aiUpstreamDialTimeout, platformssrf.AllowlistProviderPrivateTargets())
}
