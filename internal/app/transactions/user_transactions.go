package transactions

import (
	"context"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	usersapp "github.com/guliangiam/guliangiam/internal/app/users"
	domaintransactions "github.com/guliangiam/guliangiam/internal/domain/transactions"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// UserTransactionLister implements users.TransactionLister so the IAM users
// package does not import the Commerce transaction domain. Wired at the
// composition root (internal/bootstrap/wire_domains.go).
type UserTransactionLister struct{}

// ListUserTransactions returns the page of transactions for a user inside the
// caller's transaction and tenant scope.
func (UserTransactionLister) ListUserTransactions(
	ctx context.Context, tx appuow.UnitOfWork, organizationID, userID string, page, pageSize int,
) ([]usersapp.UserTransactionItem, int64, error) {
	accessors, ok := tx.(interface {
		Transactions() domaintransactions.Repository
	})
	if !ok {
		return nil, 0, apperrors.NewInternal("unit of work does not expose transactions")
	}
	txns, total, err := accessors.Transactions().List(ctx, domaintransactions.ListQuery{
		Page:           page,
		PageSize:       pageSize,
		OrganizationID: organizationID,
		UserID:         userID,
	})
	if err != nil {
		return nil, 0, err
	}
	items := make([]usersapp.UserTransactionItem, 0, len(txns))
	for _, txn := range txns {
		items = append(items, usersapp.UserTransactionItem{
			ID:              txn.ID,
			TransactionType: txn.TransactionType,
			Amount:          txn.Amount,
			Currency:        txn.Currency,
			Status:          txn.Status,
			ProviderType:    txn.ProviderType,
			CreatedAt:       txn.CreatedAt.Format(time.RFC3339),
		})
	}
	return items, total, nil
}
