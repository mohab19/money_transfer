package Repositories

import (
	"errors"
	"sync"

	"github.com/mohab19/money_transfer/Domains/Accounts/Entities"
)

type AccountRepository struct {
	accounts map[string]*Entities.Account
	mu       sync.RWMutex
}

// Singleton instance (can be improved with DI in larger systems)
var repo *AccountRepository

func init() {
	repo = &AccountRepository{
		accounts: map[string]*Entities.Account{
			"001": {ID: "001", Name: "Mark", Balance: 100},
			"002": {ID: "002", Name: "Jane", Balance: 50},
			"003": {ID: "003", Name: "Adam", Balance: 0},
		},
	}
}

// GetAccount retrieves an account by ID safely
func GetAccount(id string) (*Entities.Account, error) {
	repo.mu.RLock()
	defer repo.mu.RUnlock()

	account, exists := repo.accounts[id]
	if !exists {
		return nil, errors.New("account not found")
	}
	return account, nil
}

// ResetTestData reinitializes the in-memory account store (for test use only)
func ResetTestData() {
	repo.mu.Lock()
	defer repo.mu.Unlock()

	repo.accounts = map[string]*Entities.Account{
		"001": {ID: "001", Name: "Mark", Balance: 100},
		"002": {ID: "002", Name: "Jane", Balance: 50},
		"003": {ID: "003", Name: "Adam", Balance: 0},
	}
}
