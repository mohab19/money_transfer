package Routes

import (
	"github.com/gofiber/fiber/v2"
	"github.com/mohab19/money_transfer/Domains/Transactions/Requests"
	"github.com/mohab19/money_transfer/Domains/Transactions/Services"
)

// RegisterRoutes sets up all transaction-related routes
func RegisterRoutes(app *fiber.App) {
	app.Post("/transfer", func(c *fiber.Ctx) error {
		var req Requests.TransferRequest
		if err := c.BodyParser(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error":   "Invalid request payload",
				"details": err.Error(),
			})
		}

		err := Services.TransferServiceInstance().Transfer(req.FromID, req.ToID, req.Amount)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": err.Error(),
			})
		}

		return c.JSON(fiber.Map{
			"status":  "success",
			"message": "Transfer completed",
		})
	})
}
