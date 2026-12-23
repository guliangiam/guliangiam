package aiupstream

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// DNS rebinding 的「解析一次 → 校验全部 IP → 直拨已固定 numeric IP」回归由
// internal/platform/ssrf/rebind_test.go 在统一拨号闸门处覆盖；本文件聚焦 AI
// Gateway 边界的默认拒绝 / 显式开关语义（S-04）。

// startLoopbackAcceptor 启动真实环回 TCP 监听器，返回拨号地址与「收到连接」信号。
func startLoopbackAcceptor(t *testing.T) (address string, accepted <-chan struct{}) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	acceptedCh := make(chan struct{}, 1)
	go func() {
		defer ln.Close()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			select {
			case acceptedCh <- struct{}{}:
			default:
			}
			_ = conn.Close()
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	return ln.Addr().String(), acceptedCh
}

// 默认严格：环回即使有真实监听器也必须在拨号前被拒，且监听器收不到连接。
func TestSSRFDialContext_DefaultDeniesLoopback(t *testing.T) {
	addr, accepted := startLoopbackAcceptor(t)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	conn, err := ssrfDialContext(ctx, "tcp", addr)
	require.Error(t, err, "loopback target must be denied by default")
	if conn != nil {
		_ = conn.Close()
	}
	select {
	case <-accepted:
		t.Fatal("a default-denied loopback target must never receive a TCP connection")
	default:
	}
}

// 默认严格：RFC1918 私网、链路本地与云元数据地址全部在拨号前拒绝。使用 IP
// 字面量避免真实 DNS/网络依赖；SafeDialContext 在任何 Dial 之前完成校验。
func TestSSRFDialContext_DefaultDeniesPrivateAndMetadata(t *testing.T) {
	for _, addr := range []string{
		"10.0.0.1:80",
		"172.16.0.1:80",
		"192.168.1.1:80",
		"169.254.169.254:80", // 云元数据
		"169.254.1.1:80",     // 链路本地
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		conn, err := ssrfDialContext(ctx, "tcp", addr)
		cancel()
		require.Error(t, err, "target %s must be denied by default", addr)
		if conn != nil {
			_ = conn.Close()
		}
	}
}

// 显式 PROVIDER_ALLOW_PRIVATE_TARGETS=true 后环回（自托管/本地模型）可达。
func TestSSRFDialContext_AllowsLoopbackWhenProviderPrivateEnabled(t *testing.T) {
	t.Setenv("PROVIDER_ALLOW_PRIVATE_TARGETS", "true")
	addr, _ := startLoopbackAcceptor(t)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	conn, err := ssrfDialContext(ctx, "tcp", addr)
	require.NoError(t, err, "loopback must be allowed when PROVIDER_ALLOW_PRIVATE_TARGETS=true")
	require.NotNil(t, conn)
	_ = conn.Close()
}

// 即使显式打开私网例外，云元数据/链路本地仍然硬阻断（不进入任何 allowlist）。
func TestSSRFDialContext_MetadataStillBlockedWhenProviderPrivateEnabled(t *testing.T) {
	t.Setenv("PROVIDER_ALLOW_PRIVATE_TARGETS", "true")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	conn, err := ssrfDialContext(ctx, "tcp", "169.254.169.254:80")
	require.Error(t, err, "cloud metadata must stay blocked even with the private-target switch on")
	if conn != nil {
		_ = conn.Close()
	}
}
