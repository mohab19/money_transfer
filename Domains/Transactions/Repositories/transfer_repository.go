// Package Repositories holds the persistence side of the Transactions domain.
package Repositories

import (
	"context"

	"github.com/mohab19/money_transfer/Domains/Transactions/Entities"
)

// Command is one request to move money. An empty IdempotencyKey means the
// caller opted out of retry protection.
type Command struct {
	FromAccountID  string
	ToAccountID    string
	Amount         int64
	IdempotencyKey string
}

// Repository executes transfers atomically.
//
// Execute returns the stored transfer and whether it was a replay of an earlier
// request that used the same idempotency key. A replay must never debit twice.
type Repository interface {
	Execute(ctx context.Context, cmd Command) (transfer *Entities.Transaction, replayed bool, err error)
	Get(ctx context.Context, id string) (*Entities.Transaction, error)
}
