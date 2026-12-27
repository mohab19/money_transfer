package tests

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	accountentities "github.com/mohab19/money_transfer/Domains/Accounts/Entities"
	"github.com/mohab19/money_transfer/Domains/Transactions/Routes"
	"github.com/mohab19/money_transfer/Domains/Transactions/Services"
	"github.com/mohab19/money_transfer/internal/auth"
	"github.com/mohab19/money_transfer/internal/memorystore"
)

// TestTransferAPI is the original end-to-end test: POST /transfer and expect a
// success response. It now goes through the auth middleware and through a store
// the test owns instead of the package-level singleton the first version used.
func TestTransferAPI(t *testing.T) {
	store := memorystore.New(
		accountentities.Account{ID: "001", Name: "Mark", Balance: 10000},
		accountentities.Account{ID: "002", Name: "Jane", Balance: 5000},
	)
	service := Services.NewTransferService(store.Accounts(), store.Transfers())

	app := fiber.New()
	Routes.RegisterRoutes(app, service, auth.RequireAPIKey([]string{"test-key"}), slog.New(slog.NewTextHandler(io.Discard, nil)))

	body, err := json.Marshal(map[string]any{"from_id": "001", "to_id": "002", "amount": 3000})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/transfer", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer test-key")

	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("perform request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected status 201, got %d", resp.StatusCode)
	}

	var response map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response["status"] != "success" {
		t.Errorf("expected status 'success', got %v", response["status"])
	}

	sender, err := store.Accounts().Get(t.Context(), "001")
	if err != nil {
		t.Fatalf("get sender: %v", err)
	}
	if sender.Balance != 7000 {
		t.Errorf("expected sender balance 7000, got %d", sender.Balance)
	}
}
