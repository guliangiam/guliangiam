//go:build integration

package idempotency

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	domainidem "github.com/guliangiam/guliangiam/internal/domain/idempotency"
)

func TestRepository_ResponseBodyRoundTripPreservesBytes(t *testing.T) {
	dsn := os.Getenv("IDEMPOTENCY_TEST_DSN")
	if dsn == "" {
		t.Skip("IDEMPOTENCY_TEST_DSN not set — isolated PostgreSQL integration test skipped")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	const scope = "idempotency-response-bytes:/api/v1/orders:org:user"
	const key = "0193b29f-7c00-7000-8000-000000000100"
	if _, err := pool.Exec(ctx, `DELETE FROM guliangiam.idempotency_keys WHERE scope = $1 AND idempotency_key = $2`, scope, key); err != nil {
		t.Fatalf("clean fixture: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.idempotency_keys WHERE scope = $1 AND idempotency_key = $2`, scope, key)
	})

	for _, tc := range []struct {
		name        string
		body        string
		contentType string
	}{
		{name: "json whitespace", body: "{\n  \"id\": \"order-1\",\n  \"status\": \"created\"\n}\n", contentType: "application/json; charset=utf-8"},
		{name: "plain text", body: "created\n", contentType: "text/plain; charset=utf-8"},
		{name: "body larger than MySQL TEXT", body: strings.Repeat("x", 70*1024), contentType: "text/plain; charset=utf-8"},
		{name: "empty body", body: "", contentType: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := pool.Exec(ctx, `DELETE FROM guliangiam.idempotency_keys WHERE scope = $1 AND idempotency_key = $2`, scope, key); err != nil {
				t.Fatalf("reset fixture: %v", err)
			}
			repo := NewRepository(pool, nil)
			rec := &domainidem.Record{
				ID: "0193b29f-7c00-7000-8000-000000000101", Scope: scope, Key: key,
				RequestMethod: "POST", RequestPath: "/api/v1/orders", RequestHash: "request-hash",
			}
			acquired, ok, err := repo.TryAcquire(ctx, rec)
			if err != nil || !ok || acquired == nil {
				t.Fatalf("TryAcquire: record=%+v acquired=%v err=%v", acquired, ok, err)
			}
			if err := repo.Complete(ctx, rec.ID, domainidem.StatusSucceeded, 201, tc.body, tc.contentType); err != nil {
				t.Fatalf("Complete: %v", err)
			}
			stored, err := repo.GetByScopeAndKey(ctx, scope, key)
			if err != nil {
				t.Fatalf("GetByScopeAndKey: %v", err)
			}
			if stored.ResponseBody == nil {
				t.Fatal("response body must be stored as non-NULL text, including an empty body")
			}
			if *stored.ResponseBody != tc.body {
				t.Fatalf("response bytes changed:\n got: %q\nwant: %q", *stored.ResponseBody, tc.body)
			}
			if stored.ResponseStatus == nil || *stored.ResponseStatus != 201 {
				t.Fatalf("response status changed: got %v want 201", stored.ResponseStatus)
			}
			if tc.contentType == "" {
				if stored.ContentType != nil {
					t.Fatalf("empty content type must remain NULL, got %q", *stored.ContentType)
				}
			} else if stored.ContentType == nil || *stored.ContentType != tc.contentType {
				t.Fatalf("content type changed: got %v want %q", stored.ContentType, tc.contentType)
			}
		})
	}
}

func TestRepository_ResponseBodyRollbackRejectsNonJsonWithoutDataLoss(t *testing.T) {
	dsn := os.Getenv("IDEMPOTENCY_TEST_DSN")
	if dsn == "" {
		t.Skip("IDEMPOTENCY_TEST_DSN not set — isolated PostgreSQL integration test skipped")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	downSQL, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "db", "rollback", "V23__idempotency_keys.down.sql"))
	if err != nil {
		t.Fatalf("read rollback migration: %v", err)
	}
	const scope = "idempotency-rollback-guard:/api/v1/orders:org:user"
	const key = "0193b29f-7c00-7000-8000-000000000102"
	if _, err := pool.Exec(ctx, `DELETE FROM guliangiam.idempotency_keys WHERE scope = $1 AND idempotency_key = $2`, scope, key); err != nil {
		t.Fatalf("clean fixture: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.idempotency_keys WHERE scope = $1 AND idempotency_key = $2`, scope, key)
	})

	for _, body := range []string{"created\n", ""} {
		if _, err := pool.Exec(ctx, `DELETE FROM guliangiam.idempotency_keys WHERE scope = $1 AND idempotency_key = $2`, scope, key); err != nil {
			t.Fatalf("reset fixture: %v", err)
		}
		repo := NewRepository(pool, nil)
		rec := &domainidem.Record{
			ID: "0193b29f-7c00-7000-8000-000000000103", Scope: scope, Key: key,
			RequestMethod: "POST", RequestPath: "/api/v1/orders", RequestHash: "request-hash",
		}
		if _, ok, err := repo.TryAcquire(ctx, rec); err != nil || !ok {
			t.Fatalf("TryAcquire: acquired=%v err=%v", ok, err)
		}
		if err := repo.Complete(ctx, rec.ID, domainidem.StatusSucceeded, 201, body, "text/plain"); err != nil {
			t.Fatalf("Complete: %v", err)
		}

		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin rollback probe: %v", err)
		}
		_, rollbackErr := tx.Exec(ctx, string(downSQL))
		_ = tx.Rollback(ctx)
		if rollbackErr == nil || !strings.Contains(rollbackErr.Error(), "rollback blocked") {
			t.Fatalf("rollback must fail closed for body %q, got %v", body, rollbackErr)
		}

		stored, err := repo.GetByScopeAndKey(ctx, scope, key)
		if err != nil {
			t.Fatalf("GetByScopeAndKey after rejected rollback: %v", err)
		}
		if stored.ResponseBody == nil || *stored.ResponseBody != body {
			t.Fatalf("rejected rollback changed response bytes: got %v want %q", stored.ResponseBody, body)
		}
	}
}
