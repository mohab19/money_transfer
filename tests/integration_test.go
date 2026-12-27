// Package tests holds the tests that need a real Postgres database.
//
// They are skipped unless TEST_DATABASE_URL points at a reachable database:
//
//	TEST_DATABASE_URL=postgres://postgres:postgres@localhost:5432/money_transfer?sslmode=disable go test ./tests -v
//
// `make test-integration` starts one with docker compose and sets the variable.
package tests

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"

	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	accountentities "github.com/mohab19/money_transfer/Domains/Accounts/Entities"
	accountrepos "github.com/mohab19/money_transfer/Domains/Accounts/Repositories"
	transferrepos "github.com/mohab19/money_transfer/Domains/Transactions/Repositories"
	"github.com/mohab19/money_transfer/Domains/Transactions/Requests"
	"github.com/mohab19/money_transfer/Domains/Transactions/Services"
	"github.com/mohab19/money_transfer/internal/apperror"
	"github.com/mohab19/money_transfer/internal/database"
	"github.com/mohab19/money_transfer/migrations"
)

const (
	seedMark = "001"
	seedJane = "002"
	seedAdam = "003"
)

// newStack connects to the test database, applies the migrations and resets the
// demo accounts so every test starts from the same balances.
func newStack(t *testing.T) (*pgxpool.Pool, *Services.TransferService) {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL (or run `make test-integration`) to run Postgres integration tests")
	}

	ctx := context.Background()
	pool, err := database.Connect(ctx, dsn, 8)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := database.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := pool.Exec(ctx, "TRUNCATE transfers, accounts"); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	_, err = pool.Exec(ctx,
		`INSERT INTO accounts (id, name, balance) VALUES ($1,'Mark',10000), ($2,'Jane',5000), ($3,'Adam',0)`,
		seedMark, seedJane, seedAdam)
	if err != nil {
		t.Fatalf("seed accounts: %v", err)
	}

	accounts := accountrepos.NewPostgresAccountRepository(pool)
	transfers := transferrepos.NewPostgresTransferRepository(pool)
	return pool, Services.NewTransferService(accounts, transfers)
}

func balanceOf(t *testing.T, pool *pgxpool.Pool, id string) int64 {
	t.Helper()

	var balance int64
	if err := pool.QueryRow(context.Background(), "SELECT balance FROM accounts WHERE id = $1", id).Scan(&balance); err != nil {
		t.Fatalf("balance of %s: %v", id, err)
	}
	return balance
}

func totalBalance(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()

	var total int64
	if err := pool.QueryRow(context.Background(), "SELECT COALESCE(SUM(balance),0) FROM accounts").Scan(&total); err != nil {
		t.Fatalf("total balance: %v", err)
	}
	return total
}

func TestIntegrationTransferMovesMoney(t *testing.T) {
	pool, service := newStack(t)

	transfer, replayed, err := service.Transfer(context.Background(),
		Requests.TransferRequest{FromID: seedMark, ToID: seedJane, Amount: 3000}, "integration-key-1")
	if err != nil {
		t.Fatalf("transfer: %v", err)
	}
	if replayed {
		t.Fatal("first transfer reported as a replay")
	}
	if transfer.ID == "" {
		t.Fatal("transfer has no id")
	}

	if got := balanceOf(t, pool, seedMark); got != 7000 {
		t.Fatalf("sender balance = %d, want 7000", got)
	}
	if got := balanceOf(t, pool, seedJane); got != 8000 {
		t.Fatalf("receiver balance = %d, want 8000", got)
	}

	stored, err := service.GetTransfer(context.Background(), transfer.ID)
	if err != nil {
		t.Fatalf("get transfer: %v", err)
	}
	if stored.Amount != 3000 || stored.FromAccountID != seedMark {
		t.Fatalf("stored transfer = %+v", stored)
	}
}

func TestIntegrationRetryDebitsOnce(t *testing.T) {
	pool, service := newStack(t)
	req := Requests.TransferRequest{FromID: seedMark, ToID: seedJane, Amount: 2500}

	first, _, err := service.Transfer(context.Background(), req, "retry-key")
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, replayed, err := service.Transfer(context.Background(), req, "retry-key")
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if !replayed || second.ID != first.ID {
		t.Fatalf("retry returned %+v (replayed=%v), want the stored transfer %s", second, replayed, first.ID)
	}
	if got := balanceOf(t, pool, seedMark); got != 7500 {
		t.Fatalf("sender balance = %d, want 7500 (debited once)", got)
	}
}

func TestIntegrationConcurrentSameKeyDebitsOnce(t *testing.T) {
	pool, service := newStack(t)
	req := Requests.TransferRequest{FromID: seedMark, ToID: seedJane, Amount: 1000}

	const workers = 12
	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		fresh     int
		replays   int
		otherErrs []error
	)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			_, replayed, err := service.Transfer(context.Background(), req, "race-key")
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err != nil:
				otherErrs = append(otherErrs, err)
			case replayed:
				replays++
			default:
				fresh++
			}
		}()
	}
	wg.Wait()

	if len(otherErrs) > 0 {
		t.Fatalf("unexpected errors: %v", otherErrs)
	}
	if fresh != 1 {
		t.Fatalf("executed %d times, want exactly 1", fresh)
	}
	if replays != workers-1 {
		t.Fatalf("%d replays, want %d", replays, workers-1)
	}
	if got := balanceOf(t, pool, seedMark); got != 9000 {
		t.Fatalf("sender balance = %d, want 9000 (debited once)", got)
	}
	if got := totalBalance(t, pool); got != 15000 {
		t.Fatalf("total balance = %d, want 15000", got)
	}
}

func TestIntegrationConcurrentTransfersNeverOverdraw(t *testing.T) {
	pool, service := newStack(t)

	const workers = 100
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			from, to := seedMark, seedJane
			if i%2 == 1 {
				from, to = seedJane, seedMark
			}
			// Deliberately optimistic amounts: many of these must be rejected.
			_, _, _ = service.Transfer(context.Background(),
				Requests.TransferRequest{FromID: from, ToID: to, Amount: 700},
				fmt.Sprintf("concurrent-%d", i))
		}(i)
	}
	wg.Wait()

	if got := totalBalance(t, pool); got != 15000 {
		t.Fatalf("total balance = %d, want 15000", got)
	}
	for _, id := range []string{seedMark, seedJane, seedAdam} {
		if balance := balanceOf(t, pool, id); balance < 0 {
			t.Fatalf("account %s went negative: %d", id, balance)
		}
	}
}

func TestIntegrationRejectedTransferKeepsKeyFree(t *testing.T) {
	pool, service := newStack(t)

	_, _, err := service.Transfer(context.Background(),
		Requests.TransferRequest{FromID: seedAdam, ToID: seedJane, Amount: 100}, "pending-key")
	if !errors.Is(err, apperror.ErrInsufficientFunds) {
		t.Fatalf("error = %v, want insufficient funds", err)
	}

	// Fund Adam, then retry the same key: it must execute, not replay a failure.
	if _, err := pool.Exec(context.Background(), "UPDATE accounts SET balance = 500 WHERE id = $1", seedAdam); err != nil {
		t.Fatalf("fund account: %v", err)
	}
	transfer, replayed, err := service.Transfer(context.Background(),
		Requests.TransferRequest{FromID: seedAdam, ToID: seedJane, Amount: 100}, "pending-key")
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if replayed {
		t.Fatal("a rejected transfer must not be stored as a replay")
	}
	if transfer.Amount != 100 {
		t.Fatalf("transfer amount = %d, want 100", transfer.Amount)
	}
	if got := balanceOf(t, pool, seedAdam); got != 400 {
		t.Fatalf("sender balance = %d, want 400", got)
	}
}

func TestIntegrationAccountRepository(t *testing.T) {
	pool, _ := newStack(t)
	repo := accountrepos.NewPostgresAccountRepository(pool)

	account, err := repo.Get(context.Background(), seedJane)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if account.Name != "Jane" || account.Balance != 5000 {
		t.Fatalf("account = %+v", account)
	}

	if _, err := repo.Get(context.Background(), "nope"); !errors.Is(err, apperror.ErrAccountNotFound) {
		t.Fatalf("error = %v, want account not found", err)
	}

	accounts, err := repo.List(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(accounts) != 3 {
		t.Fatalf("got %d accounts, want 3", len(accounts))
	}
	if accounts[0].ID != seedMark {
		t.Fatalf("accounts not ordered by id: %+v", accounts)
	}
}

var _ = accountentities.Account{}
