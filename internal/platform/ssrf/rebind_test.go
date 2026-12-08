package ssrf

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// DNS rebinding 回归：DialContext 必须按已校验的 numeric IP 拨号，
// 不允许“校验后再解析”。注入的 lookupIPAddr 若被调用第二次即失败。
func TestSafeDialContextRejectsEmptyResolutionAndNonTCPNetwork(t *testing.T) {
	orig := lookupIPAddr
	lookupIPAddr = func(context.Context, string) ([]net.IPAddr, error) {
		return nil, nil
	}
	defer func() { lookupIPAddr = orig }()
	if conn, err := SafeDialContext(context.Background(), "tcp", "empty.test:80", time.Second, nil); err == nil {
		conn.Close()
		t.Fatal("empty DNS resolution must fail closed")
	}
	if _, err := SafeDialContext(context.Background(), "udp", "8.8.8.8:53", time.Second, nil); err == nil {
		t.Fatal("non-TCP network must be rejected")
	}
}

func TestSafeDialContextDialsValidatedNumericIPWithoutReresolve(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()

	var lookups int32
	orig := lookupIPAddr
	lookupIPAddr = func(ctx context.Context, host string) ([]net.IPAddr, error) {
		if atomic.AddInt32(&lookups, 1) > 1 {
			t.Error("host was re-resolved after validation (DNS rebinding window)")
		}
		return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
	}
	defer func() { lookupIPAddr = orig }()

	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	conn, err := SafeDialContext(context.Background(), "tcp", net.JoinHostPort("rebind.test", port), time.Second, []string{"127.0.0.0/8"})
	if err != nil {
		t.Fatalf("dial via validated IP failed: %v", err)
	}
	conn.Close()
	if got := atomic.LoadInt32(&lookups); got != 1 {
		t.Errorf("lookups = %d, want exactly 1", got)
	}
}

func TestSafeTransport_DialsValidatedNumericIPWithoutReresolve(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()

	var lookups int32
	orig := lookupIPAddr
	lookupIPAddr = func(ctx context.Context, host string) ([]net.IPAddr, error) {
		if atomic.AddInt32(&lookups, 1) > 1 {
			t.Error("host was re-resolved after validation (DNS rebinding window)")
		}
		return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
	}
	defer func() { lookupIPAddr = orig }()

	transport := SafeTransportWithAllowlist(2*time.Second, []string{"127.0.0.0/8"})
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	conn, err := transport.DialContext(context.Background(), "tcp", net.JoinHostPort("rebind.test", port))
	if err != nil {
		t.Fatalf("dial via validated IP failed: %v", err)
	}
	conn.Close()
	if got := atomic.LoadInt32(&lookups); got != 1 {
		t.Errorf("lookups = %d, want exactly 1", got)
	}
}

func TestSafeTransport_MixedResolutionBlockedWhenAnyIPUnsafe(t *testing.T) {
	orig := lookupIPAddr
	lookupIPAddr = func(ctx context.Context, host string) ([]net.IPAddr, error) {
		return []net.IPAddr{
			{IP: net.ParseIP("8.8.8.8")},
			{IP: net.ParseIP("169.254.169.254")}, // 云元数据
		}, nil
	}
	defer func() { lookupIPAddr = orig }()

	transport := SafeTransport(2 * time.Second)
	conn, err := transport.DialContext(context.Background(), "tcp", "mixed.test:80")
	if err == nil {
		conn.Close()
		t.Fatal("dial must fail when any resolved IP is unsafe")
	}
}

func TestSafeDialContextMixedResolutionBlockedWhenAnyIPUnsafe(t *testing.T) {
	orig := lookupIPAddr
	lookupIPAddr = func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{
			{IP: net.ParseIP("8.8.8.8")},
			{IP: net.ParseIP("::1")},
		}, nil
	}
	defer func() { lookupIPAddr = orig }()

	conn, err := SafeDialContext(context.Background(), "tcp", "mixed.test:389", time.Second, nil)
	if conn != nil {
		conn.Close()
		t.Fatal("dial must fail when any resolved IP is unsafe")
	}
	if err == nil || !strings.Contains(err.Error(), "ssrf: blocked target") {
		t.Fatalf("SafeDialContext() error = %v, want SSRF rejection", err)
	}
}

func TestSafeDialContextHonorsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	conn, err := SafeDialContext(ctx, "tcp", "8.8.8.8:389", time.Second, nil)
	if conn != nil {
		conn.Close()
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("SafeDialContext() error = %v, want context.Canceled", err)
	}
}
