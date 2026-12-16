package payment

import (
	"errors"
	"sync"
	"testing"

	"github.com/kunalnios44-ctrl/nordic-clearing-engine/internal/clearing"
	"github.com/kunalnios44-ctrl/nordic-clearing-engine/internal/ledger"
)

func mustAmount(t *testing.T, currency string, minorUnits int64) clearing.Amount {
	t.Helper()
	amount, err := clearing.NewAmount(currency, minorUnits)
	if err != nil {
		t.Fatalf("NewAmount() error = %v", err)
	}
	return amount
}

func TestCreatePostsBalancedPayment(t *testing.T) {
	service := NewService(ledger.NewService())
	got, err := service.Create("payment-001", " customer:1001 ", "merchant:2001", mustAmount(t, "SEK", 12500))
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if got.LedgerTransactionID != "txn-000000000001" {
		t.Fatalf("ledger transaction ID = %q", got.LedgerTransactionID)
	}
	if got.PayerAccountID != "customer:1001" || got.PayeeAccountID != "merchant:2001" {
		t.Fatalf("accounts = %q -> %q", got.PayerAccountID, got.PayeeAccountID)
	}
	if got.Amount.Currency() != "SEK" || got.Amount.MinorUnits() != 12500 {
		t.Fatalf("amount = %s %d", got.Amount.Currency(), got.Amount.MinorUnits())
	}
}

func TestCreateSupportsNordicAndEuroCurrencies(t *testing.T) {
	for _, currency := range []string{"SEK", "DKK", "EUR"} {
		t.Run(currency, func(t *testing.T) {
			_, err := NewService(ledger.NewService()).Create("payment-"+currency, "payer", "payee", mustAmount(t, currency, 1))
			if err != nil {
				t.Fatalf("Create() error = %v", err)
			}
		})
	}
}

func TestCreateRejectsInvalidAccounts(t *testing.T) {
	service := NewService(ledger.NewService())
	amount := mustAmount(t, "EUR", 100)
	tests := []struct {
		name  string
		payer string
		payee string
	}{
		{name: "blank payer", payer: " ", payee: "payee"},
		{name: "blank payee", payer: "payer", payee: " "},
		{name: "same account", payer: "same", payee: "same"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.Create("invalid-account-"+test.name, test.payer, test.payee, amount)
			if !errors.Is(err, ErrInvalidAccount) {
				t.Fatalf("Create() error = %v, want %v", err, ErrInvalidAccount)
			}
		})
	}
}

func TestCreateRejectsInvalidAmounts(t *testing.T) {
	service := NewService(ledger.NewService())
	if _, err := clearing.NewAmount("eur", 100); !errors.Is(err, clearing.ErrInvalidCurrency) {
		t.Fatalf("NewAmount() error = %v, want %v", err, clearing.ErrInvalidCurrency)
	}

	amounts := []clearing.Amount{
		mustAmount(t, "EUR", 0),
		mustAmount(t, "EUR", -1),
		{},
	}
	for i, amount := range amounts {
		if _, err := service.Create("invalid-amount", "payer", "payee", amount); !errors.Is(err, ErrInvalidAmount) {
			t.Errorf("case %d: Create() error = %v, want %v", i, err, ErrInvalidAmount)
		}
	}
}

func TestCreateReturnsLedgerIdempotentResult(t *testing.T) {
	service := NewService(ledger.NewService())
	amount := mustAmount(t, "DKK", 2500)
	first, err := service.Create("retry-001", "payer", "payee", amount)
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.Create("retry-001", "payer", "payee", amount)
	if err != nil {
		t.Fatal(err)
	}
	if first.LedgerTransactionID != second.LedgerTransactionID {
		t.Fatalf("retry IDs = %q and %q", first.LedgerTransactionID, second.LedgerTransactionID)
	}
}

func TestCreateRejectsIdempotencyKeyReusedForDifferentPayment(t *testing.T) {
	service := NewService(ledger.NewService())
	if _, err := service.Create("retry-conflict", "payer", "payee", mustAmount(t, "EUR", 100)); err != nil {
		t.Fatal(err)
	}
	_, err := service.Create("retry-conflict", "payer", "payee", mustAmount(t, "EUR", 200))
	if !errors.Is(err, ledger.ErrIdempotencyConflict) {
		t.Fatalf("Create() error = %v, want %v", err, ledger.ErrIdempotencyConflict)
	}
}

func TestCreateRequiresLedger(t *testing.T) {
	amount := mustAmount(t, "EUR", 100)
	if _, err := NewService(nil).Create("key", "payer", "payee", amount); !errors.Is(err, ErrLedgerUnavailable) {
		t.Fatalf("Create() error = %v, want %v", err, ErrLedgerUnavailable)
	}
	var service *Service
	if _, err := service.Create("key", "payer", "payee", amount); !errors.Is(err, ErrLedgerUnavailable) {
		t.Fatalf("nil service Create() error = %v, want %v", err, ErrLedgerUnavailable)
	}
}

func TestConcurrentRetriesCreateOneLedgerTransaction(t *testing.T) {
	service := NewService(ledger.NewService())
	amount := mustAmount(t, "EUR", 12345)
	const workers = 24
	ids := make(chan string, workers)
	errs := make(chan error, workers)
	var group sync.WaitGroup
	group.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer group.Done()
			payment, err := service.Create("concurrent-payment", "payer", "payee", amount)
			if err != nil {
				errs <- err
				return
			}
			ids <- payment.LedgerTransactionID
		}()
	}
	group.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Errorf("Create() error = %v", err)
	}
	var firstID string
	for id := range ids {
		if firstID == "" {
			firstID = id
		} else if id != firstID {
			t.Errorf("concurrent retries returned %q and %q", firstID, id)
		}
	}
}
