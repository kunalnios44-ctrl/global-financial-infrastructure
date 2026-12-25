// Package persistence contains durable storage adapters for the clearing engine.
package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/kunalnios44-ctrl/nordic-clearing-engine/internal/clearing"
	"github.com/kunalnios44-ctrl/nordic-clearing-engine/internal/ledger"
)

var (
	ErrNilDB               = errors.New("postgres database handle must not be nil")
	ErrInvalidTransaction  = errors.New("transaction ID and idempotency key must not be empty")
	ErrTransactionNotFound = errors.New("ledger transaction not found")
)

// PostgresStore persists ledger transactions using PostgreSQL.
type PostgresStore struct {
	db *sql.DB
}

// NewPostgresStore constructs a PostgreSQL store around an existing database
// handle. The caller owns driver registration, connection setup and lifecycle.
func NewPostgresStore(db *sql.DB) (*PostgresStore, error) {
	if db == nil {
		return nil, ErrNilDB
	}
	return &PostgresStore{db: db}, nil
}

// ApplySchema creates the ledger schema if it does not already exist.
// It is safe to call at startup and runs atomically.
func (s *PostgresStore) ApplySchema(ctx context.Context) error {
	if s == nil || s.db == nil {
		return ErrNilDB
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin ledger schema migration: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	statements := []string{
		`CREATE TABLE IF NOT EXISTS ledger_transactions (
			id TEXT PRIMARY KEY,
			idempotency_key TEXT NOT NULL UNIQUE,
			created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS ledger_postings (
			transaction_id TEXT NOT NULL REFERENCES ledger_transactions(id) ON DELETE RESTRICT,
			posting_index INTEGER NOT NULL CHECK (posting_index >= 0),
			account_id TEXT NOT NULL CHECK (length(trim(account_id)) > 0),
			currency CHAR(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
			amount_minor_units BIGINT NOT NULL CHECK (amount_minor_units <> 0),
			PRIMARY KEY (transaction_id, posting_index)
		)`,
		`CREATE INDEX IF NOT EXISTS ledger_postings_account_currency_idx
			ON ledger_postings (account_id, currency)`,
	}
	for i, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply ledger schema statement %d: %w", i+1, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit ledger schema migration: %w", err)
	}
	return nil
}

// SaveTransaction atomically stores a transaction and all of its postings.
func (s *PostgresStore) SaveTransaction(ctx context.Context, transaction ledger.Transaction) error {
	if s == nil || s.db == nil {
		return ErrNilDB
	}
	if strings.TrimSpace(transaction.ID) == "" || strings.TrimSpace(transaction.IdempotencyKey) == "" {
		return ErrInvalidTransaction
	}
	if len(transaction.Postings) < 2 {
		return fmt.Errorf("%w: at least two postings are required", ErrInvalidTransaction)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin ledger transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx,
		`INSERT INTO ledger_transactions (id, idempotency_key) VALUES ($1, $2)`,
		transaction.ID, transaction.IdempotencyKey)
	if err != nil {
		return fmt.Errorf("insert ledger transaction %q: %w", transaction.ID, err)
	}
	for i, posting := range transaction.Postings {
		if strings.TrimSpace(posting.AccountID) == "" || strings.TrimSpace(posting.Amount.Currency()) == "" {
			return fmt.Errorf("%w: posting %d has an empty account or currency", ErrInvalidTransaction, i)
		}
		_, err = tx.ExecContext(ctx,
			`INSERT INTO ledger_postings
			(transaction_id, posting_index, account_id, currency, amount_minor_units)
			VALUES ($1, $2, $3, $4, $5)`,
			transaction.ID, i, posting.AccountID, posting.Amount.Currency(), posting.Amount.MinorUnits())
		if err != nil {
			return fmt.Errorf("insert posting %d for transaction %q: %w", i, transaction.ID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit ledger transaction %q: %w", transaction.ID, err)
	}
	return nil
}

// LoadTransactions restores every transaction and its postings in stable order.
// Call this during startup before accepting ledger requests.
func (s *PostgresStore) LoadTransactions(ctx context.Context) ([]ledger.Transaction, error) {
	if s == nil || s.db == nil {
		return nil, ErrNilDB
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT t.id, t.idempotency_key, p.posting_index, p.account_id, p.currency, p.amount_minor_units
		FROM ledger_transactions t
		LEFT JOIN ledger_postings p ON p.transaction_id = t.id
		ORDER BY t.created_at, t.id, p.posting_index`)
	if err != nil {
		return nil, fmt.Errorf("query persisted ledger transactions: %w", err)
	}
	defer rows.Close()
	transactions := make([]ledger.Transaction, 0)
	index := make(map[string]int)
	for rows.Next() {
		var id, key string
		var postingIndex, minorUnits sql.NullInt64
		var account, currency sql.NullString
		if err := rows.Scan(&id, &key, &postingIndex, &account, &currency, &minorUnits); err != nil {
			return nil, fmt.Errorf("scan persisted ledger transaction: %w", err)
		}
		position, ok := index[id]
		if !ok {
			position = len(transactions)
			index[id] = position
			transactions = append(transactions, ledger.Transaction{ID: id, IdempotencyKey: key})
		} else if transactions[position].IdempotencyKey != key {
			return nil, fmt.Errorf("persisted transaction %q has inconsistent idempotency key", id)
		}
		if !postingIndex.Valid {
			continue
		}
		if !account.Valid || !currency.Valid || !minorUnits.Valid {
			return nil, fmt.Errorf("persisted transaction %q contains an incomplete posting", id)
		}
		amount, err := clearing.NewAmount(strings.TrimSpace(currency.String), minorUnits.Int64)
		if err != nil {
			return nil, fmt.Errorf("restore transaction %q posting currency: %w", id, err)
		}
		transactions[position].Postings = append(transactions[position].Postings,
			ledger.Posting{AccountID: account.String, Amount: amount})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate persisted ledger transactions: %w", err)
	}
	return transactions, nil
}

// FindTransactionByIdempotencyKey returns the original persisted transaction.
func (s *PostgresStore) FindTransactionByIdempotencyKey(ctx context.Context, key string) (ledger.Transaction, error) {
	if s == nil || s.db == nil {
		return ledger.Transaction{}, ErrNilDB
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return ledger.Transaction{}, ledger.ErrEmptyIdempotencyKey
	}
	var id string
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM ledger_transactions WHERE idempotency_key = $1`, key).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ledger.Transaction{}, ErrTransactionNotFound
	}
	if err != nil {
		return ledger.Transaction{}, fmt.Errorf("find ledger transaction by idempotency key: %w", err)
	}
	transactions, err := s.loadTransactionByID(ctx, id)
	if err != nil {
		return ledger.Transaction{}, err
	}
	return transactions, nil
}

func (s *PostgresStore) loadTransactionByID(ctx context.Context, id string) (ledger.Transaction, error) {
	var transaction ledger.Transaction
	transaction.ID = id
	err := s.db.QueryRowContext(ctx,
		`SELECT idempotency_key FROM ledger_transactions WHERE id = $1`, id).Scan(&transaction.IdempotencyKey)
	if errors.Is(err, sql.ErrNoRows) {
		return ledger.Transaction{}, ErrTransactionNotFound
	}
	if err != nil {
		return ledger.Transaction{}, fmt.Errorf("load ledger transaction %q: %w", id, err)
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT account_id, currency, amount_minor_units FROM ledger_postings
		WHERE transaction_id = $1 ORDER BY posting_index`, id)
	if err != nil {
		return ledger.Transaction{}, fmt.Errorf("load postings for transaction %q: %w", id, err)
	}
	defer rows.Close()
	for rows.Next() {
		var account, currency string
		var minorUnits int64
		if err := rows.Scan(&account, &currency, &minorUnits); err != nil {
			return ledger.Transaction{}, fmt.Errorf("scan posting for transaction %q: %w", id, err)
		}
		amount, err := clearing.NewAmount(strings.TrimSpace(currency), minorUnits)
		if err != nil {
			return ledger.Transaction{}, fmt.Errorf("restore transaction %q posting currency: %w", id, err)
		}
		transaction.Postings = append(transaction.Postings, ledger.Posting{AccountID: account, Amount: amount})
	}
	if err := rows.Err(); err != nil {
		return ledger.Transaction{}, fmt.Errorf("iterate postings for transaction %q: %w", id, err)
	}
	return transaction, nil
}
