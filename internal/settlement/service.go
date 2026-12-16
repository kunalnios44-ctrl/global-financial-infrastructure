// Package settlement builds auditable batches and records externally confirmed settlement.
package settlement

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/kunalnios44-ctrl/nordic-clearing-engine/internal/clearing"
)

var (
	ErrEmptyIdempotencyKey        = errors.New("settlement idempotency key must not be empty")
	ErrInvalidEntry               = errors.New("settlement entry must identify a payment and ledger transaction with a positive amount")
	ErrDuplicatePayment           = errors.New("payment appears more than once in settlement batch")
	ErrDuplicateLedgerTransaction = errors.New("ledger transaction appears more than once in settlement batch")
	ErrServiceUnavailable         = errors.New("settlement service is unavailable")
	ErrBatchNotFound              = errors.New("settlement batch not found")
	ErrInvalidReference           = errors.New("external settlement reference must not be empty")
	ErrSettlementConflict         = errors.New("batch was already settled with a different external reference")
	ErrBatchIDExhausted            = errors.New("settlement batch ID space exhausted")
)

type Status string

const (
	StatusPending Status = "pending"
	StatusSettled Status = "settled"
)

type Entry struct {
	PaymentID           string
	LedgerTransactionID string
	Amount              clearing.Amount
}

type Batch struct {
	ID                string
	IdempotencyKey    string
	Entries           []Entry
	Totals            map[string]int64
	Status            Status
	ExternalReference string
}

type Service struct {
	mu          sync.Mutex
	nextID      uint64
	batches     map[string]Batch
	idempotency map[string]string
}

func NewService() *Service {
	return &Service{batches: make(map[string]Batch), idempotency: make(map[string]string)}
}

// CreateBatch validates and snapshots a batch. Replays return the original batch;
// reusing a key for different entries is rejected.
func (s *Service) CreateBatch(key string, entries []Entry) (Batch, error) {
	if s == nil {
		return Batch{}, ErrServiceUnavailable
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return Batch{}, ErrEmptyIdempotencyKey
	}
	normalized, totals, err := validateEntries(entries)
	if err != nil {
		return Batch{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if id, ok := s.idempotency[key]; ok {
		existing, exists := s.batches[id]
		if !exists {
			return Batch{}, fmt.Errorf("settlement idempotency index is inconsistent for key %q", key)
		}
		if !sameEntries(existing.Entries, normalized) {
			return Batch{}, ErrSettlementConflict
		}
		return cloneBatch(existing), nil
	}
	if s.nextID == math.MaxUint64 {
		return Batch{}, ErrBatchIDExhausted
	}
	s.nextID++
	batch := Batch{
		ID: fmt.Sprintf("stl-%012d", s.nextID), IdempotencyKey: key,
		Entries: normalized, Totals: totals, Status: StatusPending,
	}
	if s.batches == nil {
		s.batches = make(map[string]Batch)
	}
	if s.idempotency == nil {
		s.idempotency = make(map[string]string)
	}
	s.batches[batch.ID] = batch
	s.idempotency[key] = batch.ID
	return cloneBatch(batch), nil
}

// MarkSettled records the external network's confirmation reference. Repeating
// the same confirmation is safe; a different reference cannot overwrite it.
func (s *Service) MarkSettled(batchID, externalReference string) (Batch, error) {
	if s == nil {
		return Batch{}, ErrBatchNotFound
	}
	batchID = strings.TrimSpace(batchID)
	externalReference = strings.TrimSpace(externalReference)
	if externalReference == "" {
		return Batch{}, ErrInvalidReference
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	batch, ok := s.batches[batchID]
	if !ok {
		return Batch{}, ErrBatchNotFound
	}
	if batch.Status == StatusSettled {
		if batch.ExternalReference != externalReference {
			return Batch{}, ErrSettlementConflict
		}
		return cloneBatch(batch), nil
	}
	batch.Status = StatusSettled
	batch.ExternalReference = externalReference
	s.batches[batchID] = batch
	return cloneBatch(batch), nil
}

func (s *Service) GetBatch(batchID string) (Batch, error) {
	if s == nil {
		return Batch{}, ErrBatchNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	batch, ok := s.batches[strings.TrimSpace(batchID)]
	if !ok {
		return Batch{}, ErrBatchNotFound
	}
	return cloneBatch(batch), nil
}

func validateEntries(entries []Entry) ([]Entry, map[string]int64, error) {
	if len(entries) == 0 {
		return nil, nil, fmt.Errorf("%w: at least one entry is required", ErrInvalidEntry)
	}
	normalized := make([]Entry, len(entries))
	totals := make(map[string]clearing.Amount, len(entries))
	seen := make(map[string]struct{}, len(entries))
	seenTransactions := make(map[string]struct{}, len(entries))
	for i, entry := range entries {
		entry.PaymentID = strings.TrimSpace(entry.PaymentID)
		entry.LedgerTransactionID = strings.TrimSpace(entry.LedgerTransactionID)
		if entry.PaymentID == "" || entry.LedgerTransactionID == "" || entry.Amount.MinorUnits() <= 0 {
			return nil, nil, ErrInvalidEntry
		}
		if _, err := clearing.NewAmount(entry.Amount.Currency(), entry.Amount.MinorUnits()); err != nil {
			return nil, nil, fmt.Errorf("%w: invalid currency or amount", ErrInvalidEntry)
		}
		if _, ok := seen[entry.PaymentID]; ok {
			return nil, nil, ErrDuplicatePayment
		}
		seen[entry.PaymentID] = struct{}{}
		if _, ok := seenTransactions[entry.LedgerTransactionID]; ok {
			return nil, nil, ErrDuplicateLedgerTransaction
		}
		seenTransactions[entry.LedgerTransactionID] = struct{}{}
		total, ok := totals[entry.Amount.Currency()]
		if !ok {
			total, _ = clearing.NewAmount(entry.Amount.Currency(), 0)
		}
		total, err := total.Add(entry.Amount)
		if err != nil {
			return nil, nil, fmt.Errorf("aggregate %s settlement total: %w", entry.Amount.Currency(), err)
		}
		totals[entry.Amount.Currency()] = total
		normalized[i] = entry
	}
	minorTotals := make(map[string]int64, len(totals))
	for currency, total := range totals {
		minorTotals[currency] = total.MinorUnits()
	}
	return normalized, minorTotals, nil
}

func sameEntries(a, b []Entry) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].PaymentID != b[i].PaymentID ||
			a[i].LedgerTransactionID != b[i].LedgerTransactionID ||
			a[i].Amount.Currency() != b[i].Amount.Currency() ||
			a[i].Amount.MinorUnits() != b[i].Amount.MinorUnits() {
			return false
		}
	}
	return true
}

func cloneBatch(batch Batch) Batch {
	batch.Entries = append([]Entry(nil), batch.Entries...)
	totals := make(map[string]int64, len(batch.Totals))
	for currency, total := range batch.Totals {
		totals[currency] = total
	}
	batch.Totals = totals
	return batch
}
