package main

import (
	"log"

	"github.com/gofiber/fiber/v2"
	"github.com/mohab19/money_transfer/Domains/Transactions/Routes"
)

func main() {
	app := fiber.New() // Create a new Fiber web server instance

	Routes.RegisterRoutes(app) // Register all HTTP routes for Transactions

	log.Println("🚀 Server running on http://localhost:3000")
	log.Fatal(app.Listen(":3000")) // Start server on port 3000
}
