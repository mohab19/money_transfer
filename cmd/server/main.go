// Command server runs the money transfer HTTP API.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"
	accountrepos "github.com/mohab19/money_transfer/Domains/Accounts/Repositories"
	accountsroutes "github.com/mohab19/money_transfer/Domains/Accounts/Routes"
	transferrepos "github.com/mohab19/money_transfer/Domains/Transactions/Repositories"
	transactionsroutes "github.com/mohab19/money_transfer/Domains/Transactions/Routes"
	"github.com/mohab19/money_transfer/Domains/Transactions/Services"
	"github.com/mohab19/money_transfer/internal/auth"
	"github.com/mohab19/money_transfer/internal/config"
	"github.com/mohab19/money_transfer/internal/database"
	"github.com/mohab19/money_transfer/migrations"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server exited with an error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()

	migrateCtx, cancelMigrate := context.WithTimeout(ctx, 30*time.Second)
	defer cancelMigrate()
	if err := database.Migrate(migrateCtx, pool, migrations.FS); err != nil {
		return fmt.Errorf("run migrations: %w", err)
	}
	logger.Info("migrations up to date")

	accountRepository := accountrepos.NewPostgresAccountRepository(pool)
	transferRepository := transferrepos.NewPostgresTransferRepository(pool)
	transferService := Services.NewTransferService(accountRepository, transferRepository)

	app := fiber.New(fiber.Config{
		AppName:               "money-transfer",
		DisableStartupMessage: true,
		ReadTimeout:           10 * time.Second,
		WriteTimeout:          10 * time.Second,
		IdleTimeout:           60 * time.Second,
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			status := fiber.StatusInternalServerError
			code := "internal_error"
			message := "internal server error"

			var fiberErr *fiber.Error
			if errors.As(err, &fiberErr) {
				status = fiberErr.Code
				code = "http_error"
				message = fiberErr.Message
			} else {
				logger.Error("unhandled error", "error", err, "path", c.Path())
			}
			return c.Status(status).JSON(fiber.Map{"error": fiber.Map{"code": code, "message": message}})
		},
	})

	app.Get("/healthz", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok"})
	})

	requireAuth := auth.RequireAPIKey(cfg.APIKeys)
	transactionsroutes.RegisterRoutes(app, transferService, requireAuth, logger)
	accountsroutes.RegisterRoutes(app, accountRepository, requireAuth, logger)

	listenErr := make(chan error, 1)
	go func() {
		if err := app.Listen(":" + cfg.Port); err != nil {
			listenErr <- err
		}
	}()
	logger.Info("server listening", "port", cfg.Port)

	select {
	case err := <-listenErr:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancelShutdown()
	logger.Info("shutting down")
	return app.ShutdownWithContext(shutdownCtx)
}
