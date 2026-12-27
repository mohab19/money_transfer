package Entities

import "time"

// Account is a customer account that holds a balance in minor currency units.
//
// Balances are int64 minor units (piasters, cents) so no rounding error can ever
// reach the ledger. The original version of this exercise kept a sync.Mutex on
// the entity and locked it in the service; locking now lives in the database,
// where the balance is actually stored.
type Account struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Balance   int64     `json:"balance"`
	CreatedAt time.Time `json:"created_at"`
}
