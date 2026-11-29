package payment

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestSquareGateway_RejectsPrivateBaseURL(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"checkout":{"page_url":"https://checkout.example.com/pay"},"order":{"id":"sq-order-1"}}`))
	}))
	defer server.Close()

	gateway := NewSquareGateway("test-token", "test-location", "test-webhook-key", "", true)
	gateway.BaseURL = server.URL

	result, err := gateway.CreatePayment(context.Background(), "order-1", 12.34, "USD", "Test order", "", "")
	if err == nil {
		t.Fatalf("CreatePayment() result = %#v, want private target to be rejected", result)
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("private target received %d requests, want 0", got)
	}
}
