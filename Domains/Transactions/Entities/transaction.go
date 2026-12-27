package Entities

import "time"

// Transaction is a completed transfer between two accounts.
//
// Only transfers that actually moved money are recorded: a rejected transfer
// (unknown account, insufficient funds) rolls back and leaves no row, so every
// row in this table is money that moved exactly once.
type Transaction struct {
	ID             string    `json:"id"`
	IdempotencyKey string    `json:"-"`
	FromAccountID  string    `json:"from_account_id"`
	ToAccountID    string    `json:"to_account_id"`
	Amount         int64     `json:"amount"`
	CreatedAt      time.Time `json:"created_at"`
}
