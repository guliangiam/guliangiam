package payment

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCheckoutGateway_RejectsPrivateBaseURL(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"hp_1","status":"Authorized"}`))
	}))
	defer server.Close()

	gateway := NewCheckoutGateway("sk_test_key", "whsec_key", true)
	gateway.BaseURL = server.URL

	_, err := gateway.CreatePayment(context.Background(), "order-1", 12.34, "USD", "Test order", "", "")
	if err == nil {
		t.Fatalf("CreatePayment() succeeded, want private target to be rejected")
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("private target received %d requests, want 0", got)
	}
}

type checkoutRoundTripFunc func(*http.Request) (*http.Response, error)

func (f checkoutRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestCheckoutRejectsOversizedProviderResponse(t *testing.T) {
	body := `{"id":"hp_1","status":"Authorized"}` + strings.Repeat(" ", 1<<20)
	gateway := NewCheckoutGateway("sk_test_key", "whsec_key", false)
	gateway.HTTPClient = &http.Client{Transport: checkoutRoundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	})}

	_, err := gateway.QueryPayment(context.Background(), "hp_1")
	if err == nil {
		t.Fatalf("QueryPayment() succeeded, want oversized response to be rejected")
	}
	if !strings.Contains(err.Error(), "checkout") || !strings.Contains(err.Error(), "response") {
		t.Fatalf("error = %q, want checkout response-size rejection", err)
	}
	if len(err.Error()) >= 512 {
		t.Fatalf("error message length %d, want <512 so upstream body is not leaked", len(err.Error()))
	}
}
