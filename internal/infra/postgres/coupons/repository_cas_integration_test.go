//go:build integration

package coupons

import (
	"context"
	"sync"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/coupons"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/testutil"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/require"
)

func TestCouponUpdate_ConcurrentStaleWriterGets412(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx := context.Background()
	tc := testutil.SetupPostgres(ctx, t)
	defer tc.Cleanup(ctx)
	pool := tc.ConnectPool(ctx, t)
	defer pool.Close()

	if err := testutil.TruncateAllAndSeedOrganization(ctx, pool); err != nil {
		t.Fatalf("truncate and seed organization: %v", err)
	}
	repo := NewRepository(pool)
	now := time.Now().UTC()
	initial := &domain.Coupon{
		ID: "01900000-0000-7000-8000-000000000402", OrganizationID: testutil.TestOrganizationID,
		Name: "cas-coupon", DisplayName: "initial", Code: "CAS-COUPON",
		DiscountType: "percentage", Discount: 10, State: "active",
		Products: []string{}, Users: []string{},
		CreatedAt: now, UpdatedAt: now, Revision: 1,
	}
	require.NoError(t, repo.Create(ctx, initial))

	const writers = 2
	start := make(chan struct{})
	results := make(chan error, writers)
	var wg sync.WaitGroup
	for i, name := range []string{"writer-a", "writer-b"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			candidate := *initial
			candidate.DisplayName = name
			candidate.UpdatedAt = now.Add(time.Duration(i+1) * time.Second)
			candidate.Revision = 2
			results <- repo.Update(ctx, &candidate)
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	var successes, conflicts int
	for err := range results {
		if err == nil {
			successes++
			continue
		}
		var appErr *apperrors.Error
		require.ErrorAs(t, err, &appErr)
		require.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
		require.Equal(t, 412, appErr.HTTPStatus())
		require.Equal(t, int64(2), appErr.Meta["revision"])
		conflicts++
	}
	require.Equal(t, 1, successes)
	require.Equal(t, 1, conflicts)

	current, err := repo.GetByIDForOrganization(ctx, initial.ID, initial.OrganizationID)
	require.NoError(t, err)
	require.Equal(t, int64(2), current.Revision)
	require.Contains(t, []string{"writer-a", "writer-b"}, current.DisplayName)
}
