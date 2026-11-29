package middleware

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guliangiam/guliangiam/internal/domain/idempotency"
)

func TestIdempotencyMiddleware_InvalidStoredStatusReplaysAsOK(t *testing.T) {
	body := []byte(`{"action":"create"}`)
	key := "0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e11"
	req := contractRequest(http.MethodPost, key, body)
	repo := newMemoryIdempotencyRepo()
	invalidStatus := 0
	responseBody := `{"ok":true}`
	repo.rows["orders:/api/v1/orders:acme:u|"+key] = &idempotency.Record{
		ID:             "rec-invalid-status",
		Scope:          "orders:/api/v1/orders:acme:u",
		Key:            key,
		RequestHash:    requestFingerprint(req, body),
		Status:         idempotency.StatusSucceeded,
		ResponseStatus: &invalidStatus,
		ResponseBody:   &responseBody,
	}
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) {
		return "acme", "u"
	})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("succeeded row must replay, not execute")
	}))

	rec := httptest.NewRecorder()
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("replay panicked for invalid stored status: %v", recovered)
		}
	}()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != responseBody {
		t.Fatalf("replay status/body = %d/%q, want 200/%q", rec.Code, rec.Body.String(), responseBody)
	}
}

type partialIdempotencyWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (w *partialIdempotencyWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *partialIdempotencyWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}

func (w *partialIdempotencyWriter) Write(p []byte) (int, error) {
	if len(p) > 2 {
		p = p[:2]
	}
	n, _ := w.body.Write(p)
	return n, io.ErrClosedPipe
}

func (w *partialIdempotencyWriter) ReadFrom(src io.Reader) (int64, error) {
	raw, _ := io.ReadAll(src)
	if len(raw) > 2 {
		raw = raw[:2]
	}
	_, _ = w.body.Write(raw)
	return int64(len(raw)), io.ErrClosedPipe
}

func TestCaptureWriter_PartialWriteCapturesOnlyWrittenBytes(t *testing.T) {
	underlying := &partialIdempotencyWriter{}
	writer := &captureWriter{ResponseWriter: underlying}

	n, err := writer.Write([]byte("abcdef"))
	if n != 2 || err != io.ErrClosedPipe {
		t.Fatalf("Write returned %d/%v, want 2/%v", n, err, io.ErrClosedPipe)
	}
	if got := writer.body.String(); got != "ab" {
		t.Fatalf("captured body = %q, want only bytes accepted by the underlying writer", got)
	}
}

func TestCaptureWriter_ReadFromCapturesOnlyWrittenBytes(t *testing.T) {
	underlying := &partialIdempotencyWriter{}
	writer := &captureWriter{ResponseWriter: underlying}

	n, err := writer.ReadFrom(strings.NewReader("abcdef"))
	if n != 2 || err != io.ErrClosedPipe {
		t.Fatalf("ReadFrom returned %d/%v, want 2/%v", n, err, io.ErrClosedPipe)
	}
	if got := writer.body.String(); got != "ab" {
		t.Fatalf("captured body = %q, want only bytes accepted by the underlying writer", got)
	}
}

func TestIdempotencyMiddleware_OversizedResponseIsNotReplayed(t *testing.T) {
	repo := newMemoryIdempotencyRepo()
	var executions int
	response := bytes.Repeat([]byte("x"), (1<<20)+1)
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) {
		return "acme", "u"
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		executions++
		_, _ = w.Write(response)
	}))
	request := func() *http.Request {
		return contractRequest(http.MethodPost, "0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e12", []byte(`{"action":"create"}`))
	}

	first := httptest.NewRecorder()
	handler.ServeHTTP(first, request())
	if first.Code != http.StatusOK || first.Body.Len() != len(response) {
		t.Fatalf("first response status/length = %d/%d, want 200/%d", first.Code, first.Body.Len(), len(response))
	}
	if repo.completes != 0 {
		t.Fatalf("Complete calls = %d, want 0 for a response that cannot be replayed safely", repo.completes)
	}

	replay := httptest.NewRecorder()
	handler.ServeHTTP(replay, request())
	if replay.Code != http.StatusConflict || replay.Header().Get("Retry-After") != "2" {
		t.Fatalf("retry status/Retry-After = %d/%q, want 409/2", replay.Code, replay.Header().Get("Retry-After"))
	}
	if executions != 1 {
		t.Fatalf("executions = %d, want 1; an ambiguous oversized response must not execute twice", executions)
	}
}
