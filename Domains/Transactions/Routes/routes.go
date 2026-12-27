// Package Routes exposes the Transactions domain over HTTP.
package Routes

import (
	"log/slog"

	"github.com/gofiber/fiber/v2"
	"github.com/mohab19/money_transfer/Domains/Transactions/Entities"
	"github.com/mohab19/money_transfer/Domains/Transactions/Requests"
	"github.com/mohab19/money_transfer/Domains/Transactions/Services"
	"github.com/mohab19/money_transfer/internal/apperror"
)

// RegisterRoutes mounts the transfer endpoints behind the auth middleware.
//
// POST /transfer is kept from the original API; POST /transfers is the same
// handler under the resource-style plural path.
func RegisterRoutes(app *fiber.App, service *Services.TransferService, requireAuth fiber.Handler, logger *slog.Logger) {
	h := &handler{service: service, logger: logger}
	app.Post("/transfer", requireAuth, h.createTransfer)
	app.Post("/transfers", requireAuth, h.createTransfer)
	app.Get("/transfers/:id", requireAuth, h.getTransfer)
}

type handler struct {
	service *Services.TransferService
	logger  *slog.Logger
}

type transferResponse struct {
	ID            string `json:"id"`
	FromAccountID string `json:"from_account_id"`
	ToAccountID   string `json:"to_account_id"`
	Amount        int64  `json:"amount"`
	CreatedAt     string `json:"created_at"`
}

func newTransferResponse(transfer *Entities.Transaction) transferResponse {
	return transferResponse{
		ID:            transfer.ID,
		FromAccountID: transfer.FromAccountID,
		ToAccountID:   transfer.ToAccountID,
		Amount:        transfer.Amount,
		CreatedAt:     transfer.CreatedAt.UTC().Format("2006-01-02T15:04:05.000Z07:00"),
	}
}

// createTransfer handles POST /transfer and POST /transfers.
//
// 201 for a transfer that moved money now, 200 when the Idempotency-Key header
// replays an earlier one, so a retrying client can tell the two apart.
func (h *handler) createTransfer(c *fiber.Ctx) error {
	var req Requests.TransferRequest
	if err := c.BodyParser(&req); err != nil {
		return writeError(c, h.logger, errInvalidJSON(err))
	}

	transfer, replayed, err := h.service.Transfer(c.UserContext(), req, c.Get("Idempotency-Key"))
	if err != nil {
		return writeError(c, h.logger, err)
	}

	status := fiber.StatusCreated
	message := "Transfer completed"
	if replayed {
		status = fiber.StatusOK
		message = "Transfer already completed with this Idempotency-Key"
	}
	return c.Status(status).JSON(fiber.Map{
		"status":   "success",
		"message":  message,
		"replayed": replayed,
		"transfer": newTransferResponse(transfer),
	})
}

// getTransfer handles GET /transfers/:id.
func (h *handler) getTransfer(c *fiber.Ctx) error {
	transfer, err := h.service.GetTransfer(c.UserContext(), c.Params("id"))
	if err != nil {
		return writeError(c, h.logger, err)
	}
	return c.JSON(fiber.Map{"transfer": newTransferResponse(transfer)})
}

func errInvalidJSON(cause error) error {
	return &invalidJSONError{cause: cause}
}

type invalidJSONError struct{ cause error }

func (e *invalidJSONError) Error() string { return "invalid JSON body: " + e.cause.Error() }
func (e *invalidJSONError) Unwrap() error { return apperror.ErrInvalidRequest }

// writeError maps a typed service error onto the response envelope.
// Unexpected errors are logged with their detail and reported as a generic 500,
// so internal state never leaks to the caller.
func writeError(c *fiber.Ctx, logger *slog.Logger, err error) error {
	status, code := apperror.Status(err)
	message := err.Error()
	if status == fiber.StatusInternalServerError {
		logger.Error("request failed", "error", err, "path", c.Path(), "method", c.Method())
		message = "internal server error"
	}
	return c.Status(status).JSON(fiber.Map{
		"error": fiber.Map{"code": code, "message": message},
	})
}
