package messaging

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guliangiam/guliangiam/internal/platform/smtpclient"
)

func TestSMTPSenderImplicitTLS(t *testing.T) {
	httpServer := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	certificate := httpServer.TLS.Certificates[0]
	httpServer.Close()
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{certificate},
		MinVersion:   tls.VersionTLS12,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	originalDial := dialSMTPContext
	dialSMTPContext = func(ctx context.Context, host string, port int, _ *tls.Config) (*smtp.Client, error) {
		return smtpclient.DialImplicitTLSContext(ctx, host, port, &tls.Config{InsecureSkipVerify: true}) // #nosec G402 -- local test certificate
	}
	t.Cleanup(func() { dialSMTPContext = originalDial })

	serverResult := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			serverResult <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		protocol := textproto.NewConn(conn)
		if err := protocol.PrintfLine("220 localhost ESMTP"); err != nil {
			serverResult <- err
			return
		}
		authenticated := false
		mailFrom := false
		recipient := false
		for {
			line, err := protocol.ReadLine()
			if err != nil {
				serverResult <- err
				return
			}
			switch {
			case strings.HasPrefix(line, "EHLO"), strings.HasPrefix(line, "HELO"):
				if err := protocol.PrintfLine("250-localhost"); err != nil {
					serverResult <- err
					return
				}
				if err := protocol.PrintfLine("250 AUTH PLAIN"); err != nil {
					serverResult <- err
					return
				}
			case strings.HasPrefix(line, "AUTH PLAIN "):
				decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(line, "AUTH PLAIN "))
				if err != nil || string(decoded) != "\x00user\x00pass" {
					serverResult <- fmt.Errorf("unexpected SMTP authentication payload")
					return
				}
				authenticated = true
				if err := protocol.PrintfLine("235 authenticated"); err != nil {
					serverResult <- err
					return
				}
			case line == "MAIL FROM:<sender@example.com>":
				mailFrom = true
				if err := protocol.PrintfLine("250 sender accepted"); err != nil {
					serverResult <- err
					return
				}
			case line == "RCPT TO:<recipient@example.com>":
				recipient = true
				if err := protocol.PrintfLine("250 recipient accepted"); err != nil {
					serverResult <- err
					return
				}
			case line == "DATA":
				if !authenticated || !mailFrom || !recipient {
					serverResult <- fmt.Errorf("DATA arrived before AUTH/MAIL/RCPT")
					return
				}
				if err := protocol.PrintfLine("354 send message"); err != nil {
					serverResult <- err
					return
				}
				lines, err := protocol.ReadDotLines()
				if err != nil {
					serverResult <- err
					return
				}
				message := strings.Join(lines, "\n")
				if !strings.Contains(message, "Subject: verification") || !strings.Contains(message, "code-123") {
					serverResult <- fmt.Errorf("message content was not preserved")
					return
				}
				if err := protocol.PrintfLine("250 queued"); err != nil {
					serverResult <- err
					return
				}
			case line == "QUIT":
				if err := protocol.PrintfLine("221 bye"); err != nil {
					serverResult <- err
					return
				}
				serverResult <- nil
				return
			default:
				serverResult <- fmt.Errorf("unexpected SMTP command: %s", line)
				return
			}
		}
	}()

	host, rawPort, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil {
		t.Fatal(err)
	}
	sender := NewSMTPSender(host, port, "user", "pass", "sender@example.com")
	if err := sender.Send(context.Background(), "recipient@example.com", "verification", "code-123"); err != nil {
		t.Fatal(err)
	}
	if err := <-serverResult; err != nil {
		t.Fatal(err)
	}
}

// startGreetingSMTPListener 启动一个接受 TCP 连接并发送合法 220 问候的最小
// SMTP fixture，返回 host/port。
func startGreetingSMTPListener(t *testing.T) (host string, port int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		_, _ = conn.Write([]byte("220 localhost ESMTP ready\r\n"))
		buf := make([]byte, 512)
		for {
			if _, err := conn.Read(buf); err != nil {
				return
			}
		}
	}()
	rawHost, rawPort, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err = strconv.Atoi(rawPort)
	if err != nil {
		t.Fatal(err)
	}
	return rawHost, port
}

func TestDialRuntimeSMTPContext_DefaultDenyLoopback(t *testing.T) {
	// 默认严格策略：环回 SMTP 中继在拨号前的 SSRF 校验阶段即被拒，
	// 因此即使端口上存在真实服务也不会建立连接。
	_, err := dialRuntimeSMTPContext(context.Background(), "127.0.0.1", 2525, nil)
	if err == nil {
		t.Fatal("dial to loopback must be rejected by default")
	}
	if !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("err = %v, want SSRF blocked reason", err)
	}
}

func TestDialRuntimeSMTPContext_DefaultDenyMetadata(t *testing.T) {
	_, err := dialRuntimeSMTPContext(context.Background(), "169.254.169.254", 25, nil)
	if err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("metadata target must be blocked by default, got err=%v", err)
	}
}

func TestDialRuntimeSMTPContext_EnvAllowsLoopbackFixture(t *testing.T) {
	t.Setenv("RUNTIME_ALLOW_PRIVATE_TARGETS", "true")
	host, port := startGreetingSMTPListener(t)
	client, err := dialRuntimeSMTPContext(context.Background(), host, port, nil)
	if err != nil {
		t.Fatalf("loopback SMTP fixture must be reachable with runtime switch: %v", err)
	}
	_ = client.Close()
}

func TestDialRuntimeSMTPContext_EnvStillBlocksMetadata(t *testing.T) {
	t.Setenv("RUNTIME_ALLOW_PRIVATE_TARGETS", "true")
	_, err := dialRuntimeSMTPContext(context.Background(), "169.254.169.254", 25, nil)
	if err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("metadata must stay blocked even with runtime switch, got err=%v", err)
	}
}
