package aigateway

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// lockedBuffer makes log writes from the worker goroutine safe for the
// eventual assertions running on the test goroutine. It mirrors the
// lockedBuffer helper used by the payments worker exit tests.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func newExitTestLogger(buf *lockedBuffer) *slog.Logger {
	return slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func TestHealthProbeWorker_Start_LogsNonCancelError(t *testing.T) {
	var buf lockedBuffer
	w := &HealthProbeWorker{
		Interval: time.Hour,
		logger:   newExitTestLogger(&buf),
		runFn:    func(context.Context) error { return errors.New("probe loop exploded") },
	}
	w.Start(context.Background())
	defer w.Stop()

	require.Eventually(t, func() bool {
		return strings.Contains(buf.String(), "stopped with error") &&
			strings.Contains(buf.String(), "probe loop exploded")
	}, 2*time.Second, 10*time.Millisecond)
}

func TestHealthProbeWorker_Start_ContextCancelIsNotAnError(t *testing.T) {
	var buf lockedBuffer
	w := &HealthProbeWorker{
		Interval: time.Hour,
		logger:   newExitTestLogger(&buf),
		runFn:    func(context.Context) error { return context.Canceled },
	}
	w.Start(context.Background())
	defer w.Stop()

	require.Eventually(t, func() bool {
		return strings.Contains(buf.String(), "loop exited")
	}, 2*time.Second, 10*time.Millisecond)
	require.NotContains(t, buf.String(), "stopped with error")
}
