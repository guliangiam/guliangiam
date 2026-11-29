package middleware

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guliangiam/guliangiam/internal/domain/idempotency"
)

// memoryIdempotencyRepo is a scope-keyed in-memory Repository used to prove
// cross-user isolation and terminal-state capture without a database.
type memoryIdempotencyRepo struct {
	mu           sync.Mutex
	rows         map[string]*idempotency.Record // scope|key → record
	completeErr  error                          // ctx.Err() observed at Complete call time
	completeSeen bool
	completeID   string
	completeSt   idempotency.Status
	completes    int
}

func newMemoryIdempotencyRepo() *memoryIdempotencyRepo {
	return &memoryIdempotencyRepo{rows: map[string]*idempotency.Record{}}
}

func cloneIdempotencyRecord(rec *idempotency.Record) *idempotency.Record {
	if rec == nil {
		return nil
	}
	cloned := *rec
	return &cloned
}

func (m *memoryIdempotencyRepo) GetByScopeAndKey(_ context.Context, scope, key string) (*idempotency.Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return cloneIdempotencyRecord(m.rows[scope+"|"+key]), nil
}

func (m *memoryIdempotencyRepo) TryAcquire(_ context.Context, rec *idempotency.Record) (*idempotency.Record, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := rec.Scope + "|" + rec.Key
	if existing, ok := m.rows[k]; ok {
		return cloneIdempotencyRecord(existing), false, nil
	}
	stored := *rec
	stored.ID = fmt.Sprintf("rec-%d", len(m.rows)+1)
	stored.Status = idempotency.StatusInProgress
	rec.ID = stored.ID // mirror the real repo: TryAcquire stamps the caller's record
	m.rows[k] = &stored
	return cloneIdempotencyRecord(&stored), true, nil
}

func (m *memoryIdempotencyRepo) Complete(ctx context.Context, id string, status idempotency.Status, respStatus int, respBody, respContentType string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.completes++
	m.completeSeen = true
	m.completeErr = ctx.Err()
	m.completeID = id
	m.completeSt = status
	for _, row := range m.rows {
		if row.ID == id {
			row.Status = status
			row.ResponseStatus = &respStatus
			row.ResponseBody = &respBody
			if respContentType != "" {
				ct := respContentType
				row.ContentType = &ct
			} else {
				row.ContentType = nil
			}
		}
	}
	return ctx.Err()
}

// TestIdempotencyMiddleware_CrossUserSameKeyExecutesIndependently pins
// BE-E-01: user B reusing user A's Idempotency-Key on the same path must
// execute fresh, never replay A's stored response body.
func TestIdempotencyMiddleware_CrossUserSameKeyExecutesIndependently(t *testing.T) {
	repo := newMemoryIdempotencyRepo()
	var executions []string
	handler := IdempotencyMiddleware(repo, func(ctx context.Context) (string, string) {
		return "acme", ctx.Value(userKey{}).(string)
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := r.Context().Value(userKey{}).(string)
		executions = append(executions, user)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("created-for-" + user))
	}))

	serve := func(user string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", strings.NewReader(`{"sku":"x"}`))
		req = req.WithContext(context.WithValue(req.Context(), userKey{}, user))
		req.Header.Set(IdempotencyKeyHeader, "0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e01")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	recA := serve("user-a")
	recB := serve("user-b")

	if len(executions) != 2 || executions[0] != "user-a" || executions[1] != "user-b" {
		t.Fatalf("executions = %v, want both users to execute independently", executions)
	}
	if recB.Header().Get(IdempotencyReplayedHeader) != "" {
		t.Fatal("user B was served a replayed response")
	}
	if recB.Body.String() != "created-for-user-b" {
		t.Fatalf("user B body = %q, want its own response", recB.Body.String())
	}
	// Same user repeating the key still replays (idempotency preserved).
	recA2 := serve("user-a")
	if recA2.Header().Get(IdempotencyReplayedHeader) != "true" || recA2.Body.String() != "created-for-user-a" {
		t.Fatalf("same-user replay broken: replayed=%q body=%q",
			recA2.Header().Get(IdempotencyReplayedHeader), recA2.Body.String())
	}
	_ = recA
}

type userKey struct{}

// TestIdempotencyMiddleware_OversizedBodyPassesThroughIntact pins the fail-closed
// replacement for BE-E-05: a keyed body over 1 MiB is rejected, never executed
// without a record, and the stream remains readable and intact.
func TestIdempotencyMiddleware_OversizedBodyPassesThroughIntact(t *testing.T) {
	repo := newMemoryIdempotencyRepo()
	payload := bytes.Repeat([]byte("a"), (1<<20)+4096)
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) { return "acme", "u" })(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			t.Fatal("oversized keyed request must not execute")
		}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/users/upload-csv", bytes.NewReader(payload))
	req.Header.Set(IdempotencyKeyHeader, "0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e02")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status=%d want 413: %s", rec.Code, rec.Body.String())
	}
	got, err := io.ReadAll(req.Body)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("restored body length=%d want intact %d bytes, err=%v", len(got), len(payload), err)
	}
	if len(repo.rows) != 0 || repo.completes != 0 {
		t.Fatalf("oversized request must not be recorded, got %d rows / %d completes", len(repo.rows), repo.completes)
	}
}

// TestIdempotencyMiddleware_CompleteSurvivesClientDisconnect pins BE-E-06:
// Complete must run on a context detached from the cancelled request context
// so the record does not strand in in_progress after a client disconnect.
func TestIdempotencyMiddleware_CompleteSurvivesClientDisconnect(t *testing.T) {
	repo := newMemoryIdempotencyRepo()
	ctx, cancel := context.WithCancel(context.Background())
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) { return "acme", "u" })(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"ok":true}`))
			cancel() // client disconnects mid-request
		}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", strings.NewReader(`{"sku":"x"}`)).WithContext(ctx)
	req.Header.Set(IdempotencyKeyHeader, "0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e03")
	handler.ServeHTTP(httptest.NewRecorder(), req)

	if repo.completes != 1 {
		t.Fatalf("Complete calls = %d, want 1 despite request cancellation", repo.completes)
	}
	if !repo.completeSeen || repo.completeErr != nil {
		t.Fatalf("Complete context cancelled at call time: %v", repo.completeErr)
	}
	if repo.completeSt != idempotency.StatusSucceeded {
		t.Fatalf("Complete status = %s, want succeeded", repo.completeSt)
	}
}

// TestIdempotencyMiddleware_FailedRecordRetryIsCaptured pins BE-E-12 (middleware
// side): a same-hash retry of a failed record re-executes AND records the new
// terminal state instead of passing through untracked.
func TestIdempotencyMiddleware_FailedRecordRetryIsCaptured(t *testing.T) {
	body := []byte(`{"sku":"x"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", bytes.NewReader(body))
	repo := &stubIdempotencyRepository{
		existing: &idempotency.Record{
			ID:          "rec-failed-1",
			Status:      idempotency.StatusFailed,
			RequestHash: requestFingerprint(req, body),
		},
		acquired: false,
	}
	var executed bool
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) { return "acme", "u" })(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			executed = true
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		}))

	req.Header.Set(IdempotencyKeyHeader, "0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e04")
	handler.ServeHTTP(httptest.NewRecorder(), req)

	if !executed {
		t.Fatal("failed-record retry did not execute")
	}
	if !repo.completed {
		t.Fatal("failed-record retry outcome was not captured via Complete")
	}
	if repo.lastRecord == nil || repo.lastRecord.ID != "rec-failed-1" {
		t.Fatalf("Complete must target the existing failed row, got %+v", repo.lastRecord)
	}
}

// TestIdempotencyMiddleware_ContentTypeCapturedAndReplayed pins BE-E-12③:
// the response Content-Type set by the handler must be stored at Complete
// time and restored on replay, so JSON replays keep their Content-Type header.
func TestIdempotencyMiddleware_ContentTypeCapturedAndReplayed(t *testing.T) {
	repo := newMemoryIdempotencyRepo()
	var executions int
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) { return "acme", "u" })(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			executions++
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"ok":true}`))
		}))

	serve := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", strings.NewReader(`{"sku":"x"}`))
		req.Header.Set(IdempotencyKeyHeader, "0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e05")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	first := serve()
	if got := first.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("first response Content-Type = %q, want application/json", got)
	}
	replay := serve()
	if executions != 1 {
		t.Fatalf("executions = %d, want 1 (second request must replay)", executions)
	}
	if replay.Header().Get(IdempotencyReplayedHeader) != "true" {
		t.Fatal("second request was not replayed")
	}
	if got := replay.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("replayed Content-Type = %q, want stored application/json", got)
	}
	if replay.Code != http.StatusCreated || replay.Body.String() != `{"ok":true}` {
		t.Fatalf("replay status/body = %d/%q, want 201/{\"ok\":true}", replay.Code, replay.Body.String())
	}
}

// TestIdempotencyMiddleware_ContentTypeNullFallsBack pins BE-E-12③ compatibility:
// rows without a stored Content-Type (legacy NULL rows, or handlers that never
// set the header) replay without an explicit Content-Type — the pre-fix behavior.
func TestIdempotencyMiddleware_ContentTypeNullFallsBack(t *testing.T) {
	body := []byte(`{"sku":"x"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", bytes.NewReader(body))
	repo := newMemoryIdempotencyRepo()
	// Legacy succeeded row: response captured before content_type existed.
	repo.rows["orders:/api/v1/orders:acme:u|0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e06"] = &idempotency.Record{
		ID:             "rec-legacy",
		Scope:          "orders:/api/v1/orders:acme:u",
		Key:            "0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e06",
		RequestHash:    requestFingerprint(req, body),
		Status:         idempotency.StatusSucceeded,
		ResponseStatus: func() *int { s := http.StatusOK; return &s }(),
		ResponseBody:   func() *string { s := `{"ok":true}`; return &s }(),
		ContentType:    nil,
	}
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) { return "acme", "u" })(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("legacy succeeded row must replay, not execute")
		}))

	req.Header.Set(IdempotencyKeyHeader, "0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e06")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Header().Get(IdempotencyReplayedHeader) != "true" {
		t.Fatal("legacy row was not replayed")
	}
	if got := rec.Header().Get("Content-Type"); got != "" {
		t.Fatalf("NULL content_type replay set explicit Content-Type %q, want none", got)
	}
	if rec.Body.String() != `{"ok":true}` {
		t.Fatalf("legacy replay body = %q, want stored body", rec.Body.String())
	}
}

// TestIdempotencyMiddleware_UnsetContentTypeStoredNull: when the handler never
// sets Content-Type, Complete must store an empty value (→ NULL), not a sniffed
// guess, so replay keeps the default behavior.
const contractIdempotencyKey = "0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e99"

func contractRequest(method, key string, body []byte) *http.Request {
	req := httptest.NewRequest(method, "/api/v1/orders", bytes.NewReader(body))
	if key != "" {
		req.Header.Set(IdempotencyKeyHeader, key)
	}
	return req
}

func TestIdempotencyContract_WriteMethodsAndRequiredKey(t *testing.T) {
	for _, tc := range []struct {
		method string
		key    string
		status int
	}{
		{http.MethodPost, "", http.StatusPreconditionRequired},
		{http.MethodPatch, "", http.StatusPreconditionRequired},
		{http.MethodPut, "", http.StatusNoContent},
		{http.MethodDelete, "", http.StatusNoContent},
		{http.MethodPost, contractIdempotencyKey, http.StatusNoContent},
		{http.MethodPatch, contractIdempotencyKey, http.StatusNoContent},
		{http.MethodPut, contractIdempotencyKey, http.StatusNoContent},
		{http.MethodDelete, contractIdempotencyKey, http.StatusNoContent},
	} {
		t.Run(tc.method+"/"+tc.key, func(t *testing.T) {
			repo := newMemoryIdempotencyRepo()
			var calls int
			handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) {
				return "org-uuid", "user-uuid"
			})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if got, err := io.ReadAll(r.Body); err != nil || string(got) != `{"x":1}` {
					t.Errorf("downstream body = %q, err=%v", got, err)
				}
				w.WriteHeader(http.StatusNoContent)
			}))
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, contractRequest(tc.method, tc.key, []byte(`{"x":1}`)))
			if rec.Code != tc.status {
				t.Fatalf("status=%d body=%s want=%d", rec.Code, rec.Body.String(), tc.status)
			}
			wantCalls := 1
			if tc.status == http.StatusPreconditionRequired {
				wantCalls = 0
			}
			if calls != wantCalls {
				t.Fatalf("handler calls=%d want=%d", calls, wantCalls)
			}
			if tc.key != "" && len(repo.rows) != 1 {
				t.Fatalf("keyed write rows=%d want=1", len(repo.rows))
			}
		})
	}
}

func TestIdempotencyContract_RejectsInvalidKeys(t *testing.T) {
	for _, key := range []string{
		"not-a-key",
		"0193a7e2-7a3b-400c-9f2a-1b9c0a4d7e99",
		"0193a7e2-7a3b-709f-0f2a-1b9c0a4d7e99",
		contractIdempotencyKey + strings.Repeat("x", 255),
		"01ARZ3NDEKTSV4RRFFQ69G5F",
		"81ARZ3NDEKTSV4RRFFQ69G5FA8",
		"01ARZ3NDEKTSV4RRFFQ69G5FII",
	} {
		t.Run(key, func(t *testing.T) {
			repo := newMemoryIdempotencyRepo()
			handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) {
				return "org", "user"
			})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				t.Fatal("invalid key reached business handler")
			}))
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, contractRequest(http.MethodPost, key, []byte(`{}`)))
			if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "unprocessable_entity") {
				t.Fatalf("status/body=%d/%s want 422 unprocessable_entity", rec.Code, rec.Body.String())
			}
			if len(repo.rows) != 0 {
				t.Fatal("invalid key was persisted")
			}
		})
	}
}

func TestIdempotencyContract_AcceptsCanonicalULID(t *testing.T) {
	repo := newMemoryIdempotencyRepo()
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) {
		return "org", "user"
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, contractRequest(http.MethodPost, "01ARZ3NDEKTSV4RRFFQ69G5FAV", []byte(`{}`)))
	if rec.Code != http.StatusNoContent || len(repo.rows) != 1 {
		t.Fatalf("status/rows=%d/%d want 204/1: %s", rec.Code, len(repo.rows), rec.Body.String())
	}
}

func TestIdempotencyContract_InProgressIsConflict(t *testing.T) {
	body := []byte(`{"x":1}`)
	key := "01ARZ3NDEKTSV4RRFFQ69G5FAV"
	repo := &stubIdempotencyRepository{existing: &idempotency.Record{
		Status: idempotency.StatusInProgress, RequestHash: requestFingerprint(contractRequest(http.MethodPost, key, body), body),
	}}
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) {
		return "org", "user"
	})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("in-progress request executed") }))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, contractRequest(http.MethodPost, key, body))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"code":"conflict"`) {
		t.Fatalf("status/body=%d/%s want 409 conflict", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") != "2" {
		t.Fatalf("Retry-After=%q want 2", rec.Header().Get("Retry-After"))
	}
}

type failingIdempotencyRepo struct {
	memoryIdempotencyRepo
	err error
}

func (r *failingIdempotencyRepo) TryAcquire(_ context.Context, rec *idempotency.Record) (*idempotency.Record, bool, error) {
	return nil, false, r.err
}

func TestIdempotencyContract_AcquireFailureIsClosed(t *testing.T) {
	repo := &failingIdempotencyRepo{err: errors.New("secret database failure")}
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) {
		return "org", "user"
	})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("acquire failure reached business handler") }))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, contractRequest(http.MethodPost, contractIdempotencyKey, []byte(`{}`)))
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), `"code":"internal"`) {
		t.Fatalf("status/body=%d/%s want 500 internal", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "secret database failure") {
		t.Fatal("internal failure leaked to response")
	}
}

func TestIdempotencyContract_MissingAcquireRecordIsClosed(t *testing.T) {
	repo := &failingIdempotencyRepo{}
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) {
		return "org", "user"
	})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("missing acquire record reached business handler") }))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, contractRequest(http.MethodPost, contractIdempotencyKey, []byte(`{}`)))
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), `"code":"internal"`) {
		t.Fatalf("status/body=%d/%s want 500 internal", rec.Code, rec.Body.String())
	}
}

func TestIdempotencyContract_OversizedKeyedBodyRejectedIntact(t *testing.T) {
	repo := newMemoryIdempotencyRepo()
	payload := bytes.Repeat([]byte("a"), (1<<20)+4096)
	var got []byte
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) {
		return "org", "user"
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var err error
		got, err = io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("body read: %v", err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	rec := httptest.NewRecorder()
	req := contractRequest(http.MethodPost, contractIdempotencyKey, payload)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), "request_entity_too_large") {
		t.Fatalf("status/body=%d/%s want 413", rec.Code, rec.Body.String())
	}
	got, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatalf("restored body read: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("oversized body was damaged: got=%d want=%d", len(got), len(payload))
	}
	if len(repo.rows) != 0 || repo.completes != 0 {
		t.Fatal("oversized body was persisted")
	}
}

func TestIdempotencyContract_ConcurrentSameKeyConflictsThenReplays(t *testing.T) {
	repo := newMemoryIdempotencyRepo()
	started := make(chan struct{})
	release := make(chan struct{})
	var executions atomic.Int32
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) {
		return "org", "user"
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		executions.Add(1)
		close(started)
		<-release
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	first := httptest.NewRecorder()
	go func() {
		handler.ServeHTTP(first, contractRequest(http.MethodPost, contractIdempotencyKey, []byte(`{"x":1}`)))
	}()
	<-started
	second := httptest.NewRecorder()
	handler.ServeHTTP(second, contractRequest(http.MethodPost, contractIdempotencyKey, []byte(`{"x":1}`)))
	if second.Code != http.StatusConflict || second.Header().Get("Retry-After") != "2" {
		t.Fatalf("concurrent response=%d retry=%q, want 409/2", second.Code, second.Header().Get("Retry-After"))
	}
	close(release)
	// Wait for the first request's detached Complete before issuing a replay.
	deadline := time.Now().Add(2 * time.Second)
	for {
		repo.mu.Lock()
		done := false
		for _, row := range repo.rows {
			done = row.Status == idempotency.StatusSucceeded
		}
		repo.mu.Unlock()
		if done {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("first request did not complete")
		}
		time.Sleep(time.Millisecond)
	}
	replay := httptest.NewRecorder()
	handler.ServeHTTP(replay, contractRequest(http.MethodPost, contractIdempotencyKey, []byte(`{"x":1}`)))
	if executions.Load() != 1 || replay.Code != http.StatusCreated || replay.Body.String() != `{"ok":true}` ||
		replay.Header().Get("Content-Type") != "application/json" || replay.Header().Get(IdempotencyReplayedHeader) != "true" {
		t.Fatalf("executions/status/body/headers=%d/%d/%q/%v/%q", executions.Load(), replay.Code, replay.Body.String(), replay.Header(), replay.Header().Get(IdempotencyReplayedHeader))
	}
}

func TestIdempotencyContract_BootstrapBodyWallMapsTo413(t *testing.T) {
	repo := newMemoryIdempotencyRepo()
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) {
		return "org", "user"
	})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("oversized request executed") }))
	req := contractRequest(http.MethodPost, contractIdempotencyKey, bytes.Repeat([]byte("a"), (1<<20)+1))
	req.Body = http.MaxBytesReader(httptest.NewRecorder(), req.Body, 1<<20)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status/body=%d/%s want 413 from body-wall error", rec.Code, rec.Body.String())
	}
}

func TestIdempotencyContract_ScopeUsesOrganizationIDAndResource(t *testing.T) {
	repo := newMemoryIdempotencyRepo()
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) {
		return "01900000-0000-7000-8000-000000000001", "01900000-0000-7000-8000-000000000002"
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, contractRequest(http.MethodPost, contractIdempotencyKey, []byte(`{}`)))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d: %s", rec.Code, rec.Body.String())
	}
	want := "orders:/api/v1/orders:01900000-0000-7000-8000-000000000001:01900000-0000-7000-8000-000000000002"
	if len(repo.rows) != 1 {
		t.Fatalf("rows=%d want 1", len(repo.rows))
	}
	for stored := range repo.rows {
		if stored != want+"|"+contractIdempotencyKey {
			t.Fatalf("stored scope/key=%q want %q", stored, want+"|"+contractIdempotencyKey)
		}
		if repo.rows[stored].OrganizationID == nil || *repo.rows[stored].OrganizationID != "01900000-0000-7000-8000-000000000001" {
			t.Fatal("trusted organization ID not stamped on record")
		}
	}
}

func TestIdempotencyContract_UnsetContentTypeMatchesReplay(t *testing.T) {
	repo := newMemoryIdempotencyRepo()
	var executions int
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) { return "acme", "u" })(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			executions++
			_, _ = w.Write([]byte("plain-body"))
		}))
	request := func() *http.Request {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", strings.NewReader(`{"sku":"x"}`))
		req.Header.Set(IdempotencyKeyHeader, "0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e07")
		return req
	}

	first := httptest.NewRecorder()
	handler.ServeHTTP(first, request())
	replay := httptest.NewRecorder()
	handler.ServeHTTP(replay, request())

	if executions != 1 || replay.Header().Get(IdempotencyReplayedHeader) != "true" {
		t.Fatalf("executions/replayed = %d/%q, want 1/true", executions, replay.Header().Get(IdempotencyReplayedHeader))
	}
	if first.Header().Get("Content-Type") != replay.Header().Get("Content-Type") {
		t.Fatalf("Content-Type first/replay = %q/%q, want identical", first.Header().Get("Content-Type"), replay.Header().Get("Content-Type"))
	}
	if repo.completes != 1 {
		t.Fatalf("Complete calls = %d, want 1", repo.completes)
	}
	for _, row := range repo.rows {
		if row.ContentType == nil || *row.ContentType != first.Header().Get("Content-Type") {
			t.Fatalf("stored ContentType = %v, want effective first-response value %q", row.ContentType, first.Header().Get("Content-Type"))
		}
	}
}
