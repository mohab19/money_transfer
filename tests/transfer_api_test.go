package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/mohab19/money_transfer/Domains/Transactions/Routes"
)

func TestTransferAPI(t *testing.T) {
	// Create new Fiber app and register routes
	app := fiber.New()
	Routes.RegisterRoutes(app)

	// Prepare test request data
	payload := map[string]interface{}{
		"from_id": "001",
		"to_id":   "002",
		"amount":  30,
	}
	body, _ := json.Marshal(payload)

	// Perform the request
	req := httptest.NewRequest(http.MethodPost, "/transfer", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("Failed to perform request: %v", err)
	}

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status code 200 OK, got %d", resp.StatusCode)
	}

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected 200 OK, got %d", resp.StatusCode)

		var errorResp map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&errorResp)
		t.Logf("Error response: %+v", errorResp) // 👈 Add this
	}

	// Optional: check response JSON body
	var response map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&response)

	if response["status"] != "success" {
		t.Errorf("Expected status 'success', got %v", response["status"])
	}

}
