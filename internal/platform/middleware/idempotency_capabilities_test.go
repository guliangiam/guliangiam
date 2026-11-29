package middleware

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guliangiam/guliangiam/internal/domain/idempotency"
)

type idempotencyCapabilityWriter struct {
	*httptest.ResponseRecorder
	flushed   bool
	hijacked  bool
	pushed    bool
	readBytes int
}

func (w *idempotencyCapabilityWriter) Flush() {
	w.flushed = true
}

func (w *idempotencyCapabilityWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	w.hijacked = true
	client, server := net.Pipe()
	return client, bufio.NewReadWriter(bufio.NewReader(server), bufio.NewWriter(server)), nil
}

func (w *idempotencyCapabilityWriter) Push(string, *http.PushOptions) error {
	w.pushed = true
	return nil
}

func (w *idempotencyCapabilityWriter) ReadFrom(r io.Reader) (int64, error) {
	n, err := io.Copy(w.ResponseRecorder, r)
	w.readBytes += int(n)
	return n, err
}

func TestIdempotencyMiddleware_PreservesCapabilitiesAndCapturesStream(t *testing.T) {
	repo := newMemoryIdempotencyRepo()
	underlying := &idempotencyCapabilityWriter{ResponseRecorder: httptest.NewRecorder()}
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) {
		return "acme", "user-1"
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, ok := w.(http.Flusher); !ok {
			t.Error("wrapped writer does not implement http.Flusher")
		}
		if _, ok := w.(http.Hijacker); !ok {
			t.Error("wrapped writer does not implement http.Hijacker")
		}
		if _, ok := w.(http.Pusher); !ok {
			t.Error("wrapped writer does not implement http.Pusher")
		}
		if _, ok := w.(io.ReaderFrom); !ok {
			t.Error("wrapped writer does not implement io.ReaderFrom")
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Errorf("Flush() error = %v", err)
		}
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			return
		}
		conn, _, err := hijacker.Hijack()
		if err != nil {
			t.Errorf("Hijack() error = %v", err)
		} else {
			_ = conn.Close()
		}
		pusher, ok := w.(http.Pusher)
		if !ok {
			return
		}
		if err := pusher.Push("/asset", nil); err != nil {
			t.Errorf("Push() error = %v", err)
		}
		if _, err := io.Copy(w, struct{ io.Reader }{strings.NewReader("stream")}); err != nil {
			t.Errorf("ReadFrom path error = %v", err)
		}
	}))

	newRequest := func() *http.Request {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/stream", strings.NewReader(`{"action":"stream"}`))
		req.Header.Set(IdempotencyKeyHeader, "0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e02")
		return req
	}

	handler.ServeHTTP(underlying, newRequest())
	first := underlying.ResponseRecorder
	if !underlying.flushed || !underlying.hijacked || !underlying.pushed {
		t.Fatalf("capabilities not forwarded: flushed=%v hijacked=%v pushed=%v", underlying.flushed, underlying.hijacked, underlying.pushed)
	}
	if !bytes.Equal(first.Body.Bytes(), []byte("stream")) {
		t.Fatalf("ReadFrom body = %q, want stream", first.Body.String())
	}

	repo.mu.Lock()
	row := repo.rows["stream:/api/v1/stream:acme:user-1|0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e02"]
	repo.mu.Unlock()
	if row == nil || row.Status != idempotency.StatusSucceeded {
		t.Fatalf("idempotency row = %#v, want succeeded", row)
	}
	if row.ResponseStatus == nil || *row.ResponseStatus != http.StatusOK {
		t.Fatalf("captured status = %v, want 200", row.ResponseStatus)
	}
	if row.ResponseBody == nil || *row.ResponseBody != "stream" {
		t.Fatalf("captured body = %v, want stream", row.ResponseBody)
	}
	if row.ContentType == nil || *row.ContentType != "application/octet-stream" {
		t.Fatalf("captured content type = %v, want application/octet-stream", row.ContentType)
	}

	replayed := httptest.NewRecorder()
	handler.ServeHTTP(replayed, newRequest())
	if replayed.Header().Get(IdempotencyReplayedHeader) != "true" || replayed.Body.String() != "stream" {
		t.Fatalf("replay header = %q, body = %q", replayed.Header().Get(IdempotencyReplayedHeader), replayed.Body.String())
	}
	if got := replayed.Header().Get("Content-Type"); got != "application/octet-stream" {
		t.Fatalf("replayed content type = %q, want application/octet-stream", got)
	}
}
