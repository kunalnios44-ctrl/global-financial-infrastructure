package settlement

import (
	"errors"
	"math"
	"sync"
	"testing"

	"github.com/kunalnios44-ctrl/nordic-clearing-engine/internal/clearing"
)

func money(t *testing.T, currency string, units int64) clearing.Amount {
	t.Helper()
	a, err := clearing.NewAmount(currency, units)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func entries(t *testing.T) []Entry {
	t.Helper()
	return []Entry{
		{PaymentID: "pay-1", LedgerTransactionID: "txn-1", Amount: money(t, "DKK", 1250)},
		{PaymentID: "pay-2", LedgerTransactionID: "txn-2", Amount: money(t, "EUR", 2500)},
		{PaymentID: "pay-3", LedgerTransactionID: "txn-3", Amount: money(t, "DKK", 750)},
	}
}

func TestCreateBatchAggregatesCurrencies(t *testing.T) {
	b, err := NewService().CreateBatch("batch-1", entries(t))
	if err != nil {
		t.Fatal(err)
	}
	if b.ID != "stl-000000000001" || b.Status != StatusPending {
		t.Fatalf("unexpected batch: %+v", b)
	}
	if b.Totals["DKK"] != 2000 || b.Totals["EUR"] != 2500 {
		t.Fatalf("totals = %#v", b.Totals)
	}
}

func TestCreateBatchIdempotency(t *testing.T) {
	s := NewService()
	first, err := s.CreateBatch(" key ", entries(t))
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.CreateBatch("key", entries(t))
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID {
		t.Fatalf("IDs differ: %s, %s", first.ID, second.ID)
	}
	changed := entries(t)
	changed[0].Amount = money(t, "DKK", 1251)
	if _, err = s.CreateBatch("key", changed); !errors.Is(err, ErrSettlementConflict) {
		t.Fatalf("error = %v", err)
	}
}

func TestCreateBatchRejectsInvalidAndDuplicateEntries(t *testing.T) {
	tests := []struct {
		name    string
		entries []Entry
		want    error
	}{
		{"empty", nil, ErrInvalidEntry},
		{"blank payment", []Entry{{LedgerTransactionID: "txn", Amount: money(t, "EUR", 1)}}, ErrInvalidEntry},
		{"zero amount", []Entry{{PaymentID: "p", LedgerTransactionID: "txn", Amount: money(t, "EUR", 0)}}, ErrInvalidEntry},
		{"duplicate payment", []Entry{{PaymentID: "p", LedgerTransactionID: "txn-1", Amount: money(t, "EUR", 1)}, {PaymentID: "p", LedgerTransactionID: "txn-2", Amount: money(t, "EUR", 2)}}, ErrDuplicatePayment},
		{"duplicate ledger transaction", []Entry{{PaymentID: "p1", LedgerTransactionID: "txn", Amount: money(t, "EUR", 1)}, {PaymentID: "p2", LedgerTransactionID: "txn", Amount: money(t, "EUR", 2)}}, ErrDuplicateLedgerTransaction},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := NewService().CreateBatch("key", tt.entries); !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestCreateBatchRejectsAggregateOverflow(t *testing.T) {
	input := []Entry{
		{PaymentID: "p1", LedgerTransactionID: "t1", Amount: money(t, "EUR", math.MaxInt64)},
		{PaymentID: "p2", LedgerTransactionID: "t2", Amount: money(t, "EUR", 1)},
	}
	if _, err := NewService().CreateBatch("overflow", input); !errors.Is(err, clearing.ErrAmountOverflow) {
		t.Fatalf("error = %v", err)
	}
}

func TestMarkSettledIsIdempotentAndImmutable(t *testing.T) {
	s := NewService()
	b, err := s.CreateBatch("key", entries(t))
	if err != nil {
		t.Fatal(err)
	}
	settled, err := s.MarkSettled(b.ID, "network-ref-123")
	if err != nil {
		t.Fatal(err)
	}
	replay, err := s.MarkSettled(b.ID, "network-ref-123")
	if err != nil {
		t.Fatal(err)
	}
	if settled.Status != StatusSettled || replay.ExternalReference != "network-ref-123" {
		t.Fatalf("unexpected settled batch: %+v", replay)
	}
	if _, err = s.MarkSettled(b.ID, "different-ref"); !errors.Is(err, ErrSettlementConflict) {
		t.Fatalf("error = %v", err)
	}
}

func TestMarkSettledRejectsUnknownBatchAndBlankReference(t *testing.T) {
	s := NewService()
	if _, err := s.MarkSettled("missing", "ref"); !errors.Is(err, ErrBatchNotFound) {
		t.Fatalf("error = %v", err)
	}
	b, err := s.CreateBatch("key", entries(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.MarkSettled(b.ID, " "); !errors.Is(err, ErrInvalidReference) {
		t.Fatalf("error = %v", err)
	}
}

func TestReturnedBatchCannotMutateStoredSnapshot(t *testing.T) {
	s := NewService()
	b, err := s.CreateBatch("key", entries(t))
	if err != nil {
		t.Fatal(err)
	}
	b.Entries[0].PaymentID = "tampered"
	b.Totals["DKK"] = 0
	got, err := s.GetBatch(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Entries[0].PaymentID != "pay-1" || got.Totals["DKK"] != 2000 {
		t.Fatalf("stored batch mutated: %+v", got)
	}
}

func TestConcurrentBatchRetriesCreateOneBatch(t *testing.T) {
	s := NewService()
	input := entries(t)
	const n = 32
	ids := make(chan string, n)
	errs := make(chan error, n)
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			b, err := s.CreateBatch("concurrent", input)
			if err != nil {
				errs <- err
				return
			}
			ids <- b.ID
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Errorf("CreateBatch error: %v", err)
	}
	var id string
	for got := range ids {
		if id == "" {
			id = got
		} else if id != got {
			t.Errorf("IDs differ: %s and %s", id, got)
		}
	}
}

func TestConcurrentSettlementConfirmation(t *testing.T) {
	s := NewService()
	b, err := s.CreateBatch("key", entries(t))
	if err != nil {
		t.Fatal(err)
	}
	const n = 20
	var wg sync.WaitGroup
	errs := make(chan error, n)
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			_, err := s.MarkSettled(b.ID, "bank-confirmation")
			if err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("MarkSettled error: %v", err)
	}
	got, err := s.GetBatch(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusSettled {
		t.Fatalf("status = %s", got.Status)
	}
}

func TestZeroValueService(t *testing.T) {
	var s Service
	if _, err := s.CreateBatch("key", entries(t)); err != nil {
		t.Fatalf("zero-value service: %v", err)
	}
}

func TestCreateBatchRejectsBlankIdempotencyKey(t *testing.T) {
	if _, err := NewService().CreateBatch("  ", entries(t)); !errors.Is(err, ErrEmptyIdempotencyKey) {
		t.Fatalf("error = %v, want %v", err, ErrEmptyIdempotencyKey)
	}
}

func TestCreateBatchRejectsNilService(t *testing.T) {
	var service *Service
	if _, err := service.CreateBatch("key", entries(t)); !errors.Is(err, ErrServiceUnavailable) {
		t.Fatalf("error = %v, want %v", err, ErrServiceUnavailable)
	}
}

func TestCreateBatchRejectsIDExhaustion(t *testing.T) {
	service := NewService()
	service.nextID = math.MaxUint64
	if _, err := service.CreateBatch("key", entries(t)); !errors.Is(err, ErrBatchIDExhausted) {
		t.Fatalf("error = %v, want %v", err, ErrBatchIDExhausted)
	}
}
