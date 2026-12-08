package auth

import (
	"context"
	"errors"
	"testing"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
)

type postgresHistoryUOW struct {
	*historyUoW
	depth   int
	aborted bool
	users   userdomain.Repository
}

func (u *postgresHistoryUOW) Users() userdomain.Repository {
	if u.users != nil {
		return u.users
	}
	return u.historyUoW.Users()
}

func (u *postgresHistoryUOW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	if u.depth == 0 && u.aborted {
		return errors.New("commit unexpectedly resulted in rollback")
	}
	u.depth++
	defer func() { u.depth-- }()
	if u.depth == 1 {
		if err := fn(ctx, u); err != nil {
			return err
		}
		if u.aborted {
			return errors.New("commit unexpectedly resulted in rollback")
		}
		return nil
	}

	abortedAtSavepoint := u.aborted
	err := fn(ctx, u)
	if err != nil || u.aborted {
		u.aborted = abortedAtSavepoint
	}
	return err
}

type postgresHistoryRepo struct {
	*historyUserRepo
	uow *postgresHistoryUOW
}

func (r *postgresHistoryRepo) GetPasswordHistory(ctx context.Context, userID string, limit int) ([]userdomain.PasswordHistoryEntry, error) {
	entries, err := r.historyUserRepo.GetPasswordHistory(ctx, userID, limit)
	if err != nil {
		r.uow.aborted = true
	}
	return entries, err
}

func TestPasswordHistoryLookupFailureRecoversSavepointBeforeOuterCommit(t *testing.T) {
	service, history := newHistoryStack(5)
	uow := &postgresHistoryUOW{historyUoW: history}
	repo := &postgresHistoryRepo{historyUserRepo: history.users, uow: uow}
	uow.users = repo
	service.UOW = uow
	repo.historyUserRepo.failRead = errors.New("history store unavailable")

	before := counterValue(t, "password_history_fail_open_total")
	_, _, err := service.ChangePassword(context.Background(), ChangePasswordCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		OldPassword:      testPassword,
		NewPassword:      "Hist0ry!B2026Lp4$",
	})
	if err != nil {
		t.Fatalf("history query failure must be rolled back to a savepoint before outer commit: %v", err)
	}
	if delta := counterValue(t, "password_history_fail_open_total") - before; delta != 1 {
		t.Fatalf("password_history_fail_open_total delta = %v, want 1", delta)
	}
	if uow.aborted {
		t.Fatal("outer transaction remained aborted after history lookup failure")
	}
}
