// Package persistence contains durable storage adapters for the clearing engine.
package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/kunalnios44-ctrl/nordic-clearing-engine/internal/ledger"
)

var (
	// ErrNilDB is returned when a PostgreSQL store is created without a database handle.
	ErrNilDB = errors.New("postgres database handle must not be nil")
	// ErrInvalidTransaction is returned when required transaction fields are missing.
	ErrInvalidTransaction = errors.New("transaction ID and idempotency key must not be empty")
)

// PostgresStore persists ledger transactions using PostgreSQL.
//
// The database schema must provide ledger_transactions
// (id, idempotency_key) and ledger_postings
// (transaction_id, account_id, currency, amount_minor_units).
// The idempotency_key column should have a UNIQUE constraint and
// ledger_postings.transaction_id should reference ledger_transactions.id.
type PostgresStore struct {
	db *sql.DB
}

// NewPostgresStore constructs a PostgreSQL store around an existing database
// handle. The caller is responsible for registering a PostgreSQL driver,
// opening the connection, and managing the handle's lifecycle.
func NewPostgresStore(db *sql.DB) (*PostgresStore, error) {
	if db == nil {
		return nil, ErrNilDB
	}
	return &PostgresStore{db: db}, nil
}

// SaveTransaction atomically stores a transaction and all of its postings.
// A database uniqueness constraint on idempotency_key prevents concurrent
// requests from persisting the same key more than once.
func (s *PostgresStore) SaveTransaction(ctx context.Context, transaction ledger.Transaction) error {
	if s == nil || s.db == nil {
		return ErrNilDB
	}
	if strings.TrimSpace(transaction.ID) == "" ||
		strings.TrimSpace(transaction.IdempotencyKey) == "" {
		return ErrInvalidTransaction
	}
	if len(transaction.Postings) < 2 {
		return fmt.Errorf("%w: at least two postings are required", ErrInvalidTransaction)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin ledger transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO ledger_transactions (id, idempotency_key) VALUES ($1, $2)`,
		transaction.ID,
		transaction.IdempotencyKey,
	)
	if err != nil {
		return fmt.Errorf("insert ledger transaction %q: %w", transaction.ID, err)
	}

	for i, posting := range transaction.Postings {
		if strings.TrimSpace(posting.AccountID) == "" ||
			strings.TrimSpace(posting.Amount.Currency()) == "" {
			return fmt.Errorf("%w: posting %d has an empty account or currency", ErrInvalidTransaction, i)
		}

		_, err = tx.ExecContext(
			ctx,
			`INSERT INTO ledger_postings
				(transaction_id, account_id, currency, amount_minor_units)
				VALUES ($1, $2, $3, $4)`,
			transaction.ID,
			posting.AccountID,
			posting.Amount.Currency(),
			posting.Amount.MinorUnits(),
		)
		if err != nil {
			return fmt.Errorf("insert posting %d for transaction %q: %w", i, transaction.ID, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit ledger transaction %q: %w", transaction.ID, err)
	}
	return nil
}
