// Package clearing contains the core value types used by the clearing engine.
package clearing

import (
	"errors"
	"fmt"
	"math"
)

var (
	ErrInvalidCurrency  = errors.New("currency must be a three-letter uppercase ISO code")
	ErrCurrencyMismatch = errors.New("cannot combine amounts with different currencies")
	ErrAmountOverflow   = errors.New("amount arithmetic overflow")
)

// Amount stores a monetary value as integer minor units to avoid floating-point
// rounding errors. The currency is an ISO 4217 alphabetic code.
type Amount struct {
	currency   string
	minorUnits int64
}

// NewAmount constructs an amount after validating its currency code.
func NewAmount(currency string, minorUnits int64) (Amount, error) {
	if len(currency) != 3 {
		return Amount{}, ErrInvalidCurrency
	}
	for _, r := range currency {
		if r < 'A' || r > 'Z' {
			return Amount{}, ErrInvalidCurrency
		}
	}
	return Amount{currency: currency, minorUnits: minorUnits}, nil
}

// Currency returns the ISO currency code.
func (a Amount) Currency() string {
	return a.currency
}

// MinorUnits returns the signed amount in the currency's minor unit.
func (a Amount) MinorUnits() int64 {
	return a.minorUnits
}

// Add combines two amounts in the same currency and rejects int64 overflow.
func (a Amount) Add(other Amount) (Amount, error) {
	if a.currency != other.currency {
		return Amount{}, fmt.Errorf("%w: %s and %s", ErrCurrencyMismatch, a.currency, other.currency)
	}
	if (other.minorUnits > 0 && a.minorUnits > math.MaxInt64-other.minorUnits) ||
		(other.minorUnits < 0 && a.minorUnits < math.MinInt64-other.minorUnits) {
		return Amount{}, ErrAmountOverflow
	}
	return Amount{
		currency:   a.currency,
		minorUnits: a.minorUnits + other.minorUnits,
	}, nil
}
