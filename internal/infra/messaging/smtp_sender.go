package messaging

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"time"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/smtpclient"
	"github.com/guliangiam/guliangiam/internal/platform/ssrf"
)

// runtimeSMTPDialTimeout 与 smtpclient 默认拨号超时保持一致。
const runtimeSMTPDialTimeout = 10 * time.Second

// dialRuntimeSMTPContext 是运行时 SMTP 实际投递的拨号入口（出站 SSRF 收敛
// S-03）。明文 TCP、465 隐式 TLS 与 587 STARTTLS 的底层 TCP 连接都先经过
// ssrf.SafeDialContext：解析后逐 IP 校验并直拨已固定 numeric IP（同时防
// DNS rebinding）。默认仅允许公网目标；显式 RUNTIME_ALLOW_PRIVATE_TARGETS=true
// 才套用 runtime.private_targets 注册网段，云元数据/链路本地始终阻断。
//
// 管理面「测试连接」使用独立的 ProviderNetworkPolicy（PROVIDER_ALLOW_PRIVATE_TARGETS
// 与审计）；本函数负责真实运行时发送，二者默认严格语义一致但开关与审计域不同。
func dialRuntimeSMTPContext(ctx context.Context, host string, port int, config *tls.Config) (*smtp.Client, error) {
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		return ssrf.SafeDialContext(ctx, network, address, runtimeSMTPDialTimeout, ssrf.AllowlistRuntimePrivateTargets())
	}
	return smtpclient.DialContextWithDialer(ctx, host, port, config, dial)
}

var dialSMTPContext = dialRuntimeSMTPContext

// SMTPSender sends emails via SMTP.
type SMTPSender struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
}

// NewSMTPSender creates a new SMTP email sender.
func NewSMTPSender(host string, port int, username, password, from string) *SMTPSender {
	return &SMTPSender{Host: host, Port: port, Username: username, Password: password, From: from}
}

func (s *SMTPSender) Send(ctx context.Context, to, subject, body string) error {
	client, err := dialSMTPContext(ctx, s.Host, s.Port, nil)
	if err != nil {
		return err
	}
	defer client.Close()

	if s.Username != "" || s.Password != "" {
		auth := smtp.PlainAuth("", s.Username, s.Password, s.Host)
		if err := client.Auth(auth); err != nil {
			return apperrors.WrapUnavailablef(err, "smtp: authenticate with %s", s.Host)
		}
	}
	if err := client.Mail(s.From); err != nil {
		return apperrors.WrapUnavailablef(err, "smtp: set sender")
	}
	if err := client.Rcpt(to); err != nil {
		return apperrors.WrapUnavailablef(err, "smtp: set recipient")
	}
	writer, err := client.Data()
	if err != nil {
		return apperrors.WrapUnavailablef(err, "smtp: start message data")
	}

	msg := strings.Join([]string{
		"From: " + s.From,
		"To: " + to,
		"Subject: " + subject,
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"",
		body,
	}, "\r\n")
	if _, err := fmt.Fprint(writer, msg); err != nil {
		_ = writer.Close()
		return apperrors.WrapUnavailablef(err, "smtp: write message data")
	}
	if err := writer.Close(); err != nil {
		return apperrors.WrapUnavailablef(err, "smtp: finish message data")
	}
	if err := client.Quit(); err != nil {
		return apperrors.WrapUnavailablef(err, "smtp: close session")
	}
	return nil
}
