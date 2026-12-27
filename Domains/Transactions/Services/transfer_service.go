// Package Services holds the business rules of the Transactions domain.
package Services

import (
	"context"
	"fmt"

	accountrepos "github.com/mohab19/money_transfer/Domains/Accounts/Repositories"
	"github.com/mohab19/money_transfer/Domains/Transactions/Entities"
	transferrepos "github.com/mohab19/money_transfer/Domains/Transactions/Repositories"
	"github.com/mohab19/money_transfer/Domains/Transactions/Requests"
	"github.com/mohab19/money_transfer/internal/apperror"
)

// MaxIdempotencyKeyLength bounds the header we echo into the database.
const MaxIdempotencyKeyLength = 128

// TransferService applies the transfer rules and delegates the atomic move to
// the repository.
type TransferService struct {
	accounts  accountrepos.AccountRepository
	transfers transferrepos.Repository
}

// NewTransferService wires the service to its repositories.
func NewTransferService(accounts accountrepos.AccountRepository, transfers transferrepos.Repository) *TransferService {
	return &TransferService{accounts: accounts, transfers: transfers}
}

// Transfer validates the request and moves the money.
//
// It returns the stored transfer and whether this call replayed an earlier one
// with the same idempotency key.
func (s *TransferService) Transfer(ctx context.Context, req Requests.TransferRequest, idempotencyKey string) (*Entities.Transaction, bool, error) {
	if err := req.Validate(); err != nil {
		return nil, false, err
	}
	if len(idempotencyKey) > MaxIdempotencyKeyLength {
		return nil, false, fmt.Errorf("%w: Idempotency-Key must be at most %d characters", apperror.ErrInvalidRequest, MaxIdempotencyKeyLength)
	}

	return s.transfers.Execute(ctx, transferrepos.Command{
		FromAccountID:  req.FromID,
		ToAccountID:    req.ToID,
		Amount:         req.Amount,
		IdempotencyKey: idempotencyKey,
	})
}

// GetTransfer returns one stored transfer.
func (s *TransferService) GetTransfer(ctx context.Context, id string) (*Entities.Transaction, error) {
	return s.transfers.Get(ctx, id)
}
