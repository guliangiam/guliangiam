package payment

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"

	"github.com/stripe/stripe-go/v82/webhook"
	"github.com/wechatpay-apiv3/wechatpay-go/core"
	"github.com/wechatpay-apiv3/wechatpay-go/core/auth/verifiers"
	wechatnotify "github.com/wechatpay-apiv3/wechatpay-go/core/notify"
)

// RawCallbackVerifier is implemented by a gateway that can verify a raw
// body-only callback itself (Alipay form body, WeChat Pay V3 encrypted JSON,
// Stripe webhook). ChannelAdapter.ParseCallback dispatches to it so the
// callback pipeline never depends on transport-layer signature code.
type RawCallbackVerifier interface {
	VerifyCallback(ctx context.Context, req domain.CallbackRequest) (*domain.CallbackEvent, error)
}

var (
	_ RawCallbackVerifier = (*AlipayGateway)(nil)
	_ RawCallbackVerifier = (*WeChatPayGateway)(nil)
	_ RawCallbackVerifier = (*StripeGateway)(nil)
)

// VerifyCallback verifies an Alipay asynchronous notification. The parameters
// are parsed from the raw form-encoded body only; the request query string is
// never consulted.
func (g *AlipayGateway) VerifyCallback(_ context.Context, req domain.CallbackRequest) (*domain.CallbackEvent, error) {
	values, err := url.ParseQuery(string(req.Payload))
	if err != nil {
		return nil, apperrors.WrapInternalf(err, "parse alipay notify body")
	}
	sign := values.Get("sign")
	if sign == "" {
		return nil, apperrors.NewInvalidArgument("alipay notify missing sign")
	}
	ok, err := verifyRSA2(buildAlipaySignData(values), sign, g.PublicKey)
	if err != nil {
		return nil, apperrors.WrapInternalf(err, "verify alipay signature")
	}
	if !ok {
		return nil, apperrors.NewInvalidArgument("alipay signature mismatch")
	}

	amount := parseDecimalYuan(values.Get("total_amount"))
	return &domain.CallbackEvent{
		EventKey:       values.Get("notify_id"),
		OutTradeNo:     values.Get("out_trade_no"),
		ChannelOrderNo: values.Get("trade_no"),
		RawStatus:      values.Get("trade_status"),
		Amount:         amountPtr(amount),
		State:          alipayTradeState(values.Get("trade_status")),
		Raw: map[string]any{
			"trade_status": values.Get("trade_status"),
			"total_amount": values.Get("total_amount"),
			"currency":     values.Get("currency"),
		},
	}, nil
}

func alipayTradeState(status string) domain.AttemptState {
	switch status {
	case "TRADE_SUCCESS", "TRADE_FINISHED":
		return domain.AttemptStateSucceeded
	case "TRADE_CLOSED":
		return domain.AttemptStateFailed
	case "WAIT_BUYER_PAY":
		return domain.AttemptStatePending
	default:
		return domain.AttemptStateUnknown
	}
}

// buildAlipaySignData builds the RSA2 signing source: all non-empty request
// parameters except sign/sign_type, byte-sorted and joined as key=value with
// "&". Values are the already-decoded notification values (official rule).
func buildAlipaySignData(values url.Values) string {
	var keys []string
	for k := range values {
		if k == "sign" || k == "sign_type" {
			continue
		}
		if values.Get(k) == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var buf strings.Builder
	for i, k := range keys {
		if i > 0 {
			buf.WriteByte('&')
		}
		buf.WriteString(k)
		buf.WriteByte('=')
		buf.WriteString(values.Get(k))
	}
	return buf.String()
}

// verifyRSA2 verifies an RSA2 (SHA256withRSA/PKCS1v15) signature against an
// Alipay public key supplied either as PEM or raw base64 DER.
func verifyRSA2(signData, sign, publicKey string) (bool, error) {
	if publicKey == "" {
		return false, apperrors.NewNotFound("alipay public key is empty")
	}
	signBytes, err := base64.StdEncoding.DecodeString(sign)
	if err != nil {
		return false, apperrors.WrapInternalf(err, "base64 decode signature")
	}
	pubKey, err := parseAlipayPublicKey(publicKey)
	if err != nil {
		return false, apperrors.WrapInternalf(err, "parse public key")
	}
	hashed := sha256.Sum256([]byte(signData))
	if err := rsa.VerifyPKCS1v15(pubKey, crypto.SHA256, hashed[:], signBytes); err != nil {
		return false, nil
	}
	return true, nil
}

func parseAlipayPublicKey(keyStr string) (*rsa.PublicKey, error) {
	if block, _ := pem.Decode([]byte(keyStr)); block != nil {
		pub, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, apperrors.WrapInternalf(err, "parse PKIX public key from PEM")
		}
		rsaPub, ok := pub.(*rsa.PublicKey)
		if !ok {
			return nil, apperrors.NewInternalf("public key is not RSA, got %T", pub)
		}
		return rsaPub, nil
	}
	derBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(keyStr))
	if err != nil {
		return nil, apperrors.WrapInternalf(err, "base64 decode public key")
	}
	pub, err := x509.ParsePKIXPublicKey(derBytes)
	if err != nil {
		return nil, apperrors.WrapInternalf(err, "parse PKIX public key from DER")
	}
	rsaPub, ok := pub.(*rsa.PublicKey)
	if !ok {
		return nil, apperrors.NewInternalf("public key is not RSA, got %T", pub)
	}
	return rsaPub, nil
}

// wechatTransaction is the decrypted WeChat Pay V3 transaction notification.
type wechatTransaction struct {
	OutTradeNo    string `json:"out_trade_no"`
	TradeState    string `json:"trade_state"`
	TransactionID string `json:"transaction_id"`
	Amount        struct {
		Total    int64  `json:"total"`
		Currency string `json:"currency"`
	} `json:"amount"`
}

// VerifyCallback verifies and decrypts a WeChat Pay V3 notification using the
// official SDK: platform-certificate RSA verification (with the SDK's
// timestamp window) followed by AEAD_AES_256_GCM decryption.
func (g *WeChatPayGateway) VerifyCallback(ctx context.Context, req domain.CallbackRequest) (*domain.CallbackEvent, error) {
	if strings.TrimSpace(g.APIv3Key) == "" || len(g.PlatformCerts) == 0 {
		return nil, apperrors.NewUnavailable("wechat pay callback verification material not configured")
	}

	verifier := verifiers.NewSHA256WithRSAVerifier(core.NewCertificateMapWithList(g.PlatformCerts))
	handler, err := wechatnotify.NewRSANotifyHandler(g.APIv3Key, verifier)
	if err != nil {
		return nil, apperrors.WrapInternalf(err, "init wechat pay notify handler")
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, "/", bytes.NewReader(req.Payload))
	if err != nil {
		return nil, apperrors.WrapInternalf(err, "build wechat notify request")
	}
	for k, vs := range req.Headers {
		for _, v := range vs {
			httpReq.Header.Add(k, v)
		}
	}

	var tx wechatTransaction
	raw, err := handler.ParseNotifyRequest(ctx, httpReq, &tx)
	if err != nil {
		return nil, apperrors.NewInvalidArgumentf("wechat pay notification rejected: %v", err)
	}

	eventID := ""
	if raw != nil {
		eventID = raw.ID
	}
	currency := tx.Amount.Currency
	if currency == "" {
		currency = "CNY"
	}
	amount := float64(tx.Amount.Total) / 100.0
	return &domain.CallbackEvent{
		EventKey:       eventID,
		OutTradeNo:     tx.OutTradeNo,
		ChannelOrderNo: tx.TransactionID,
		RawStatus:      tx.TradeState,
		Amount:         amountPtr(amount),
		State:          wechatTradeState(tx.TradeState),
		Raw: map[string]any{
			"trade_state": tx.TradeState,
			"currency":    currency,
		},
	}, nil
}

func wechatTradeState(state string) domain.AttemptState {
	switch state {
	case gatewaySuccessUpper:
		return domain.AttemptStateSucceeded
	case "REFUND":
		return domain.AttemptStateFailed
	case "NOTPAY", "USERPAYING":
		return domain.AttemptStatePending
	case "CLOSED", "REVOKED", "PAYERROR":
		return domain.AttemptStateFailed
	default:
		return domain.AttemptStateUnknown
	}
}

// stripeCallbackEvent is the subset of a Stripe event needed to drive the
// payment state machine. It is decoded from the bytes webhook.ConstructEvent
// verified.
type stripeCallbackEvent struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Data struct {
		Object struct {
			Metadata          map[string]string `json:"metadata"`
			ClientReferenceID string            `json:"client_reference_id"`
			AmountTotal       *int64            `json:"amount_total"`
			AmountReceived    *int64            `json:"amount_received"`
			Amount            *int64            `json:"amount"`
			Currency          string            `json:"currency"`
			PaymentStatus     string            `json:"payment_status"`
			Status            string            `json:"status"`
		} `json:"object"`
	} `json:"data"`
}

// VerifyCallback verifies a Stripe webhook with the official SDK (HMAC over
// timestamp.payload plus the timestamp tolerance) and extracts the business
// fields from the verified bytes.
func (g *StripeGateway) VerifyCallback(_ context.Context, req domain.CallbackRequest) (*domain.CallbackEvent, error) {
	if strings.TrimSpace(g.WebhookSecret) == "" {
		return nil, apperrors.NewUnavailable("stripe callback verification material not configured")
	}
	sigHeader := headerValue(req.Headers, "Stripe-Signature")
	if sigHeader == "" {
		return nil, apperrors.NewInvalidArgument("stripe notify missing Stripe-Signature header")
	}
	event, err := webhook.ConstructEventWithOptions(req.Payload, sigHeader, g.WebhookSecret, webhook.ConstructEventOptions{
		IgnoreAPIVersionMismatch: true,
	})
	if err != nil {
		return nil, apperrors.NewInvalidArgumentf("stripe signature rejected: %v", err)
	}

	var payload stripeCallbackEvent
	if err := json.Unmarshal(req.Payload, &payload); err != nil {
		return nil, apperrors.WrapInternalf(err, "parse stripe notify payload")
	}
	obj := payload.Data.Object
	tradeNo := obj.Metadata[fieldOutTradeNo]
	if tradeNo == "" {
		tradeNo = obj.ClientReferenceID
	}

	var amountCents int64
	switch {
	case obj.AmountTotal != nil:
		amountCents = *obj.AmountTotal
	case obj.AmountReceived != nil:
		amountCents = *obj.AmountReceived
	case obj.Amount != nil:
		amountCents = *obj.Amount
	}
	amount := float64(amountCents) / 100.0
	return &domain.CallbackEvent{
		EventKey:   event.ID,
		OutTradeNo: tradeNo,
		RawStatus:  stripeTradeStatus(obj.PaymentStatus, obj.Status),
		Amount:     amountPtr(amount),
		State:      stripeAttemptState(obj.PaymentStatus, obj.Status),
		Raw: map[string]any{
			"type":     payload.Type,
			"currency": strings.ToLower(obj.Currency),
		},
	}, nil
}

func stripeTradeStatus(paymentStatus, status string) string {
	s := strings.ToLower(strings.TrimSpace(paymentStatus))
	if s == "" {
		s = strings.ToLower(strings.TrimSpace(status))
	}
	switch s {
	case "paid", "succeeded", "no_payment_required":
		return "PAID"
	case "unpaid", "pending", "processing", "requires_action", "requires_confirmation", "requires_payment_method":
		return "PENDING"
	case "canceled", "cancelled", "expired":
		return "CANCELED"
	case "refunded", "partially_refunded":
		return "REFUNDED"
	default:
		return ""
	}
}

func stripeAttemptState(paymentStatus, status string) domain.AttemptState {
	switch stripeTradeStatus(paymentStatus, status) {
	case "PAID":
		return domain.AttemptStateSucceeded
	case "PENDING":
		return domain.AttemptStatePending
	case "CANCELED":
		return domain.AttemptStateFailed
	default:
		return domain.AttemptStateUnknown
	}
}

func headerValue(headers map[string][]string, name string) string {
	if vs, ok := headers[name]; ok && len(vs) > 0 {
		return vs[0]
	}
	for k, vs := range headers {
		if strings.EqualFold(k, name) && len(vs) > 0 {
			return vs[0]
		}
	}
	return ""
}

func parseDecimalYuan(s string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0
	}
	return v
}

func amountPtr(v float64) *float64 { return &v }
