-- Accounts hold a balance in minor currency units (piasters for EGP).
-- The CHECK on balance is the last line of defence: even a bug in the service
-- layer cannot leave an account overdrawn.
CREATE TABLE IF NOT EXISTS accounts (
    id         TEXT PRIMARY KEY,
    name       TEXT        NOT NULL,
    balance    BIGINT      NOT NULL CHECK (balance >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- One row per transfer that actually moved money. Nothing else is stored here,
-- so summing this table reconciles against the account balances.
CREATE TABLE IF NOT EXISTS transfers (
    id              UUID PRIMARY KEY,
    idempotency_key TEXT UNIQUE,
    from_account_id TEXT        NOT NULL REFERENCES accounts (id),
    to_account_id   TEXT        NOT NULL REFERENCES accounts (id),
    amount          BIGINT      NOT NULL CHECK (amount > 0),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT transfers_distinct_accounts CHECK (from_account_id <> to_account_id)
);

CREATE INDEX IF NOT EXISTS transfers_from_idx ON transfers (from_account_id, created_at DESC);
CREATE INDEX IF NOT EXISTS transfers_to_idx ON transfers (to_account_id, created_at DESC);
