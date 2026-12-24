package audit

import (
	"context"
	"errors"
	"net"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/platform/ssrf"
)

func TestNewSyslogSink_Validates(t *testing.T) {
	_, err := NewSyslogSink(SyslogConfig{Port: 514})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "host is required")

	_, err = NewSyslogSink(SyslogConfig{Host: "127.0.0.1", Port: 0})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "port 0")

	_, err = NewSyslogSink(SyslogConfig{Host: "127.0.0.1", Port: 514, Protocol: "SCTP"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "protocol")

	_, err = NewSyslogSink(SyslogConfig{Host: "127.0.0.1", Port: 514, Facility: "custom"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "facility")

	_, err = NewSyslogSink(SyslogConfig{Host: "127.0.0.1", Port: 514, Format: "JSON"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "format")
}

func TestSyslogSink_FormatRFC5424(t *testing.T) {
	sink, err := NewSyslogSink(SyslogConfig{Host: "127.0.0.1", Port: 514})
	require.NoError(t, err)

	line := sink.format(Event{Type: "user.login", ActorID: "actor-1", Resource: "users", ResourceID: "user-1"})
	assert.Contains(t, line, "<38>1 ")
	assert.Contains(t, line, " user.login ")
	assert.Contains(t, line, `"actor":"actor-1"`)
}

var rfc3164EnvelopeRE = regexp.MustCompile(
	`^<\d{1,3}>(?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec) ` +
		`(?: [1-9]|[12][0-9]|3[01]) ` +
		`(?:[01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9] ` +
		`\S+ [^\[\]]+\[\d+\]: .+$`,
)

func TestSyslogSink_FormatRFC3164(t *testing.T) {
	sink, err := NewSyslogSink(SyslogConfig{Host: "127.0.0.1", Port: 514, Format: "RFC 3164", Tag: "iam"})
	require.NoError(t, err)

	line := sink.format(Event{Type: "user.login", ActorID: "actor-1"})
	assert.Contains(t, line, "<38>")
	assert.Contains(t, line, "iam[")
	assert.Regexp(t, rfc3164EnvelopeRE, line, "RFC 3164 envelope must have a BSD timestamp, not an RFC 5424 version")
}

func TestRFC3164EnvelopeMatcherTimeBoundaries(t *testing.T) {
	tests := []struct {
		name  string
		line  string
		match bool
	}{
		{
			name:  "evening December timestamp contains legacy false-positive substring",
			line:  "<38>Dec 21 20:00:00 host iam[123]: user.login",
			match: true,
		},
		{
			name:  "single digit January day uses BSD space padding",
			line:  "<38>Jan  1 00:00:00 host iam[123]: user.login",
			match: true,
		},
		{
			name:  "last day and last second",
			line:  "<38>Mar 31 23:59:59 host iam[123]: user.login",
			match: true,
		},
		{
			name:  "RFC5424 versioned envelope is rejected",
			line:  "<38>1 2026-12-21T20:00:00Z host iam 123 - user.login",
			match: false,
		},
		{
			name:  "missing seconds are rejected",
			line:  "<38>Dec 21 20:00 host iam[123]: user.login",
			match: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.match {
				assert.Regexp(t, rfc3164EnvelopeRE, tt.line)
			} else {
				assert.NotRegexp(t, rfc3164EnvelopeRE, tt.line)
			}
		})
	}
}

func TestSyslogSink_MessageIDIsBounded(t *testing.T) {
	assert.Equal(t, "-", syslogMsgID(""))
	assert.Len(t, syslogMsgID("a.very.long.event.name.that.exceeds.the.rfc5424.limit"), 32)
}

// TestFrameMessage pins the OPEN-API-75 P10 deviation fix: TLS must use
// RFC 5425 §3.1.1 octet counting ("<LEN> SP MSG"), plain TCP keeps the
// RFC 6587 §3.2 LF-terminated non-transparent framing, UDP carries the bare
// message. The previous implementation sent LF framing over TLS too, which
// desynchronizes a spec-conformant receiver.
func TestFrameMessage(t *testing.T) {
	assert.Equal(t, "6 <14>hi", frameMessage("TLS", "<14>hi"))
	assert.Equal(t, "<14>hi\n", frameMessage("TCP", "<14>hi"))
	assert.Equal(t, "<14>hi", frameMessage("UDP", "<14>hi"))

	// The octet count must be the byte length of the message itself.
	line := "<14>1 2026-11-14T00:00:00Z host app pid - 中文"
	framed := frameMessage("TLS", line)
	assert.Equal(t, strconv.Itoa(len(line))+" "+line, framed)
}

func TestSyslogSink_SendsTCP(t *testing.T) {
	// 环回 syslog fixture 显式选择加入运行时私网目标放行。
	t.Setenv("RUNTIME_ALLOW_PRIVATE_TARGETS", "true")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer ln.Close()

	host, port := splitHostPort(t, ln.Addr().String())
	sink, err := NewSyslogSink(SyslogConfig{Host: host, Port: port, Protocol: "TCP"})
	require.NoError(t, err)
	defer sink.Close()

	require.NoError(t, sink.Send(context.Background(), Event{Type: "test.event", ActorID: "actor"}))

	conn, err := ln.Accept()
	require.NoError(t, err)
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	require.NoError(t, err)

	// Plain TCP: exactly one LF-terminated message, no length prefix.
	payload := string(buf[:n])
	require.True(t, strings.HasSuffix(payload, "\n"), "TCP payload must end with LF")
	assert.Equal(t, 1, strings.Count(payload, "\n"))
	assert.True(t, strings.HasPrefix(payload, "<38>"), "TCP payload must not carry an octet-count prefix")
	assert.Contains(t, payload, "test.event")
}

func TestSyslogSink_SendsUDP(t *testing.T) {
	// 环回 syslog fixture 显式选择加入运行时私网目标放行。
	t.Setenv("RUNTIME_ALLOW_PRIVATE_TARGETS", "true")
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	defer conn.Close()

	host, port := splitHostPort(t, conn.LocalAddr().String())
	sink, err := NewSyslogSink(SyslogConfig{Host: host, Port: port})
	require.NoError(t, err)
	defer sink.Close()

	require.NoError(t, sink.Send(context.Background(), Event{Type: "test.event", ActorID: "actor"}))

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 2048)
	n, _, err := conn.ReadFrom(buf)
	require.NoError(t, err)
	assert.Contains(t, string(buf[:n]), "test.event")
}

func splitHostPort(t *testing.T, address string) (string, int) {
	t.Helper()
	host, portText, err := net.SplitHostPort(address)
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)
	return host, port
}

func TestSyslogDial_DefaultDenyLoopback(t *testing.T) {
	ctx := context.Background()

	tcpSink, err := NewSyslogSink(SyslogConfig{Host: "127.0.0.1", Port: 514, Protocol: "TCP"})
	require.NoError(t, err)
	conn, err := tcpSink.dial(ctx)
	if conn != nil {
		_ = conn.Close()
	}
	require.Error(t, err)
	assert.Contains(t, err.Error(), "blocked")

	udpSink, err := NewSyslogSink(SyslogConfig{Host: "127.0.0.1", Port: 514, Protocol: "UDP"})
	require.NoError(t, err)
	conn, err = udpSink.dial(ctx)
	if conn != nil {
		_ = conn.Close()
	}
	require.Error(t, err)
	assert.True(t, errors.Is(err, ssrf.ErrDestinationBlocked), "udp precheck must return ErrDestinationBlocked, got %v", err)
}

func TestSyslogDial_DefaultDenyPrivateRanges(t *testing.T) {
	ctx := context.Background()
	for _, host := range []string{"10.0.0.1", "172.16.0.1", "192.168.1.1"} {
		sink, err := NewSyslogSink(SyslogConfig{Host: host, Port: 514, Protocol: "UDP"})
		require.NoError(t, err)
		conn, dialErr := sink.dial(ctx)
		if conn != nil {
			_ = conn.Close()
		}
		require.Error(t, dialErr, "host %s must be blocked by default", host)
		assert.True(t, errors.Is(dialErr, ssrf.ErrDestinationBlocked))
	}
}

func TestSyslogDial_MetadataBlockedEvenWithRuntimeSwitch(t *testing.T) {
	t.Setenv("RUNTIME_ALLOW_PRIVATE_TARGETS", "true")
	ctx := context.Background()

	udpSink, err := NewSyslogSink(SyslogConfig{Host: "169.254.169.254", Port: 514, Protocol: "UDP"})
	require.NoError(t, err)
	conn, err := udpSink.dial(ctx)
	if conn != nil {
		_ = conn.Close()
	}
	require.Error(t, err)
	assert.True(t, errors.Is(err, ssrf.ErrDestinationBlocked), "metadata must stay blocked for UDP even with switch")

	tcpSink, err := NewSyslogSink(SyslogConfig{Host: "169.254.169.254", Port: 514, Protocol: "TCP"})
	require.NoError(t, err)
	conn, err = tcpSink.dial(ctx)
	if conn != nil {
		_ = conn.Close()
	}
	require.Error(t, err)
	assert.Contains(t, err.Error(), "blocked", "metadata must stay blocked for TCP even with switch")
}

func TestSyslogDial_EnvAllowsLoopbackUDP(t *testing.T) {
	t.Setenv("RUNTIME_ALLOW_PRIVATE_TARGETS", "true")
	sink, err := NewSyslogSink(SyslogConfig{Host: "127.0.0.1", Port: 514, Protocol: "UDP"})
	require.NoError(t, err)
	// 已连接 UDP 套接字在无接收方时也能创建；这里只验证预检放行与拨号成功。
	conn, err := sink.dial(context.Background())
	require.NoError(t, err)
	require.NotNil(t, conn)
	_ = conn.Close()
}
