// Package Repositories holds the persistence side of the Accounts domain.
package Repositories

import (
	"context"

	"github.com/mohab19/money_transfer/Domains/Accounts/Entities"
)

// AccountRepository is the read side of the account store. Writes happen only
// through a transfer, which is why there is no Update or SetBalance here: a
// balance can never be edited directly, only moved atomically.
type AccountRepository interface {
	Get(ctx context.Context, id string) (*Entities.Account, error)
	List(ctx context.Context) ([]Entities.Account, error)
}
