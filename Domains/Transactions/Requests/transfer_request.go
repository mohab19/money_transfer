// Package Requests holds the HTTP request payloads and their validation.
package Requests

import (
	"fmt"
	"strings"

	"github.com/mohab19/money_transfer/internal/apperror"
)

// MaxAmount caps a single transfer at 10,000,000.00 in minor units so a typo
// cannot move an absurd amount.
const MaxAmount int64 = 1_000_000_000_000

// TransferRequest is the body of POST /transfer and POST /transfers.
//
// Amount is in minor currency units: 3000 is 30.00 EGP. The original version of
// this API treated the same field as whole units, which is exactly the kind of
// ambiguity that loses a customer's money; see README "Design decisions".
type TransferRequest struct {
	FromID string `json:"from_id"`
	ToID   string `json:"to_id"`
	Amount int64  `json:"amount"`
}

// Validate rejects a request that can never succeed, before any database work.
func (r TransferRequest) Validate() error {
	r.FromID = strings.TrimSpace(r.FromID)
	r.ToID = strings.TrimSpace(r.ToID)

	if r.FromID == "" || r.ToID == "" {
		return fmt.Errorf("%w: from_id and to_id are required", apperror.ErrInvalidRequest)
	}
	if r.FromID == r.ToID {
		return fmt.Errorf("%w: both sides are %q", apperror.ErrSameAccount, r.FromID)
	}
	if r.Amount <= 0 {
		return fmt.Errorf("%w: amount must be positive minor units", apperror.ErrInvalidAmount)
	}
	if r.Amount > MaxAmount {
		return fmt.Errorf("%w: amount exceeds the %d minor unit limit", apperror.ErrInvalidAmount, MaxAmount)
	}
	return nil
}
