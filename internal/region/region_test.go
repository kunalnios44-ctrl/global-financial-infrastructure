package region

import (
	"errors"
	"testing"
)

func TestLookupCountryAndCurrency(t *testing.T) {
	tests := []struct {
		country  string
		region   Code
		currency string
	}{
		{"US", UnitedStates, "USD"},
		{"DE", Europe, "EUR"},
		{"BG", Europe, "EUR"},
		{"GB", UnitedKingdom, "GBP"},
		{"SE", Nordic, "SEK"},
		{"DK", Nordic, "DKK"},
		{"NO", Nordic, "NOK"},
		{"IS", Nordic, "ISK"},
	}

	for _, test := range tests {
		t.Run(test.country, func(t *testing.T) {
			country, err := Lookup(test.country)
			if err != nil {
				t.Fatalf("Lookup() error = %v", err)
			}
			if country.Region != test.region || country.Currency != test.currency {
				t.Fatalf("Lookup() = %+v, want region %q and currency %q", country, test.region, test.currency)
			}
			if err := ValidateCurrency(test.country, test.currency); err != nil {
				t.Fatalf("ValidateCurrency() error = %v", err)
			}
		})
	}
}

func TestLookupRejectsUnsupportedCountry(t *testing.T) {
	if _, err := Lookup("IN"); !errors.Is(err, ErrUnsupportedCountry) {
		t.Fatalf("Lookup(IN) error = %v, want ErrUnsupportedCountry", err)
	}
}

func TestValidateCurrencyRejectsMismatch(t *testing.T) {
	if err := ValidateCurrency("GB", "EUR"); !errors.Is(err, ErrCurrencyMismatch) {
		t.Fatalf("ValidateCurrency(GB, EUR) error = %v, want ErrCurrencyMismatch", err)
	}
}

func TestLookupNormalizesCountryCode(t *testing.T) {
	country, err := Lookup(" gb ")
	if err != nil {
		t.Fatalf("Lookup() error = %v", err)
	}
	if country.Currency != "GBP" {
		t.Fatalf("currency = %q, want GBP", country.Currency)
	}
}

func TestCountriesReturnsIndependentSlice(t *testing.T) {
	first := Countries(UnitedStates)
	if len(first) != 1 {
		t.Fatalf("UnitedStates countries = %d, want 1", len(first))
	}
	first[0].Currency = "BAD"
	second := Countries(UnitedStates)
	if second[0].Currency != "USD" {
		t.Fatalf("mutating returned slice changed package data: %q", second[0].Currency)
	}
}
