package tests

import (
	"context"
	"errors"
	"testing"

	accountentities "github.com/mohab19/money_transfer/Domains/Accounts/Entities"
	"github.com/mohab19/money_transfer/internal/apperror"
	"github.com/mohab19/money_transfer/internal/memorystore"
)

// TestGetAccount is the original repository test, kept and pointed at the
// in-memory store so it still runs without a database. The Postgres version of
// the same check lives in integration_test.go.
func TestGetAccount(t *testing.T) {
	store := memorystore.New(accountentities.Account{ID: "001", Name: "Mark", Balance: 10000})
	ctx := context.Background()

	account, err := store.Accounts().Get(ctx, "001")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if account.ID != "001" {
		t.Errorf("expected ID '001', got %s", account.ID)
	}
	if account.Balance != 10000 {
		t.Errorf("expected balance 10000 minor units, got %d", account.Balance)
	}

	if _, err := store.Accounts().Get(ctx, "999"); !errors.Is(err, apperror.ErrAccountNotFound) {
		t.Errorf("expected account not found, got %v", err)
	}
}
