// Package apperror defines the errors the service layer returns and the HTTP
// status each one maps to. The original version compared error strings; typed
// errors survive refactors and cannot be faked by an unrelated message.
package apperror

import (
	"errors"
	"net/http"
)

var (
	ErrInvalidRequest    = errors.New("invalid request")
	ErrSameAccount       = errors.New("cannot transfer to the same account")
	ErrInvalidAmount     = errors.New("transfer amount must be greater than zero")
	ErrAccountNotFound   = errors.New("account not found")
	ErrTransferNotFound  = errors.New("transfer not found")
	ErrInsufficientFunds = errors.New("insufficient funds")
)

// Status maps an error to an HTTP status code and a stable machine-readable code.
func Status(err error) (status int, code string) {
	switch {
	case errors.Is(err, ErrInvalidRequest):
		return http.StatusBadRequest, "invalid_request"
	case errors.Is(err, ErrSameAccount):
		return http.StatusUnprocessableEntity, "same_account"
	case errors.Is(err, ErrInvalidAmount):
		return http.StatusUnprocessableEntity, "invalid_amount"
	case errors.Is(err, ErrInsufficientFunds):
		return http.StatusUnprocessableEntity, "insufficient_funds"
	case errors.Is(err, ErrAccountNotFound):
		return http.StatusNotFound, "account_not_found"
	case errors.Is(err, ErrTransferNotFound):
		return http.StatusNotFound, "transfer_not_found"
	default:
		return http.StatusInternalServerError, "internal_error"
	}
}
