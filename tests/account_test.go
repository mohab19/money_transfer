package tests

import (
	"testing"

	repo "github.com/mohab19/money_transfer/Domains/Accounts/Repositories"
)

func TestGetAccount(t *testing.T) {
	// Test existing account
	account, err := repo.GetAccount("001")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if account.ID != "001" {
		t.Errorf("Expected ID '001', got %s", account.ID)
	}

	if account.Balance != 100 {
		t.Errorf("Expected balance 100, got %d", account.Balance)
	}

	// Test non-existent account
	_, err = repo.GetAccount("999")
	if err == nil {
		t.Error("Expected error for non-existent account, got nil")
	}
}
