# Money Transfer API (Go)

This is a simple concurrent-safe in-memory money transfer API built with Go and Fiber.

> ⚠️ Note: This project was completed in under 2 hours as part of a time-limited assessment. There are many areas that can be improved or extended, but the current scope focuses on correctness, concurrency handling, and clean architecture using Domain-Driven Design principles.

---

## 📦 Features

- In-memory account store with balance tracking
- Safe concurrent money transfers
- Deadlock prevention using consistent locking order
- Simple HTTP API built with Fiber
- Domain-Driven folder structure (Accounts, Transactions, etc.)
- Unit and integration tests

---

## 🚀 How to Run the Project

### 1. Clone the repository

```bash
git clone https://github.com/mohab19/money_transfer.git
cd money_transfer
```

> Or, if you're working with a local folder, just make sure you're in the root directory of the project.

---

### 2. Run the API server

```bash
go run ./cmd/server
```

This will start the Fiber app on `http://localhost:3000`

---

### 3. Make a Transfer Request

You can test the `/transfer` endpoint using tools like Postman or curl:

```bash
curl -X POST http://localhost:3000/transfer \
  -H "Content-Type: application/json" \
  -d '{
    "from": "001",
    "to": "002",
    "amount": 30
}'
```
Or you should send the body as "raw" json using the Postman.

You should receive a response like:

```json
{
  "status": "success",
  "message": "Transfer completed"
}
```

---

## 🧪 Run Tests

Tests are located in the `/tests` directory. Run them using:

```bash
go test ./tests -v
```

---

## 🛠 Possible Enhancements

If more time were available, the following improvements would be considered:

- Use a real database (e.g., PostgreSQL) instead of in-memory storage
- Add persistence and migrations
- API authentication and rate limiting
- Use a DI container or service registry
- Better error handling and response formatting
- Dockerize the application
- Structured logging and metrics
- Implement gRPC version of the service

---

## 📁 Project Structure

```
cmd/
├── server/
Domains/
├── Accounts/
│   ├── Entities/
│   └── Repositories/
├── Transactions/
│   ├── Requests/
│   ├── Routes/
│   └── Services/
tests/
```