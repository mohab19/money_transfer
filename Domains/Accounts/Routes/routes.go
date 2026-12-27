// Package Routes exposes the Accounts domain over HTTP.
package Routes

import (
	"log/slog"

	"github.com/gofiber/fiber/v2"
	"github.com/mohab19/money_transfer/Domains/Accounts/Entities"
	"github.com/mohab19/money_transfer/Domains/Accounts/Repositories"
	"github.com/mohab19/money_transfer/internal/apperror"
)

// RegisterRoutes mounts the read-only account endpoints behind the auth middleware.
func RegisterRoutes(app *fiber.App, accounts Repositories.AccountRepository, requireAuth fiber.Handler, logger *slog.Logger) {
	h := &handler{accounts: accounts, logger: logger}
	app.Get("/accounts", requireAuth, h.list)
	app.Get("/accounts/:id", requireAuth, h.get)
}

type handler struct {
	accounts Repositories.AccountRepository
	logger   *slog.Logger
}

func (h *handler) list(c *fiber.Ctx) error {
	accounts, err := h.accounts.List(c.UserContext())
	if err != nil {
		h.logger.Error("list accounts failed", "error", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fiber.Map{"code": "internal_error", "message": "internal server error"},
		})
	}
	if accounts == nil {
		accounts = []Entities.Account{}
	}
	return c.JSON(fiber.Map{"accounts": accounts})
}

func (h *handler) get(c *fiber.Ctx) error {
	account, err := h.accounts.Get(c.UserContext(), c.Params("id"))
	if err != nil {
		status, code := apperror.Status(err)
		message := err.Error()
		if status == fiber.StatusInternalServerError {
			h.logger.Error("get account failed", "error", err, "account_id", c.Params("id"))
			message = "internal server error"
		}
		return c.Status(status).JSON(fiber.Map{"error": fiber.Map{"code": code, "message": message}})
	}
	return c.JSON(fiber.Map{"account": account})
}
