package ledger

import (
	"errors"
	"sync"
	"testing"

	"github.com/kunalnios44-ctrl/nordic-clearing-engine/internal/clearing"
)

func amount(t *testing.T, currency string, units int64) clearing.Amount {
	t.Helper()
	value, err := clearing.NewAmount(currency, units)
	if err != nil {
		t.Fatalf("NewAmount(%q, %d): %v", currency, units, err)
	}
	return value
}

func balancedEUR(t *testing.T) []Posting {
	t.Helper()
	return []Posting{
		{AccountID: "customer:1001", Amount: amount(t, "EUR", -1250)},
		{AccountID: "clearing:eur", Amount: amount(t, "EUR", 1250)},
	}
}

func TestPostRecordsBalancedTransaction(t *testing.T) {
	got, err := NewService().Post("payment-001", balancedEUR(t))
	if err != nil {
		t.Fatalf("Post() error = %v", err)
	}
	if got.ID != "txn-000000000001" {
		t.Fatalf("transaction ID = %q", got.ID)
	}
	if got.IdempotencyKey != "payment-001" {
		t.Fatalf("idempotency key = %q", got.IdempotencyKey)
	}
	if len(got.Postings) != 2 {
		t.Fatalf("postings count = %d, want 2", len(got.Postings))
	}
}

func TestPostRejectsUnbalancedTransaction(t *testing.T) {
	postings := []Posting{
		{AccountID: "customer:1001", Amount: amount(t, "EUR", -1250)},
		{AccountID: "clearing:eur", Amount: amount(t, "EUR", 1249)},
	}
	_, err := NewService().Post("payment-unbalanced", postings)
	if !errors.Is(err, ErrUnbalancedTransaction) {
		t.Fatalf("Post() error = %v, want %v", err, ErrUnbalancedTransaction)
	}
}

func TestPostRequiresAtLeastTwoValidPostings(t *testing.T) {
	tests := []struct {
		name     string
		postings []Posting
	}{
		{name: "no postings"},
		{name: "one posting", postings: []Posting{{AccountID: "customer:1", Amount: amount(t, "EUR", 100)}}},
		{name: "blank account", postings: []Posting{
			{Amount: amount(t, "EUR", -100)},
			{AccountID: "clearing", Amount: amount(t, "EUR", 100)},
		}},
		{name: "zero amount", postings: []Posting{
			{AccountID: "customer", Amount: amount(t, "EUR", 0)},
			{AccountID: "clearing", Amount: amount(t, "EUR", 0)},
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewService().Post("invalid-"+test.name, test.postings)
			if !errors.Is(err, ErrInvalidPosting) {
				t.Fatalf("Post() error = %v, want %v", err, ErrInvalidPosting)
			}
		})
	}
}

func TestPostBalancesEachCurrencyIndependently(t *testing.T) {
	postings := []Posting{
		{AccountID: "customer:1", Amount: amount(t, "DKK", -100)},
		{AccountID: "clearing:dkk", Amount: amount(t, "DKK", 100)},
		{AccountID: "customer:2", Amount: amount(t, "EUR", -200)},
		{AccountID: "clearing:eur", Amount: amount(t, "EUR", 200)},
	}
	if _, err := NewService().Post("multi-currency-001", postings); err != nil {
		t.Fatalf("Post() error = %v", err)
	}
}

func TestPostIdempotencyReturnsOriginalTransaction(t *testing.T) {
	service, postings := NewService(), balancedEUR(t)
	first, err := service.Post("payment-002", postings)
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.Post("payment-002", postings)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID {
		t.Fatalf("repeated request IDs = %q and %q", first.ID, second.ID)
	}
}

func TestPostRejectsIdempotencyKeyWithDifferentPayload(t *testing.T) {
	service := NewService()
	if _, err := service.Post("payment-003", balancedEUR(t)); err != nil {
		t.Fatal(err)
	}
	different := []Posting{
		{AccountID: "customer:1001", Amount: amount(t, "EUR", -1500)},
		{AccountID: "clearing:eur", Amount: amount(t, "EUR", 1500)},
	}
	_, err := service.Post("payment-003", different)
	if !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("Post() error = %v, want %v", err, ErrIdempotencyConflict)
	}
}

func TestPostRejectsBlankIdempotencyKey(t *testing.T) {
	_, err := NewService().Post("  ", balancedEUR(t))
	if !errors.Is(err, ErrEmptyIdempotencyKey) {
		t.Fatalf("Post() error = %v, want %v", err, ErrEmptyIdempotencyKey)
	}
}

func TestPostDoesNotExposeStoredPostingSlice(t *testing.T) {
	service, postings := NewService(), balancedEUR(t)
	first, err := service.Post("payment-004", postings)
	if err != nil {
		t.Fatal(err)
	}
	first.Postings[0].AccountID = "tampered"
	second, err := service.Post("payment-004", postings)
	if err != nil {
		t.Fatal(err)
	}
	if second.Postings[0].AccountID != "customer:1001" {
		t.Fatalf("stored account was mutated: %q", second.Postings[0].AccountID)
	}
}

func TestConcurrentRetriesCreateOneTransaction(t *testing.T) {
	service, postings := NewService(), balancedEUR(t)
	const workers = 32
	ids, errs := make(chan string, workers), make(chan error, workers)
	var group sync.WaitGroup
	group.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer group.Done()
			transaction, err := service.Post("payment-concurrent", postings)
			if err != nil {
				errs <- err
				return
			}
			ids <- transaction.ID
		}()
	}
	group.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Errorf("concurrent Post() error: %v", err)
	}
	var firstID string
	for id := range ids {
		if firstID == "" {
			firstID = id
		} else if id != firstID {
			t.Errorf("concurrent retries returned different IDs: %q and %q", firstID, id)
		}
	}
}


func TestPostNormalizesIdempotencyKeyWhitespace(t *testing.T) {
	service := NewService()
	first, err := service.Post("  payment-trimmed  ", balancedEUR(t))
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.Post("payment-trimmed", balancedEUR(t))
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID {
		t.Fatalf("normalized idempotency keys returned IDs %q and %q", first.ID, second.ID)
	}
	if first.IdempotencyKey != "payment-trimmed" {
		t.Fatalf("stored idempotency key = %q, want trimmed key", first.IdempotencyKey)
	}
}

func TestPostRejectsDuplicateAccountCurrencyPosting(t *testing.T) {
	postings := []Posting{
		{AccountID: "customer:1", Amount: amount(t, "EUR", -100)},
		{AccountID: "customer:1", Amount: amount(t, "EUR", 100)},
	}
	_, err := NewService().Post("duplicate-account", postings)
	if !errors.Is(err, ErrInvalidPosting) {
		t.Fatalf("Post() error = %v, want %v", err, ErrInvalidPosting)
	}
}

func TestZeroValueServiceCanPost(t *testing.T) {
	var service Service
	transaction, err := service.Post("zero-value-service", balancedEUR(t))
	if err != nil {
		t.Fatalf("zero-value Service.Post() error = %v", err)
	}
	if transaction.ID != "txn-000000000001" {
		t.Fatalf("transaction ID = %q, want first transaction ID", transaction.ID)
	}
}

func TestPostDoesNotConsumeIDWhenValidationFails(t *testing.T) {
	service := NewService()
	invalid := []Posting{
		{AccountID: "customer:1", Amount: amount(t, "EUR", -100)},
		{AccountID: "clearing:eur", Amount: amount(t, "EUR", 99)},
	}
	if _, err := service.Post("invalid-first", invalid); !errors.Is(err, ErrUnbalancedTransaction) {
		t.Fatalf("invalid Post() error = %v, want %v", err, ErrUnbalancedTransaction)
	}
	transaction, err := service.Post("valid-second", balancedEUR(t))
	if err != nil {
		t.Fatal(err)
	}
	if transaction.ID != "txn-000000000001" {
		t.Fatalf("first successful transaction ID = %q, want txn-000000000001", transaction.ID)
	}
}

func TestPostRejectsTransactionIDExhaustion(t *testing.T) {
	service := NewService()
	service.nextID = ^uint64(0)
	_, err := service.Post("id-space-exhausted", balancedEUR(t))
	if !errors.Is(err, ErrTransactionIDExhausted) {
		t.Fatalf("Post() error = %v, want %v", err, ErrTransactionIDExhausted)
	}
	if service.nextID != ^uint64(0) {
		t.Fatalf("transaction counter changed after exhaustion: %d", service.nextID)
	}
}
