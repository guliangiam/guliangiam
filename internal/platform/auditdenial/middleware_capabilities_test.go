package auditdenial

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type capabilityWriter struct {
	*httptest.ResponseRecorder
	flushed   bool
	hijacked  bool
	pushed    bool
	readBytes int
}

func (w *capabilityWriter) Flush() {
	w.flushed = true
}

func (w *capabilityWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	w.hijacked = true
	client, server := net.Pipe()
	t := bufio.NewReadWriter(bufio.NewReader(server), bufio.NewWriter(server))
	return client, t, nil
}

func (w *capabilityWriter) Push(string, *http.PushOptions) error {
	w.pushed = true
	return nil
}

func (w *capabilityWriter) ReadFrom(r io.Reader) (int64, error) {
	n, err := io.Copy(w.ResponseRecorder, r)
	w.readBytes += int(n)
	return n, err
}

func TestAuthorizationDenialMiddleware_PreservesResponseCapabilities(t *testing.T) {
	underlying := &capabilityWriter{ResponseRecorder: httptest.NewRecorder()}
	handler := AuthorizationDenialMiddleware(nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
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
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Errorf("Flush() error = %v", err)
		}
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			t.Error("wrapped writer does not implement http.Hijacker")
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
			t.Error("wrapped writer does not implement http.Pusher")
			return
		}
		if err := pusher.Push("/asset", nil); err != nil {
			t.Errorf("Push() error = %v", err)
		}
		if _, err := io.Copy(w, struct{ io.Reader }{strings.NewReader("stream")}); err != nil {
			t.Errorf("ReadFrom path error = %v", err)
		}
	}))

	handler.ServeHTTP(underlying, httptest.NewRequest(http.MethodGet, "/", nil))
	if !underlying.flushed || !underlying.hijacked || !underlying.pushed {
		t.Fatalf("capabilities not forwarded: flushed=%v hijacked=%v pushed=%v", underlying.flushed, underlying.hijacked, underlying.pushed)
	}
	if underlying.readBytes != len("stream") || underlying.Body.String() != "stream" {
		t.Fatalf("ReadFrom body = %q, underlying bytes = %d", underlying.Body.String(), underlying.readBytes)
	}
}

func TestStatusRecorder_WriteDefaultsToOK(t *testing.T) {
	recorder := httptest.NewRecorder()
	wrapped := &statusRecorder{ResponseWriter: recorder}
	_, _ = wrapped.Write([]byte("ok"))
	if wrapped.status != http.StatusOK {
		t.Fatalf("status = %d, want %d", wrapped.status, http.StatusOK)
	}
	if !bytes.Equal(recorder.Body.Bytes(), []byte("ok")) {
		t.Fatalf("body = %q, want ok", recorder.Body.String())
	}
}
