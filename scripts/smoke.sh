#!/usr/bin/env bash
# End-to-end smoke test against a running API. Requires curl.
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:3000}"
API_KEY="${API_KEY:-dev-local-key}"

say() { printf '\n== %s\n' "$1"; }

say "health (no auth)"
curl -fsS "$BASE_URL/healthz"; echo

say "accounts before"
curl -fsS -H "Authorization: Bearer $API_KEY" "$BASE_URL/accounts"; echo

say "transfer 30.00 from 001 to 002 with an Idempotency-Key"
KEY="smoke-$(date +%s)"
for attempt in 1 2; do
  curl -fsS -X POST "$BASE_URL/transfer" \
    -H "Authorization: Bearer $API_KEY" \
    -H "Content-Type: application/json" \
    -H "Idempotency-Key: $KEY" \
    -d '{"from_id":"001","to_id":"002","amount":3000}'; echo
done

say "accounts after (debited once)"
curl -fsS -H "Authorization: Bearer $API_KEY" "$BASE_URL/accounts"; echo

say "rejected transfer: insufficient funds"
curl -sS -o /dev/null -w 'status %{http_code}\n' -X POST "$BASE_URL/transfer" \
  -H "Authorization: Bearer $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"from_id":"003","to_id":"002","amount":100}'

say "rejected transfer: missing API key"
curl -sS -o /dev/null -w 'status %{http_code}\n' -X POST "$BASE_URL/transfer" \
  -H "Content-Type: application/json" \
  -d '{"from_id":"001","to_id":"002","amount":100}'
