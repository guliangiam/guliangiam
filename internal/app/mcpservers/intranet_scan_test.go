package mcpservers

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/platform/ssrf"
)

func TestIsMcpEndpoint_ProbeStatus(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		wantTrue bool
	}{
		{name: "ok", status: http.StatusOK, wantTrue: true},
		{name: "not_found", status: http.StatusNotFound, wantTrue: true},
		{name: "server_error", status: http.StatusInternalServerError, wantTrue: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/mcp" {
					http.NotFound(w, r)
					return
				}
				w.WriteHeader(tc.status)
			}))
			defer srv.Close()

			if got := IsMcpEndpoint(context.Background(), srv.URL); got != tc.wantTrue {
				t.Fatalf("IsMcpEndpoint = %v, want %v (status %d)", got, tc.wantTrue, tc.status)
			}
		})
	}
}

func TestIsMcpEndpoint_CancelledContextReturnsFalse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if IsMcpEndpoint(ctx, srv.URL) {
		t.Fatal("cancelled context must abort the probe instead of reporting a hit")
	}
}

func TestIsMcpEndpoint_RejectsInvalidURL(t *testing.T) {
	cases := []string{"", "ftp://example.com", "not-a-url"}
	for _, raw := range cases {
		if IsMcpEndpoint(context.Background(), raw) {
			t.Fatalf("IsMcpEndpoint(%q) = true, want false", raw)
		}
	}
}

// TestIntranetScanDialGate_NamedAllowlistAllowsLoopback pins the positive side
// of the S-02 gate: the intranet_scan named allowlist is an approved exception
// that still permits loopback TCP probes used by local fixtures.
func TestIntranetScanDialGate_NamedAllowlistAllowsLoopback(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer ln.Close()
	go func() {
		conn, acceptErr := ln.Accept()
		if acceptErr == nil {
			_ = conn.Close()
		}
	}()

	allowlist := ssrf.CIDRsFor("mcpservers.intranet_scan")
	require.NotEmpty(t, allowlist)
	_, port, err := net.SplitHostPort(ln.Addr().String())
	require.NoError(t, err)

	conn, err := ssrf.SafeDialContext(context.Background(), "tcp", net.JoinHostPort("127.0.0.1", port), time.Second, allowlist)
	require.NoError(t, err)
	if conn != nil {
		_ = conn.Close()
	}
}

// TestIntranetScanDialGate_BlocksMetadataAndLinkLocal verifies the S-02 red
// line: even with the intranet_scan allowlist, cloud metadata (169.254.0.0/16)
// and IPv6 link-local are never dialed.
func TestIntranetScanDialGate_BlocksMetadataAndLinkLocal(t *testing.T) {
	allowlist := ssrf.CIDRsFor("mcpservers.intranet_scan")
	for _, cidr := range allowlist {
		require.NotContains(t, cidr, "169.254.", "metadata segment must never be registered")
	}
	for _, target := range []string{"169.254.169.254:80", "169.254.10.10:80", "[fe80::1]:80"} {
		conn, err := ssrf.SafeDialContext(context.Background(), "tcp", target, time.Second, allowlist)
		if conn != nil {
			_ = conn.Close()
		}
		require.Error(t, err, "target %s must be blocked by scan gate", target)
	}
}

// TestSyncIntranetServers_MetadataCIDRNeverDiscovered drives the real scan
// fan-out with a small metadata-segment CIDR. Every probe must be rejected at
// the SSRF gate (open=false), so no server is discovered and no UOW/UUID/Clock
// dependency is touched (the zero Service is safe because registration is
// skipped when Discovered is empty).
func TestSyncIntranetServers_MetadataCIDRNeverDiscovered(t *testing.T) {
	svc := Service{}
	result, err := svc.SyncIntranetServers(context.Background(), SyncIntranetServersRequest{
		OrganizationID: "org-1",
		CIDRs:          []string{"169.254.169.248/29"},
		Ports:          []int{80},
	})
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Empty(t, result.Discovered, "metadata probes must never register as open MCP servers")
}
