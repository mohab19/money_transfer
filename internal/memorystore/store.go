// Package memorystore is an in-memory implementation of the account and
// transfer repositories.
//
// It exists so the service and HTTP layers can be tested without a database,
// and so the API can run before Postgres is up. It mirrors the Postgres
// semantics exactly: one mutex makes each transfer atomic, and only a
// successful transfer consumes an idempotency key.
package memorystore

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	accountentities "github.com/mohab19/money_transfer/Domains/Accounts/Entities"
	transferentities "github.com/mohab19/money_transfer/Domains/Transactions/Entities"
	transferrepos "github.com/mohab19/money_transfer/Domains/Transactions/Repositories"
	"github.com/mohab19/money_transfer/internal/apperror"
)

// Store holds accounts and transfers in memory.
type Store struct {
	mu        sync.Mutex
	accounts  map[string]*accountentities.Account
	transfers map[string]*transferentities.Transaction
	byKey     map[string]*transferentities.Transaction
}

// New returns a store seeded with the given accounts.
func New(seed ...accountentities.Account) *Store {
	store := &Store{
		accounts:  make(map[string]*accountentities.Account, len(seed)),
		transfers: make(map[string]*transferentities.Transaction),
		byKey:     make(map[string]*transferentities.Transaction),
	}
	now := time.Now().UTC()
	for _, account := range seed {
		copied := account
		if copied.CreatedAt.IsZero() {
			copied.CreatedAt = now
		}
		store.accounts[copied.ID] = &copied
	}
	return store
}

// Accounts returns the read-only account repository view of the store.
func (s *Store) Accounts() AccountsView { return AccountsView{store: s} }

// Transfers returns the transfer repository view of the store.
func (s *Store) Transfers() TransfersView { return TransfersView{store: s} }

// TotalBalance sums every balance, which tests use to prove a transfer moved
// money rather than created or destroyed it.
func (s *Store) TotalBalance() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()

	var total int64
	for _, account := range s.accounts {
		total += account.Balance
	}
	return total
}

// AccountsView implements Accounts.Repositories.AccountRepository.
type AccountsView struct{ store *Store }

// Get returns a copy of one account.
func (v AccountsView) Get(_ context.Context, id string) (*accountentities.Account, error) {
	v.store.mu.Lock()
	defer v.store.mu.Unlock()

	account, ok := v.store.accounts[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", apperror.ErrAccountNotFound, id)
	}
	copied := *account
	return &copied, nil
}

// List returns every account ordered by ID.
func (v AccountsView) List(_ context.Context) ([]accountentities.Account, error) {
	v.store.mu.Lock()
	defer v.store.mu.Unlock()

	out := make([]accountentities.Account, 0, len(v.store.accounts))
	for _, account := range v.store.accounts {
		out = append(out, *account)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// TransfersView implements Transactions.Repositories.Repository.
type TransfersView struct{ store *Store }

// Execute moves money atomically under the store mutex.
func (v TransfersView) Execute(_ context.Context, cmd transferrepos.Command) (*transferentities.Transaction, bool, error) {
	s := v.store
	s.mu.Lock()
	defer s.mu.Unlock()

	if cmd.IdempotencyKey != "" {
		if stored, ok := s.byKey[cmd.IdempotencyKey]; ok {
			copied := *stored
			return &copied, true, nil
		}
	}

	from, ok := s.accounts[cmd.FromAccountID]
	if !ok {
		return nil, false, fmt.Errorf("%w: %s", apperror.ErrAccountNotFound, cmd.FromAccountID)
	}
	to, ok := s.accounts[cmd.ToAccountID]
	if !ok {
		return nil, false, fmt.Errorf("%w: %s", apperror.ErrAccountNotFound, cmd.ToAccountID)
	}
	if from.Balance < cmd.Amount {
		return nil, false, fmt.Errorf("%w: balance %d, requested %d", apperror.ErrInsufficientFunds, from.Balance, cmd.Amount)
	}

	from.Balance -= cmd.Amount
	to.Balance += cmd.Amount

	transfer := &transferentities.Transaction{
		ID:             uuid.NewString(),
		IdempotencyKey: cmd.IdempotencyKey,
		FromAccountID:  cmd.FromAccountID,
		ToAccountID:    cmd.ToAccountID,
		Amount:         cmd.Amount,
		CreatedAt:      time.Now().UTC(),
	}
	s.transfers[transfer.ID] = transfer
	if cmd.IdempotencyKey != "" {
		s.byKey[cmd.IdempotencyKey] = transfer
	}

	copied := *transfer
	return &copied, false, nil
}

// Get returns one stored transfer.
func (v TransfersView) Get(_ context.Context, id string) (*transferentities.Transaction, error) {
	v.store.mu.Lock()
	defer v.store.mu.Unlock()

	transfer, ok := v.store.transfers[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", apperror.ErrTransferNotFound, id)
	}
	copied := *transfer
	return &copied, nil
}
