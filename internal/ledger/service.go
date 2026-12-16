// Package ledger implements the clearing engine's in-memory double-entry journal.
package ledger

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/kunalnios44-ctrl/nordic-clearing-engine/internal/clearing"
)

var (\n\tErrEmptyIdempotencyKey    = errors.New("idempotency key must not be empty")\n\tErrInvalidPosting         = errors.New("posting must have an account and a non-zero amount")\n\tErrUnbalancedTransaction  = errors.New("transaction postings must balance to zero per currency")\n\tErrIdempotencyConflict    = errors.New("idempotency key was already used for a different transaction")\n\tErrTransactionIDExhausted = errors.New("ledger transaction ID space exhausted")\n)

// Posting is a signed ledger movement in integer minor units.
// Negative values debit an account; positive values credit an account.
type Posting struct {
	AccountID string
	Amount    clearing.Amount
}

// Transaction is an immutable snapshot of a successfully posted journal entry.
type Transaction struct {
	ID             string
	IdempotencyKey string
	Postings       []Posting
}

// Service validates and records balanced transactions.
//
// This implementation is intentionally in-memory: it is useful for domain
// behaviour and tests, but it does not provide durable storage across restarts.
// Use a persistent repository for production durability.
type Service struct {
	mu             sync.Mutex
	nextID         uint64
	transactions   map[string]Transaction
	idempotencyKey map[string]string
}

// NewService constructs an empty in-memory ledger service.
func NewService() *Service {
	return &Service{
		transactions:   make(map[string]Transaction),
		idempotencyKey: make(map[string]string),
	}
}

// Post atomically records a balanced transaction. Repeating the same
// idempotency key and postings returns the original transaction. Keys are
// trimmed before lookup so surrounding whitespace cannot create aliases.
// Reusing a key for different postings is rejected.
func (s *Service) Post(idempotencyKey string, postings []Posting) (Transaction, error) {
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if idempotencyKey == "" {
		return Transaction{}, ErrEmptyIdempotencyKey
	}
	if err := validatePostings(postings); err != nil {
		return Transaction{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if existingID, ok := s.idempotencyKey[idempotencyKey]; ok {
		existing, exists := s.transactions[existingID]
		if !exists {
			return Transaction{}, fmt.Errorf("ledger idempotency index is inconsistent for key %q", idempotencyKey)
		}
		if !samePostings(existing.Postings, postings) {
			return Transaction{}, ErrIdempotencyConflict
		}
		return cloneTransaction(existing), nil
	}

	if s.nextID == math.MaxUint64 {
		return Transaction{}, ErrTransactionIDExhausted
	}

	s.nextID++
	id := fmt.Sprintf("txn-%012d", s.nextID)
	transaction := Transaction{
		ID:             id,
		IdempotencyKey: idempotencyKey,
		Postings:       append([]Posting(nil), postings...),
	}

	// Support the zero value as well as instances created by NewService.
	if s.transactions == nil {
		s.transactions = make(map[string]Transaction)
	}
	if s.idempotencyKey == nil {
		s.idempotencyKey = make(map[string]string)
	}
	s.transactions[id] = transaction
	s.idempotencyKey[idempotencyKey] = id

	return cloneTransaction(transaction), nil
}

func validatePostings(postings []Posting) error {
	if len(postings) < 2 {
		return fmt.Errorf("%w: at least two postings are required", ErrInvalidPosting)
	}

	type accountCurrency struct {
		accountID string
		currency  string
	}

	totals := make(map[string]clearing.Amount)
	seenAccounts := make(map[accountCurrency]struct{}, len(postings))

	for _, posting := range postings {
		if strings.TrimSpace(posting.AccountID) == "" || posting.Amount.MinorUnits() == 0 {
			return ErrInvalidPosting
		}

		currency := posting.Amount.Currency()
		amount, err := clearing.NewAmount(currency, posting.Amount.MinorUnits())
		if err != nil {
			return fmt.Errorf("%w: invalid monetary amount: %v", ErrInvalidPosting, err)
		}

		key := accountCurrency{accountID: posting.AccountID, currency: currency}
		if _, exists := seenAccounts[key]; exists {
			return fmt.Errorf("%w: duplicate account and currency posting", ErrInvalidPosting)
		}
		seenAccounts[key] = struct{}{}

		total, exists := totals[currency]
		if !exists {
			total, _ = clearing.NewAmount(currency, 0)
		}
		total, err = total.Add(amount)
		if err != nil {
			return fmt.Errorf("sum %s postings: %w", currency, err)
		}
		totals[currency] = total
	}

	for currency, total := range totals {
		if total.MinorUnits() != 0 {
			return fmt.Errorf("%w: %s totals %d minor units", ErrUnbalancedTransaction, currency, total.MinorUnits())
		}
	}
	return nil
}

func samePostings(left, right []Posting) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i].AccountID != right[i].AccountID ||
			left[i].Amount.Currency() != right[i].Amount.Currency() ||
			left[i].Amount.MinorUnits() != right[i].Amount.MinorUnits() {
			return false
		}
	}
	return true
}

func cloneTransaction(transaction Transaction) Transaction {
	transaction.Postings = append([]Posting(nil), transaction.Postings...)
	return transaction
}
