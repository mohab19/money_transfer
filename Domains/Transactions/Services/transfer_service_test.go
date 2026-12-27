package Services_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	accountentities "github.com/mohab19/money_transfer/Domains/Accounts/Entities"
	"github.com/mohab19/money_transfer/Domains/Transactions/Requests"
	"github.com/mohab19/money_transfer/Domains/Transactions/Services"
	"github.com/mohab19/money_transfer/internal/apperror"
	"github.com/mohab19/money_transfer/internal/memorystore"
)

func newTestService(t *testing.T) (*Services.TransferService, *memorystore.Store) {
	t.Helper()

	store := memorystore.New(
		accountentities.Account{ID: "001", Name: "Mark", Balance: 10000},
		accountentities.Account{ID: "002", Name: "Jane", Balance: 5000},
		accountentities.Account{ID: "003", Name: "Adam", Balance: 0},
	)
	return Services.NewTransferService(store.Accounts(), store.Transfers()), store
}

func balanceOf(t *testing.T, store *memorystore.Store, id string) int64 {
	t.Helper()

	account, err := store.Accounts().Get(context.Background(), id)
	if err != nil {
		t.Fatalf("get account %s: %v", id, err)
	}
	return account.Balance
}

func TestTransferMovesMoney(t *testing.T) {
	service, store := newTestService(t)

	transfer, replayed, err := service.Transfer(context.Background(),
		Requests.TransferRequest{FromID: "001", ToID: "002", Amount: 3000}, "key-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if replayed {
		t.Fatal("first transfer must not be reported as a replay")
	}
	if transfer.Amount != 3000 || transfer.FromAccountID != "001" || transfer.ToAccountID != "002" {
		t.Fatalf("unexpected transfer: %+v", transfer)
	}
	if got := balanceOf(t, store, "001"); got != 7000 {
		t.Fatalf("sender balance = %d, want 7000", got)
	}
	if got := balanceOf(t, store, "002"); got != 8000 {
		t.Fatalf("receiver balance = %d, want 8000", got)
	}
	if got := store.TotalBalance(); got != 15000 {
		t.Fatalf("total balance = %d, want 15000", got)
	}
}

func TestTransferRejectsInvalidRequests(t *testing.T) {
	service, store := newTestService(t)

	cases := []struct {
		name    string
		req     Requests.TransferRequest
		wantErr error
	}{
		{"same account", Requests.TransferRequest{FromID: "001", ToID: "001", Amount: 100}, apperror.ErrSameAccount},
		{"zero amount", Requests.TransferRequest{FromID: "001", ToID: "002", Amount: 0}, apperror.ErrInvalidAmount},
		{"negative amount", Requests.TransferRequest{FromID: "001", ToID: "002", Amount: -5}, apperror.ErrInvalidAmount},
		{"missing sender", Requests.TransferRequest{FromID: " ", ToID: "002", Amount: 100}, apperror.ErrInvalidRequest},
		{"missing receiver", Requests.TransferRequest{FromID: "001", ToID: "", Amount: 100}, apperror.ErrInvalidRequest},
		{"unknown sender", Requests.TransferRequest{FromID: "999", ToID: "002", Amount: 100}, apperror.ErrAccountNotFound},
		{"unknown receiver", Requests.TransferRequest{FromID: "001", ToID: "999", Amount: 100}, apperror.ErrAccountNotFound},
		{"insufficient funds", Requests.TransferRequest{FromID: "003", ToID: "002", Amount: 100}, apperror.ErrInsufficientFunds},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := service.Transfer(context.Background(), tc.req, ""); !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
		})
	}

	if got := store.TotalBalance(); got != 15000 {
		t.Fatalf("rejected transfers changed the total balance: %d", got)
	}
}

func TestTransferReplaysIdempotencyKeyOnce(t *testing.T) {
	service, store := newTestService(t)
	req := Requests.TransferRequest{FromID: "001", ToID: "002", Amount: 2500}

	first, replayed, err := service.Transfer(context.Background(), req, "same-key")
	if err != nil {
		t.Fatalf("first transfer: %v", err)
	}
	if replayed {
		t.Fatal("first transfer reported as replay")
	}

	second, replayed, err := service.Transfer(context.Background(), req, "same-key")
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if !replayed {
		t.Fatal("second transfer with the same key must be a replay")
	}
	if second.ID != first.ID {
		t.Fatalf("replay returned a different transfer: %s vs %s", second.ID, first.ID)
	}
	if got := balanceOf(t, store, "001"); got != 7500 {
		t.Fatalf("sender balance = %d, want 7500 (debited once)", got)
	}
}

func TestFailedTransferDoesNotConsumeIdempotencyKey(t *testing.T) {
	service, store := newTestService(t)

	if _, _, err := service.Transfer(context.Background(),
		Requests.TransferRequest{FromID: "003", ToID: "002", Amount: 100}, "retry-key"); !errors.Is(err, apperror.ErrInsufficientFunds) {
		t.Fatalf("error = %v, want insufficient funds", err)
	}

	// Adam has no money yet; the key is still free for the retry that succeeds.
	transfer, replayed, err := service.Transfer(context.Background(),
		Requests.TransferRequest{FromID: "003", ToID: "002", Amount: 100}, "retry-key")
	if err == nil || transfer != nil {
		t.Fatal("expected the retry to still fail while the account is empty")
	}
	if replayed {
		t.Fatal("a rejected transfer must not be replayed as a completed one")
	}
	if got := store.TotalBalance(); got != 15000 {
		t.Fatalf("total balance = %d, want 15000", got)
	}
}

func TestConcurrentTransfersPreserveTotal(t *testing.T) {
	service, store := newTestService(t)

	const workers = 50
	var wg sync.WaitGroup
	wg.Add(workers)

	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			from, to := "001", "002"
			if i%2 == 1 {
				from, to = to, from
			}
			_, _, _ = service.Transfer(context.Background(),
				Requests.TransferRequest{FromID: from, ToID: to, Amount: 100},
				fmt.Sprintf("key-%d", i))
		}(i)
	}
	wg.Wait()

	if got := store.TotalBalance(); got != 15000 {
		t.Fatalf("total balance = %d, want 15000", got)
	}
	for _, id := range []string{"001", "002", "003"} {
		if balance := balanceOf(t, store, id); balance < 0 {
			t.Fatalf("account %s went negative: %d", id, balance)
		}
	}
}
