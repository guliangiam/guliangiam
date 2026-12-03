package payment

import (
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"net/url"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
)

func alipayTestKey(t *testing.T) (*rsa.PrivateKey, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatalf("marshal public key: %v", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	return key, string(pemBytes)
}

func signAlipayNotify(t *testing.T, key *rsa.PrivateKey, values url.Values) string {
	t.Helper()
	signData := buildAlipaySignData(values)
	hashed := sha256.Sum256([]byte(signData))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, hashed[:])
	if err != nil {
		t.Fatalf("sign alipay notify: %v", err)
	}
	return base64.StdEncoding.EncodeToString(sig)
}

func TestAlipayGateway_VerifyCallbackRawBody(t *testing.T) {
	key, pubPEM := alipayTestKey(t)
	gateway := &AlipayGateway{PublicKey: pubPEM}

	values := url.Values{}
	values.Set("out_trade_no", "order-123")
	values.Set("trade_no", "2026120300001")
	values.Set("trade_status", "TRADE_SUCCESS")
	values.Set("total_amount", "88.88")
	values.Set("currency", "CNY")
	values.Set("notify_id", "notify-abc")
	values.Set("sign_type", "RSA2")
	values.Set("sign", signAlipayNotify(t, key, values))

	event, err := gateway.VerifyCallback(context.Background(), domain.CallbackRequest{
		Channel: "alipay",
		Payload: []byte(values.Encode()),
	})
	if err != nil {
		t.Fatalf("verify alipay callback: %v", err)
	}
	if event.OutTradeNo != "order-123" {
		t.Fatalf("outTradeNo = %q", event.OutTradeNo)
	}
	if event.EventKey != "notify-abc" {
		t.Fatalf("eventKey = %q", event.EventKey)
	}
	if event.State != domain.AttemptStateSucceeded {
		t.Fatalf("state = %q, want succeeded", event.State)
	}
	if event.Amount == nil || *event.Amount != 88.88 {
		t.Fatalf("amount = %v, want 88.88", event.Amount)
	}
}

func TestAlipayGateway_VerifyCallbackRejectsTamperedBody(t *testing.T) {
	key, pubPEM := alipayTestKey(t)
	gateway := &AlipayGateway{PublicKey: pubPEM}

	values := url.Values{}
	values.Set("out_trade_no", "order-123")
	values.Set("trade_status", "TRADE_SUCCESS")
	values.Set("total_amount", "0.01")
	values.Set("sign_type", "RSA2")
	values.Set("sign", signAlipayNotify(t, key, values))
	values.Set("total_amount", "1000.00")

	if _, err := gateway.VerifyCallback(context.Background(), domain.CallbackRequest{
		Channel: "alipay",
		Payload: []byte(values.Encode()),
	}); err == nil {
		t.Fatal("tampered alipay body must be rejected")
	}
}

func stripeSigHeader(secret string, body []byte, now time.Time) string {
	ts := now.Unix()
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(fmt.Sprintf("%d.%s", ts, body)))
	return fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))
}

func TestStripeGateway_VerifyCallbackHMAC(t *testing.T) {
	secret := "whsec_test"
	gateway := &StripeGateway{WebhookSecret: secret}
	body := []byte(`{"id":"evt_1","type":"checkout.session.completed","data":{"object":{"metadata":{"out_trade_no":"order-9"},"amount_total":1999,"currency":"USD","payment_status":"paid"}}}`)

	event, err := gateway.VerifyCallback(context.Background(), domain.CallbackRequest{
		Channel: "stripe",
		Payload: body,
		Headers: map[string][]string{
			"Stripe-Signature": {stripeSigHeader(secret, body, time.Now())},
		},
	})
	if err != nil {
		t.Fatalf("verify stripe callback: %v", err)
	}
	if event.EventKey != "evt_1" || event.OutTradeNo != "order-9" {
		t.Fatalf("event = %+v", event)
	}
	if event.State != domain.AttemptStateSucceeded {
		t.Fatalf("state = %q, want succeeded", event.State)
	}
	if event.Amount == nil || *event.Amount != 19.99 {
		t.Fatalf("amount = %v, want 19.99", event.Amount)
	}
}

func TestStripeGateway_VerifyCallbackRejectsBadSignature(t *testing.T) {
	gateway := &StripeGateway{WebhookSecret: "whsec_test"}
	body := []byte(`{"id":"evt_1"}`)
	if _, err := gateway.VerifyCallback(context.Background(), domain.CallbackRequest{
		Channel: "stripe",
		Payload: body,
		Headers: map[string][]string{
			"Stripe-Signature": {stripeSigHeader("whsec_other", body, time.Now())},
		},
	}); err == nil {
		t.Fatal("stripe callback with wrong secret must be rejected")
	}
}

func TestWeChatGateway_VerifyCallbackFailsClosedWithoutMaterial(t *testing.T) {
	gateway := &WeChatPayGateway{}
	if _, err := gateway.VerifyCallback(context.Background(), domain.CallbackRequest{
		Channel: "wechat_pay",
		Payload: []byte(`{"id":"x"}`),
	}); err == nil {
		t.Fatal("wechat callback without APIv3 key/certs must be rejected")
	}
}

func TestChannelAdapter_ParseCallbackDispatchesRawVerifier(t *testing.T) {
	key, pubPEM := alipayTestKey(t)
	values := url.Values{}
	values.Set("out_trade_no", "order-dispatch")
	values.Set("trade_status", "TRADE_SUCCESS")
	values.Set("total_amount", "1.00")
	values.Set("notify_id", "n-1")
	values.Set("sign_type", "RSA2")
	values.Set("sign", signAlipayNotify(t, key, values))

	adapter := NewChannelAdapter(channelAlipay, &AlipayGateway{PublicKey: pubPEM})
	event, err := adapter.ParseCallback(context.Background(), domain.CallbackRequest{
		Channel: channelAlipay,
		Payload: []byte(values.Encode()),
	})
	if err != nil {
		t.Fatalf("adapter parse callback: %v", err)
	}
	if event.OutTradeNo != "order-dispatch" {
		t.Fatalf("outTradeNo = %q", event.OutTradeNo)
	}
}
