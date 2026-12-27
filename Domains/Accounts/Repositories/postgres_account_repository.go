package Repositories

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mohab19/money_transfer/Domains/Accounts/Entities"
	"github.com/mohab19/money_transfer/internal/apperror"
)

// PostgresAccountRepository reads accounts from Postgres.
type PostgresAccountRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresAccountRepository wires the repository to a connection pool.
func NewPostgresAccountRepository(pool *pgxpool.Pool) *PostgresAccountRepository {
	return &PostgresAccountRepository{pool: pool}
}

const accountColumns = `SELECT id, name, balance, created_at FROM accounts`

// Get returns one account, or ErrAccountNotFound.
func (r *PostgresAccountRepository) Get(ctx context.Context, id string) (*Entities.Account, error) {
	var account Entities.Account
	err := r.pool.QueryRow(ctx, accountColumns+" WHERE id = $1", id).
		Scan(&account.ID, &account.Name, &account.Balance, &account.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("%w: %s", apperror.ErrAccountNotFound, id)
	}
	if err != nil {
		return nil, fmt.Errorf("get account %s: %w", id, err)
	}
	return &account, nil
}

// List returns every account ordered by ID.
func (r *PostgresAccountRepository) List(ctx context.Context) ([]Entities.Account, error) {
	rows, err := r.pool.Query(ctx, accountColumns+" ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	defer rows.Close()

	accounts := make([]Entities.Account, 0, 8)
	for rows.Next() {
		var account Entities.Account
		if err := rows.Scan(&account.ID, &account.Name, &account.Balance, &account.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan account: %w", err)
		}
		accounts = append(accounts, account)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	return accounts, nil
}
