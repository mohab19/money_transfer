package Repositories

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mohab19/money_transfer/Domains/Transactions/Entities"
	"github.com/mohab19/money_transfer/internal/apperror"
)

const (
	// postgresUniqueViolation is what a duplicate idempotency key raises.
	postgresUniqueViolation = "23505"

	// A concurrent request with the same key may still be committing when ours
	// hits the unique index, so the replay lookup retries briefly.
	replayLookupAttempts = 20
	replayLookupDelay    = 25 * time.Millisecond
)

// PostgresTransferRepository executes transfers against Postgres.
type PostgresTransferRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresTransferRepository wires the repository to a connection pool.
func NewPostgresTransferRepository(pool *pgxpool.Pool) *PostgresTransferRepository {
	return &PostgresTransferRepository{pool: pool}
}

// Execute moves money between two accounts inside a single database
// transaction.
//
// Order of operations:
//  1. If an idempotency key was supplied and already stored, return the stored
//     transfer as a replay without touching balances.
//  2. Begin a transaction and lock both account rows with SELECT ... FOR UPDATE,
//     always in ascending ID order so two opposite transfers cannot deadlock.
//  3. Check funds, debit, credit, insert the transfer row, commit.
//
// Only successful transfers consume the idempotency key: a rejected transfer
// rolls back, so the caller can retry the same key after topping up.
func (r *PostgresTransferRepository) Execute(ctx context.Context, cmd Command) (*Entities.Transaction, bool, error) {
	if cmd.IdempotencyKey != "" {
		stored, err := r.getByIdempotencyKey(ctx, cmd.IdempotencyKey)
		switch {
		case err == nil:
			return stored, true, nil
		case errors.Is(err, apperror.ErrTransferNotFound):
			// Not used yet: fall through and execute the transfer.
		default:
			return nil, false, err
		}
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("begin transfer: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op once committed

	balances, err := lockBalances(ctx, tx, cmd.FromAccountID, cmd.ToAccountID)
	if err != nil {
		return nil, false, err
	}
	if balances[cmd.FromAccountID] < cmd.Amount {
		return nil, false, fmt.Errorf("%w: balance %d, requested %d", apperror.ErrInsufficientFunds, balances[cmd.FromAccountID], cmd.Amount)
	}

	if _, err := tx.Exec(ctx,
		`UPDATE accounts SET balance = balance - $1, updated_at = now() WHERE id = $2`,
		cmd.Amount, cmd.FromAccountID); err != nil {
		return nil, false, fmt.Errorf("debit %s: %w", cmd.FromAccountID, err)
	}
	if _, err := tx.Exec(ctx,
		`UPDATE accounts SET balance = balance + $1, updated_at = now() WHERE id = $2`,
		cmd.Amount, cmd.ToAccountID); err != nil {
		return nil, false, fmt.Errorf("credit %s: %w", cmd.ToAccountID, err)
	}

	transfer := &Entities.Transaction{
		ID:             uuid.NewString(),
		IdempotencyKey: cmd.IdempotencyKey,
		FromAccountID:  cmd.FromAccountID,
		ToAccountID:    cmd.ToAccountID,
		Amount:         cmd.Amount,
	}
	err = tx.QueryRow(ctx,
		`INSERT INTO transfers (id, idempotency_key, from_account_id, to_account_id, amount)
		 VALUES ($1, NULLIF($2, ''), $3, $4, $5)
		 RETURNING created_at`,
		transfer.ID, transfer.IdempotencyKey, transfer.FromAccountID, transfer.ToAccountID, transfer.Amount,
	).Scan(&transfer.CreatedAt)

	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == postgresUniqueViolation {
			// Another request with the same key won the race. Roll back our
			// debit/credit and return the transfer it stored.
			_ = tx.Rollback(ctx)
			stored, lookupErr := r.waitForStored(ctx, cmd.IdempotencyKey)
			if lookupErr != nil {
				return nil, false, lookupErr
			}
			return stored, true, nil
		}
		return nil, false, fmt.Errorf("insert transfer: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, false, fmt.Errorf("commit transfer: %w", err)
	}
	return transfer, false, nil
}

// Get returns a stored transfer by ID, or ErrTransferNotFound.
func (r *PostgresTransferRepository) Get(ctx context.Context, id string) (*Entities.Transaction, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, fmt.Errorf("%w: %s", apperror.ErrTransferNotFound, id)
	}
	return r.scanTransfer(ctx, `WHERE id = $1`, id)
}

func (r *PostgresTransferRepository) getByIdempotencyKey(ctx context.Context, key string) (*Entities.Transaction, error) {
	return r.scanTransfer(ctx, `WHERE idempotency_key = $1`, key)
}

func (r *PostgresTransferRepository) scanTransfer(ctx context.Context, where string, arg string) (*Entities.Transaction, error) {
	var (
		transfer Entities.Transaction
		key      *string
	)
	err := r.pool.QueryRow(ctx,
		`SELECT id, idempotency_key, from_account_id, to_account_id, amount, created_at
		 FROM transfers `+where, arg).
		Scan(&transfer.ID, &key, &transfer.FromAccountID, &transfer.ToAccountID, &transfer.Amount, &transfer.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("%w: %s", apperror.ErrTransferNotFound, arg)
	}
	if err != nil {
		return nil, fmt.Errorf("get transfer: %w", err)
	}
	if key != nil {
		transfer.IdempotencyKey = *key
	}
	return &transfer, nil
}

func (r *PostgresTransferRepository) waitForStored(ctx context.Context, key string) (*Entities.Transaction, error) {
	for attempt := 0; attempt < replayLookupAttempts; attempt++ {
		stored, err := r.getByIdempotencyKey(ctx, key)
		if err == nil {
			return stored, nil
		}
		if !errors.Is(err, apperror.ErrTransferNotFound) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(replayLookupDelay):
		}
	}
	return nil, fmt.Errorf("%w: idempotency key %q", apperror.ErrTransferNotFound, key)
}

// lockBalances locks the given account rows in ascending ID order and returns
// their current balances. Sorting is what keeps opposite-direction transfers
// from deadlocking: every transaction takes the same locks in the same order.
func lockBalances(ctx context.Context, tx pgx.Tx, ids ...string) (map[string]int64, error) {
	sorted := append([]string(nil), ids...)
	sort.Strings(sorted)

	rows, err := tx.Query(ctx, `SELECT id, balance FROM accounts WHERE id = ANY($1) ORDER BY id FOR UPDATE`, sorted)
	if err != nil {
		return nil, fmt.Errorf("lock accounts: %w", err)
	}
	defer rows.Close()

	balances := make(map[string]int64, len(sorted))
	for rows.Next() {
		var (
			id      string
			balance int64
		)
		if err := rows.Scan(&id, &balance); err != nil {
			return nil, fmt.Errorf("scan locked account: %w", err)
		}
		balances[id] = balance
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("lock accounts: %w", err)
	}
	for _, id := range sorted {
		if _, ok := balances[id]; !ok {
			return nil, fmt.Errorf("%w: %s", apperror.ErrAccountNotFound, id)
		}
	}
	return balances, nil
}
