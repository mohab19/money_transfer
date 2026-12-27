.DEFAULT_GOAL := help

DATABASE_URL ?= postgres://postgres:postgres@localhost:5432/money_transfer?sslmode=disable
TEST_DATABASE_URL ?= $(DATABASE_URL)
API_KEYS ?= dev-local-key
BASE_URL ?= http://localhost:3000

.PHONY: help run build test test-integration lint fmt smoke docker-up docker-down

help: ## show this help
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "%-18s %s\n", $$1, $$2}'

run: ## run the API locally (needs a Postgres from `make docker-up` or your own)
	DATABASE_URL="$(DATABASE_URL)" API_KEYS="$(API_KEYS)" go run ./cmd/server

build: ## build the server binary into bin/server
	go build -o bin/server ./cmd/server

test: ## run unit tests (no database needed)
	go test ./... -race -count=1

test-integration: ## run the Postgres tests (needs a reachable TEST_DATABASE_URL)
	TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test ./tests -race -count=1 -v

lint: ## vet and format check
	go vet ./...
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed:"; gofmt -l .; exit 1; }

smoke: ## run the curl smoke test against a running API
	BASE_URL="$(BASE_URL)" API_KEY="$(API_KEYS)" ./scripts/smoke.sh

docker-up: ## start Postgres and the API with docker compose
	docker compose up --build

docker-down: ## stop the stack and drop its data
	docker compose down -v
