package Routes_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	accountentities "github.com/mohab19/money_transfer/Domains/Accounts/Entities"
	"github.com/mohab19/money_transfer/Domains/Transactions/Routes"
	"github.com/mohab19/money_transfer/Domains/Transactions/Services"
	"github.com/mohab19/money_transfer/internal/auth"
	"github.com/mohab19/money_transfer/internal/memorystore"
)

const testAPIKey = "test-key"

func newApp(t *testing.T) (*fiber.App, *memorystore.Store) {
	t.Helper()

	store := memorystore.New(
		accountentities.Account{ID: "001", Name: "Mark", Balance: 10000},
		accountentities.Account{ID: "002", Name: "Jane", Balance: 5000},
		accountentities.Account{ID: "003", Name: "Adam", Balance: 0},
	)
	service := Services.NewTransferService(store.Accounts(), store.Transfers())
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	app := fiber.New()
	Routes.RegisterRoutes(app, service, auth.RequireAPIKey([]string{testAPIKey}), logger)
	return app, store
}

func doRequest(t *testing.T, app *fiber.App, method, path, body string, headers map[string]string) (int, map[string]any) {
	t.Helper()

	var reader io.Reader
	if body != "" {
		reader = bytes.NewBufferString(body)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()

	var decoded map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&decoded)
	return resp.StatusCode, decoded
}

func authed() map[string]string {
	return map[string]string{"Authorization": "Bearer " + testAPIKey}
}

func TestTransferRequiresAPIKey(t *testing.T) {
	app, _ := newApp(t)

	status, body := doRequest(t, app, "POST", "/transfer", `{"from_id":"001","to_id":"002","amount":100}`, nil)
	if status != fiber.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", status)
	}
	if code := errorCode(body); code != "unauthorized" {
		t.Fatalf("error code = %q, want unauthorized", code)
	}
}

func TestTransferCreatedThenReplayed(t *testing.T) {
	app, store := newApp(t)
	payload := `{"from_id":"001","to_id":"002","amount":3000}`
	headers := authed()
	headers["Idempotency-Key"] = "http-key"

	status, body := doRequest(t, app, "POST", "/transfer", payload, headers)
	if status != fiber.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %v)", status, body)
	}
	if body["status"] != "success" {
		t.Fatalf("status field = %v, want success", body["status"])
	}
	if replayed, ok := body["replayed"].(bool); !ok || replayed {
		t.Fatalf("replayed = %v, want false", body["replayed"])
	}

	status, body = doRequest(t, app, "POST", "/transfer", payload, headers)
	if status != fiber.StatusOK {
		t.Fatalf("replay status = %d, want 200", status)
	}
	if replayed, ok := body["replayed"].(bool); !ok || !replayed {
		t.Fatalf("replayed = %v, want true", body["replayed"])
	}

	if got := store.TotalBalance(); got != 15000 {
		t.Fatalf("total balance = %d, want 15000", got)
	}
	sender, err := store.Accounts().Get(t.Context(), "001")
	if err != nil {
		t.Fatalf("get sender: %v", err)
	}
	if sender.Balance != 7000 {
		t.Fatalf("sender balance = %d, want 7000", sender.Balance)
	}
}

func TestTransferErrorMapping(t *testing.T) {
	app, _ := newApp(t)

	cases := []struct {
		name       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"malformed json", `{"from_id":`, fiber.StatusBadRequest, "invalid_request"},
		{"same account", `{"from_id":"001","to_id":"001","amount":100}`, fiber.StatusUnprocessableEntity, "same_account"},
		{"zero amount", `{"from_id":"001","to_id":"002","amount":0}`, fiber.StatusUnprocessableEntity, "invalid_amount"},
		{"insufficient funds", `{"from_id":"003","to_id":"002","amount":100}`, fiber.StatusUnprocessableEntity, "insufficient_funds"},
		{"unknown account", `{"from_id":"001","to_id":"999","amount":100}`, fiber.StatusNotFound, "account_not_found"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, body := doRequest(t, app, "POST", "/transfer", tc.body, authed())
			if status != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body %v)", status, tc.wantStatus, body)
			}
			if code := errorCode(body); code != tc.wantCode {
				t.Fatalf("error code = %q, want %q", code, tc.wantCode)
			}
		})
	}
}

func TestGetTransfer(t *testing.T) {
	app, _ := newApp(t)

	_, created := doRequest(t, app, "POST", "/transfers", `{"from_id":"001","to_id":"002","amount":1500}`, authed())
	transfer, ok := created["transfer"].(map[string]any)
	if !ok {
		t.Fatalf("missing transfer in response: %v", created)
	}
	id, _ := transfer["id"].(string)
	if id == "" {
		t.Fatalf("missing transfer id: %v", transfer)
	}

	status, body := doRequest(t, app, "GET", "/transfers/"+id, "", authed())
	if status != fiber.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", status, body)
	}

	status, body = doRequest(t, app, "GET", "/transfers/not-a-uuid", "", authed())
	if status != fiber.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %v)", status, body)
	}
	if code := errorCode(body); code != "transfer_not_found" {
		t.Fatalf("error code = %q, want transfer_not_found", code)
	}
}

func TestHealthEndpointNeedsNoKey(t *testing.T) {
	app := fiber.New()
	app.Get("/healthz", func(c *fiber.Ctx) error { return c.JSON(fiber.Map{"status": "ok"}) })

	status, body := doRequest(t, app, "GET", "/healthz", "", nil)
	if status != fiber.StatusOK || body["status"] != "ok" {
		t.Fatalf("health check failed: %d %v", status, body)
	}
}

func errorCode(body map[string]any) string {
	raw, ok := body["error"].(map[string]any)
	if !ok {
		return ""
	}
	code, _ := raw["code"].(string)
	return code
}
