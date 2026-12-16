package clearing

import (
	"errors"
	"math"
	"testing"
)

func TestNewAmount(t *testing.T) {
	tests := []struct {
		name     string
		currency string
		units    int64
		wantErr  bool
	}{
		{name: "valid euro", currency: "EUR", units: 1250},
		{name: "valid negative ledger entry", currency: "DKK", units: -250},
		{name: "lowercase rejected", currency: "eur", wantErr: true},
		{name: "wrong length rejected", currency: "EURO", wantErr: true},
		{name: "digits rejected", currency: "E1R", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewAmount(tt.currency, tt.units)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidCurrency) {
					t.Fatalf("NewAmount() error = %v, want %v", err, ErrInvalidCurrency)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewAmount() unexpected error: %v", err)
			}
			if got.Currency() != tt.currency || got.MinorUnits() != tt.units {
				t.Fatalf("NewAmount() = (%s, %d), want (%s, %d)", got.Currency(), got.MinorUnits(), tt.currency, tt.units)
			}
		})
	}
}

func TestAmountAdd(t *testing.T) {
	left, err := NewAmount("EUR", 1250)
	if err != nil {
		t.Fatal(err)
	}
	right, err := NewAmount("EUR", 275)
	if err != nil {
		t.Fatal(err)
	}

	got, err := left.Add(right)
	if err != nil {
		t.Fatalf("Add() unexpected error: %v", err)
	}
	if got.Currency() != "EUR" || got.MinorUnits() != 1525 {
		t.Fatalf("Add() = (%s, %d), want (EUR, 1525)", got.Currency(), got.MinorUnits())
	}
}

func TestAmountAddRejectsCurrencyMismatch(t *testing.T) {
	eur, _ := NewAmount("EUR", 100)
	dkk, _ := NewAmount("DKK", 100)

	_, err := eur.Add(dkk)
	if !errors.Is(err, ErrCurrencyMismatch) {
		t.Fatalf("Add() error = %v, want %v", err, ErrCurrencyMismatch)
	}
}

func TestAmountAddRejectsOverflow(t *testing.T) {
	max, _ := NewAmount("EUR", math.MaxInt64)
	one, _ := NewAmount("EUR", 1)

	_, err := max.Add(one)
	if !errors.Is(err, ErrAmountOverflow) {
		t.Fatalf("Add() error = %v, want %v", err, ErrAmountOverflow)
	}
}

func TestAmountAddSupportsNegativeLedgerEntries(t *testing.T) {
	credit, _ := NewAmount("EUR", 500)
	debit, _ := NewAmount("EUR", -200)

	got, err := credit.Add(debit)
	if err != nil {
		t.Fatalf("Add() unexpected error: %v", err)
	}
	if got.MinorUnits() != 300 {
		t.Fatalf("Add() minor units = %d, want 300", got.MinorUnits())
	}
}
