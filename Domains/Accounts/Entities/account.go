package Entities

import "sync"

type Account struct {
	ID      string
	Name    string
	Balance int
	mu      sync.Mutex
}

// Lock safely locks this account for update
func (a *Account) Lock() {
	a.mu.Lock()
}

// Unlock releases the lock on this account
func (a *Account) Unlock() {
	a.mu.Unlock()
}
