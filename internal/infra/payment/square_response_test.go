package payment

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type squareRoundTripFunc func(*http.Request) (*http.Response, error)

func (f squareRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestSquareRejectsOversizedProviderResponse(t *testing.T) {
	body := `{"order":{"id":"o_1","status":"COMPLETED"}}` + strings.Repeat(" ", 1<<20)
	gateway := NewSquareGateway("synthetic-token", "loc-1", "synthetic-webhook-key", "", false)
	gateway.HTTPClient = &http.Client{Transport: squareRoundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	})}

	status, err := gateway.QueryPayment(context.Background(), "o_1")
	require.Error(t, err)
	assert.Nil(t, status)
	assert.Contains(t, err.Error(), "square")
	assert.Contains(t, err.Error(), "response")
	assert.Less(t, len(err.Error()), 512)
}
