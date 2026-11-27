package messaging

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/providers"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// roundTripFunc is a custom RoundTripper for testing HTTP clients.
type roundTripFunc func(req *http.Request) *http.Response

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req), nil
}

func newTestClient(fn roundTripFunc) *http.Client {
	return &http.Client{Transport: fn}
}

func TestInfobipSmsSender_Send_Success(t *testing.T) {
	sender := NewInfobipSmsSender("https://api.infobip.com", "test-api-key", "TestSender")
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		assert.Equal(t, "POST", req.Method)
		assert.Equal(t, "application/json", req.Header.Get("Content-Type"))
		assert.Equal(t, "App test-api-key", req.Header.Get("Authorization"))
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}
	})

	err := sender.Send(context.Background(), "+1234567890", "123456")
	assert.NoError(t, err)
}

func TestInfobipSmsSender_Send_RateLimited(t *testing.T) {
	sender := NewInfobipSmsSender("https://api.infobip.com", "test-api-key", "TestSender")
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		return &http.Response{StatusCode: http.StatusTooManyRequests, Body: http.NoBody}
	})

	err := sender.Send(context.Background(), "+1234567890", "123456")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "rate limited")
}

func TestInfobipSmsSender_Send_APIError(t *testing.T) {
	sender := NewInfobipSmsSender("https://api.infobip.com", "test-api-key", "TestSender")
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		return &http.Response{StatusCode: http.StatusInternalServerError, Body: http.NoBody}
	})

	err := sender.Send(context.Background(), "+1234567890", "123456")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "API error")
}

func TestEmaySmsSender_Send_Success(t *testing.T) {
	sender := NewEmaySmsSender("https://api.emay.com/sms", "serial123", "password", "TestSign")
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		assert.Equal(t, "POST", req.Method)
		assert.Equal(t, "application/json", req.Header.Get("Content-Type"))
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}
	})

	err := sender.Send(context.Background(), "+1234567890", "123456")
	assert.NoError(t, err)
}

func TestEmaySmsSender_Send_APIError(t *testing.T) {
	sender := NewEmaySmsSender("https://api.emay.com/sms", "serial123", "password", "TestSign")
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		return &http.Response{StatusCode: http.StatusInternalServerError, Body: http.NoBody}
	})

	err := sender.Send(context.Background(), "+1234567890", "123456")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "API error")
}

func TestOsonSmsSender_Send_Success(t *testing.T) {
	sender := NewOsonSmsSender("https://api.oson.com/sms", "test-api-key", "TestSender")
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		assert.Equal(t, "POST", req.Method)
		assert.Equal(t, "application/json", req.Header.Get("Content-Type"))
		assert.Equal(t, "Bearer test-api-key", req.Header.Get("Authorization"))
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}
	})

	err := sender.Send(context.Background(), "+1234567890", "123456")
	assert.NoError(t, err)
}

func TestOsonSmsSender_Send_APIError(t *testing.T) {
	sender := NewOsonSmsSender("https://api.oson.com/sms", "test-api-key", "TestSender")
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		return &http.Response{StatusCode: http.StatusBadRequest, Body: http.NoBody}
	})

	err := sender.Send(context.Background(), "+1234567890", "123456")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "API error")
}

func TestBaiduSmsSender_Send_Success(t *testing.T) {
	sender := NewBaiduSmsSender("ak", "sk", "sign1", "tmpl1", "invoke1")
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		assert.Equal(t, "POST", req.Method)
		assert.Equal(t, "application/json", req.Header.Get("Content-Type"))
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"code":1000,"message":"success"}`))}
	})

	err := sender.Send(context.Background(), "+1234567890", "123456")
	assert.NoError(t, err)
}

func TestBaiduSmsSender_Send_APIError(t *testing.T) {
	sender := NewBaiduSmsSender("ak", "sk", "sign1", "tmpl1", "invoke1")
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		return &http.Response{StatusCode: http.StatusInternalServerError, Body: io.NopCloser(strings.NewReader(`{"code":1001,"message":"internal error"}`))}
	})

	err := sender.Send(context.Background(), "+1234567890", "123456")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unexpected status 500", "HTTP failures surface with the status code before business decoding")
}

func TestSubmailSmsSender_Send_Success(t *testing.T) {
	sender := NewSubmailSmsSender("app1", "key1", "sign1", "proj1")
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		assert.Equal(t, "POST", req.Method)
		assert.Equal(t, "application/json", req.Header.Get("Content-Type"))
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"status":"success","send_id":"abc123","fee":1}`))}
	})

	err := sender.Send(context.Background(), "+1234567890", "123456")
	assert.NoError(t, err)
}

func TestSubmailSmsSender_Send_APIError(t *testing.T) {
	sender := NewSubmailSmsSender("app1", "key1", "sign1", "proj1")
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"status":"error","code":"15555","msg":"wrong sms"}`))}
	})

	err := sender.Send(context.Background(), "+1234567890", "123456")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "API error")
}

func TestMailtrapSmsSender_Send_Success(t *testing.T) {
	sender := NewMailtrapSmsSender("test-api-key", "+15551234567")
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		assert.Equal(t, "POST", req.Method)
		assert.Equal(t, "application/json", req.Header.Get("Content-Type"))
		assert.Equal(t, "Bearer test-api-key", req.Header.Get("Authorization"))
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}
	})

	err := sender.Send(context.Background(), "+1234567890", "123456")
	assert.NoError(t, err)
}

func TestMailtrapSmsSender_Send_APIError(t *testing.T) {
	sender := NewMailtrapSmsSender("test-api-key", "+15551234567")
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		return &http.Response{StatusCode: http.StatusInternalServerError, Body: http.NoBody}
	})

	err := sender.Send(context.Background(), "+1234567890", "123456")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "API error")
}

func TestCustomHttpSmsSender_Send_Success(t *testing.T) {
	sender := NewCustomHttpSmsSender(
		"https://custom.api/sms",
		"POST",
		map[string]string{"X-Custom-Auth": "Bearer custom-token"},
		"",
	)
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		assert.Equal(t, "POST", req.Method)
		assert.Equal(t, "application/json", req.Header.Get("Content-Type"))
		assert.Equal(t, "Bearer custom-token", req.Header.Get("X-Custom-Auth"))
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}
	})

	err := sender.Send(context.Background(), "+1234567890", "123456")
	assert.NoError(t, err)
}

func TestCustomHttpSmsSender_Send_DefaultMethod(t *testing.T) {
	sender := NewCustomHttpSmsSender("https://custom.api/sms", "", nil, "")
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		assert.Equal(t, "POST", req.Method) // defaults to POST
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}
	})

	err := sender.Send(context.Background(), "+1234567890", "123456")
	assert.NoError(t, err)
}

func TestCustomHttpSmsSender_Send_APIError(t *testing.T) {
	sender := NewCustomHttpSmsSender("https://custom.api/sms", "POST", nil, "")
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		return &http.Response{StatusCode: http.StatusInternalServerError, Body: http.NoBody}
	})

	err := sender.Send(context.Background(), "+1234567890", "123456")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "API error")
}

func TestAmazonSNSSender_Send_WithSenderID(t *testing.T) {
	// Test the code path where SenderID is set (message attributes are added)
	sender := &AmazonSNSSender{
		AccessKeyID: "test-key",
		SecretKey:   "test-secret",
		Region:      "us-east-1",
		SenderID:    "TestSender",
		client:      nil, // Will return error for nil client
	}
	err := sender.Send(context.Background(), "+1234567890", "123456")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "client not initialized")
}

func TestUCloudSmsSender_Send_APIError(t *testing.T) {
	sender := NewUCloudSmsSender("pub", "priv", "proj", "sign", "tmpl")
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"RetCode":4001,"Message":"invalid public key"}`))}
	})

	err := sender.Send(context.Background(), "+1234567890", "123456")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "API error")
}

func TestCustomHttpSmsSender_SendUsesConfiguredBodyTemplate(t *testing.T) {
	sender := NewCustomHttpSmsSender("https://custom.invalid/sms", "POST", nil, `{"msisdn":"{{phone}}","message":"Code {{code}}","meta":{"phone":"{{phone}}"}}`)
	phone := "+1\"quoted\\line"
	code := "12\"3\\6"
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		var payload struct {
			MSISDN  string `json:"msisdn"`
			Message string `json:"message"`
			Meta    struct {
				Phone string `json:"phone"`
			} `json:"meta"`
		}
		require.NoError(t, json.Unmarshal(body, &payload))
		assert.Equal(t, phone, payload.MSISDN)
		assert.Equal(t, "Code "+code, payload.Message)
		assert.Equal(t, phone, payload.Meta.Phone)
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}
	})

	require.NoError(t, sender.Send(context.Background(), phone, code))
}

func TestProviderSenderBuilder_CustomHTTPSMSForwardsRequestConfiguration(t *testing.T) {
	sender, err := (ProviderSenderBuilder{}).BuildSmsSender(context.Background(), &domain.MessagingProviderConfig{
		Kind: "custom_http_sms",
		Values: map[string]string{
			"endpoint":    "https://custom.invalid/sms",
			"method":      "PUT",
			"contentType": "application/x-www-form-urlencoded",
			"customBody":  "msisdn={{phone}}&otp={{code}}",
		},
	})
	require.NoError(t, err)
	custom, ok := sender.(*CustomHttpSmsSender)
	require.True(t, ok)
	custom.client = newTestClient(func(req *http.Request) *http.Response {
		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "application/x-www-form-urlencoded", req.Header.Get("Content-Type"))
		assert.Equal(t, "msisdn=%2B1+23&otp=123456", string(body))
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}
	})

	require.NoError(t, sender.Send(context.Background(), "+1 23", "123456"))
}

func TestProviderSenderBuilder_CustomHTTPSMSFormDefaultEncodesPhoneAndCode(t *testing.T) {
	sender, err := (ProviderSenderBuilder{}).BuildSmsSender(context.Background(), &domain.MessagingProviderConfig{
		Kind: "custom_http_sms",
		Values: map[string]string{
			"endpoint":    "https://custom.invalid/sms",
			"contentType": "application/x-www-form-urlencoded",
		},
	})
	require.NoError(t, err)
	custom := sender.(*CustomHttpSmsSender)
	custom.client = newTestClient(func(req *http.Request) *http.Response {
		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "application/x-www-form-urlencoded", req.Header.Get("Content-Type"))
		assert.Equal(t, "code=123456&phone=%2B1234567890", string(body))
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}
	})

	require.NoError(t, sender.Send(context.Background(), "+1234567890", "123456"))
}

func TestCustomHttpSmsSender_JSONDefaultRemainsCompatible(t *testing.T) {
	sender := NewCustomHttpSmsSender("https://custom.invalid/sms", "", nil, "")
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		var payload map[string]string
		require.NoError(t, json.Unmarshal(body, &payload))
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "application/json", req.Header.Get("Content-Type"))
		assert.Equal(t, map[string]string{"phone": "+1234567890", "code": "123456"}, payload)
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}
	})

	require.NoError(t, sender.Send(context.Background(), "+1234567890", "123456"))
}

func TestCustomHttpSmsSender_RejectsInvalidConfigurationBeforeRequest(t *testing.T) {
	for _, tc := range []struct {
		name        string
		contentType string
		template    string
		phone       string
	}{
		{name: "invalid JSON", contentType: "application/json", template: `{"phone":"{{phone}}`},
		{name: "unknown placeholder", contentType: "application/json", template: `{"phone":"{{phone}}","otp":"{{otp}}"}`},
		{name: "placeholder outside JSON string", contentType: "application/json", template: `{"phone":{{phone}}}`, phone: "1234567890"},
		{name: "unmatched JSON placeholder closing delimiter", contentType: "application/json", template: `{"phone":"}}","code":"{{code}}"}`},
		{name: "non UTF-8 JSON charset", contentType: "application/json; charset=iso-8859-1", template: `{"phone":"{{phone}}","code":"{{code}}"}`},
		{name: "empty JSON charset", contentType: `application/json; charset=""`, template: `{"phone":"{{phone}}","code":"{{code}}"}`},
		{name: "unmatched form placeholder closing delimiter", contentType: "application/x-www-form-urlencoded", template: `phone={{phone}}&code={{code}}}}`},
		{name: "orphan form placeholder closing delimiter", contentType: "application/x-www-form-urlencoded", template: `phone={{phone}}&code={{code}}&literal=}}`},
		{name: "orphan form closing delimiter before placeholder", contentType: "application/x-www-form-urlencoded", template: `literal=}}&phone={{phone}}&code={{code}}`},
		{name: "malformed form placeholder", contentType: "application/x-www-form-urlencoded", template: `phone={{phone&code={{code}}`},
		{name: "unknown form placeholder", contentType: "application/x-www-form-urlencoded", template: `phone={{phone}}&otp={{otp}}`},
		{name: "unsupported content type", contentType: "text/plain", template: `{{phone}} {{code}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sender, err := (ProviderSenderBuilder{}).BuildSmsSender(context.Background(), &domain.MessagingProviderConfig{
				Kind: "custom_http_sms",
				Values: map[string]string{
					"endpoint":    "https://custom.invalid/sms",
					"contentType": tc.contentType,
					"customBody":  tc.template,
				},
			})
			require.NoError(t, err)
			custom := sender.(*CustomHttpSmsSender)
			called := false
			custom.client = newTestClient(func(req *http.Request) *http.Response {
				called = true
				return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}
			})

			phone := tc.phone
			if phone == "" {
				phone = "+1234567890"
			}
			err = sender.Send(context.Background(), phone, "123456")
			require.Error(t, err)
			appErr, ok := err.(*apperrors.Error)
			require.True(t, ok)
			assert.Equal(t, http.StatusBadRequest, appErr.HTTPStatus())
			assert.False(t, called, "invalid configuration must not issue an outbound request")
		})
	}
}

func TestCustomHttpSmsSender_RejectsConflictingContentTypeHeaderBeforeRequest(t *testing.T) {
	for _, contentType := range []string{
		"text/plain",
		"application/json; charset=iso-8859-1",
		"application/json; profile=synthetic",
	} {
		t.Run(contentType, func(t *testing.T) {
			sender := NewCustomHttpSmsSender(
				"https://custom.invalid/sms",
				http.MethodPost,
				map[string]string{"content-type": contentType},
				`{"phone":"{{phone}}","code":"{{code}}"}`,
			)
			called := false
			sender.client = newTestClient(func(req *http.Request) *http.Response {
				called = true
				return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}
			})

			err := sender.Send(context.Background(), "+1234567890", "123456")
			require.Error(t, err)
			assert.Contains(t, err.Error(), "Content-Type")
			assert.False(t, called)
		})
	}
}

func TestCustomHttpSmsSender_AcceptsEquivalentCharsetCaseBeforeRequest(t *testing.T) {
	sender := NewCustomHttpSmsSender(
		"https://custom.invalid/sms",
		http.MethodPost,
		map[string]string{"Content-Type": "application/json; charset=utf-8"},
		`{"phone":"{{phone}}","code":"{{code}}"}`,
	)
	sender.ContentType = "application/json; charset=UTF-8"
	called := false
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		called = true
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}
	})

	require.NoError(t, sender.Send(context.Background(), "+1234567890", "123456"))
	assert.True(t, called)
}

func TestCustomHttpSmsSender_RejectsUnsupportedMethodsBeforeRequest(t *testing.T) {
	for _, method := range []string{
		http.MethodDelete,
		http.MethodPatch,
		http.MethodHead,
		http.MethodOptions,
	} {
		t.Run(method, func(t *testing.T) {
			sender := NewCustomHttpSmsSender("https://custom.invalid/sms", method, nil, "")
			called := false
			sender.client = newTestClient(func(req *http.Request) *http.Response {
				called = true
				return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}
			})

			err := sender.Send(context.Background(), "+1234567890", "123456")
			require.Error(t, err)
			appErr, ok := err.(*apperrors.Error)
			require.True(t, ok)
			assert.Equal(t, http.StatusBadRequest, appErr.HTTPStatus())
			assert.Contains(t, err.Error(), method)
			assert.False(t, called)
		})
	}
}

func TestCustomHttpSmsSender_RejectsGETInsteadOfSendingIgnoredBody(t *testing.T) {
	sender := NewCustomHttpSmsSender("https://custom.invalid/sms?existing=1", http.MethodGet, nil, "")
	called := false
	sender.client = newTestClient(func(req *http.Request) *http.Response {
		called = true
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}
	})

	err := sender.Send(context.Background(), "+1234567890", "123456")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "GET")
	assert.False(t, called)
}
