# Money Transfer API (Go)

A small, concurrency-safe money transfer service: two accounts, one atomic debit and credit, and retries that cannot charge twice.

It started in July 2025 as a two-hour timed exercise (in-memory store, no persistence). This version keeps that shape — `Domains/Accounts`, `Domains/Transactions`, the `/transfer` endpoint — and rebuilds it into something I would actually deploy: Postgres persistence, idempotent transfers, API-key auth, migrations that run on boot, and tests that run against a real database.

## What it does

- `POST /transfer` moves money between two accounts in a single database transaction.
- An `Idempotency-Key` header makes a client retry safe: the same key returns the original transfer instead of moving money again.
- `GET /accounts`, `GET /accounts/:id` and `GET /transfers/:id` for inspection, `GET /healthz` for liveness.
- Every request except `/healthz` needs `Authorization: Bearer <api key>`.

## Quick start

```bash
docker compose up --build
```

That starts Postgres and the API on `http://localhost:3000`. Then:

```bash
./scripts/smoke.sh        # or `make smoke`
```

Run it locally instead, against any Postgres 14+:

```bash
docker compose up -d db
export DATABASE_URL='postgres://postgres:postgres@localhost:5432/money_transfer?sslmode=disable'
export API_KEYS='dev-local-key'
go run ./cmd/server       # applies the migrations, then serves on :3000
```

## API

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| `GET` | `/healthz` | no | liveness probe |
| `GET` | `/accounts` | yes | list accounts with balances |
| `GET` | `/accounts/:id` | yes | one account |
| `POST` | `/transfer` | yes | move money (the original path) |
| `POST` | `/transfers` | yes | same handler, resource-style path |
| `GET` | `/transfers/:id` | yes | one stored transfer |

```bash
curl -X POST http://localhost:3000/transfer \
  -H "Authorization: Bearer dev-local-key" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: 6f1c2a4e-8b1d-4d2a-9a3f-1b2c3d4e5f60" \
  -d '{"from_id":"001","to_id":"002","amount":3000}'
```

```json
{
  "status": "success",
  "message": "Transfer completed",
  "replayed": false,
  "transfer": {
    "id": "6803d53a-de25-423f-90fc-78cce5604a6d",
    "from_account_id": "001",
    "to_account_id": "002",
    "amount": 3000,
    "created_at": "2026-12-27T18:37:09.175Z"
  }
}
```

`201 Created` means this call moved the money. `200 OK` with `"replayed": true` means the `Idempotency-Key` had already been used and nothing moved. A client that retries on a timeout can tell the two apart.

Errors come back as `{"error": {"code": "...", "message": "..."}}`:

| Status | Code | When |
| --- | --- | --- |
| 400 | `invalid_request` | malformed JSON, missing `from_id`/`to_id`, oversized idempotency key |
| 401 | `unauthorized` | missing or wrong bearer token |
| 404 | `account_not_found` / `transfer_not_found` | unknown ID |
| 422 | `same_account` | `from_id == to_id` |
| 422 | `invalid_amount` | amount is zero, negative, or above the cap |
| 422 | `insufficient_funds` | the sender cannot cover the transfer |
| 500 | `internal_error` | anything unexpected; the detail stays in the logs |

## Design decisions

**Money is `int64` minor units.** `3000` is `30.00 EGP`. Floating point never touches a balance, and the unit is in the field name, the README and the tests. The original version treated the same field as whole units; leaving that ambiguous is how a service moves a hundred times the intended amount.

**Postgres owns the balance.** The first version kept accounts in a map with a `sync.Mutex` on the entity and locked them in the service. Now the balance lives in a row and the transfer is one transaction, so the guarantee survives a crash, a second replica, and a bug in the service layer.

**Transfers are idempotent.** `transfers.idempotency_key` is `UNIQUE`. A replay is served from that row before any balance is read. Two requests with the same key that arrive at the same moment both pass that first check; the loser of the insert hits the unique index, rolls back its debit and credit, and re-reads the winner's row. The tests fire twelve of them at once and assert exactly one debit.

**Only successful transfers consume the key.** A rejected transfer (insufficient funds, unknown account) rolls back completely, so the client can retry the same key after fixing the cause. There is no half-state to clean up, and no "failed" row that could be mistaken for money that moved.

**Row locks are taken in ascending ID order.** `SELECT ... FOR UPDATE` on both accounts, ordered by ID, in one statement. Two opposite transfers between the same pair therefore acquire the locks in the same order and cannot deadlock — the same reasoning as the original's sorted mutex locking, now enforced by the database instead of by hand.

**The database is the backstop.** `CHECK (balance >= 0)`, `CHECK (amount > 0)`, `CHECK (from_account_id <> to_account_id)` and the foreign keys mean a service bug cannot quietly create money or an overdraft; it fails the transaction instead.

**Typed errors, not string matching.** The service returns `apperror` values (`ErrInsufficientFunds`, `ErrAccountNotFound`, …) and one function maps them to HTTP status and a stable code. The original compared `err.Error()` strings, which break the moment a message changes.

**Static bearer keys, deliberately.** `API_KEYS` is a comma-separated list, compared in constant time. That is enough to keep an unauthenticated caller out and it is honest about what it is: a real deployment needs per-account credentials (OAuth2 client credentials or short-lived JWTs), per-account scopes, and rate limiting. Pretending otherwise would be worse than saying it.

**Migrations are embedded and idempotent.** The SQL is compiled into the binary with `embed`, applied in filename order inside a transaction each, and guarded by a Postgres advisory lock so several replicas booting at once cannot double-apply. `go run ./cmd/server` on an empty database is one command.

**Operational basics.** Graceful shutdown on SIGINT/SIGTERM, read/write/idle timeouts on the server, a bounded connection pool, and JSON logs with levels.

## Testing

```bash
make test              # unit tests, no database needed
make test-integration  # Postgres tests (needs TEST_DATABASE_URL, or `docker compose up -d db`)
make lint              # go vet + gofmt check
```

- **Service tests** (`Domains/Transactions/Services`) run the rules against an in-memory store: validation, unknown accounts, insufficient funds, idempotent replay, a rejected transfer not consuming its key, and fifty concurrent transfers that must conserve the total balance.
- **HTTP tests** (`Domains/Transactions/Routes`) exercise the real Fiber app: auth required, `201` then `200` on a replay, and the status/code for each error case.
- **Integration tests** (`tests/`) run against real Postgres: an atomic transfer, a sequential retry that debits once, twelve concurrent requests with the same key where exactly one executes, a hundred concurrent transfers that must never overdraw an account, and the rejected-then-retried key. They skip themselves unless `TEST_DATABASE_URL` is set, and CI runs them against a Postgres service container.

## Project layout

```
cmd/server/                 process wiring: config, pool, migrations, routes, shutdown
Domains/
  Accounts/
    Entities/               Account
    Repositories/           AccountRepository interface + Postgres implementation
    Routes/                 GET /accounts, GET /accounts/:id
  Transactions/
    Entities/               Transaction
    Repositories/           Repository interface + Postgres implementation (the atomic move)
    Requests/               TransferRequest + validation
    Routes/                 POST /transfer, POST /transfers, GET /transfers/:id
    Services/               TransferService: rules, idempotency key handling
internal/
  apperror/                 typed errors and their HTTP mapping
  auth/                     bearer-token middleware
  config/                   environment configuration
  database/                 connection pool and migration runner
  memorystore/              in-memory repositories used by unit tests
migrations/                 embedded SQL migrations
tests/                      Postgres integration tests
scripts/smoke.sh            end-to-end curl check against a running server
```

## What I would add next

Rate limiting per API key, per-account credentials and scopes, a ledger table that keeps an append-only double-entry history instead of relying on the balance alone, an outbox so downstream systems hear about transfers without a second write, pagination on the list endpoints, metrics and tracing, and a load test with published numbers.

## Notes on the original

The domain split, the `Account`/`Transaction` entities, the `/transfer` request shape and the deadlock-avoidance idea come from the two-hour exercise. Everything under `internal/`, the Postgres repositories, the migrations, the tests and this README were written afterwards. The three demo accounts (`001` Mark, `002` Jane, `003` Adam) are seed data from the original exercise and live in `migrations/0002_seed_demo_accounts.sql`, which you would delete in a real deployment.
