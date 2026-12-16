// Package reconciliation compares internal clearing records with external statements.
package reconciliation

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/kunalnios44-ctrl/nordic-clearing-engine/internal/clearing"
)

var (
	ErrEmptyInput         = errors.New("reconciliation requires at least one record")
	ErrInvalidRecord      = errors.New("reconciliation record must have a reference, valid currency, and non-zero amount")
	ErrDuplicateReference = errors.New("reconciliation side contains a duplicate reference")
)

// Record is a single monetary movement from an internal or external source.
// MinorUnits is signed and always uses the currency's integer minor unit.
type Record struct {
	Reference  string
	Currency   string
	MinorUnits int64
}

// Status describes the comparison result for one reference.
type Status string

const (
	StatusMatched          Status = "matched"
	StatusMissing          Status = "missing"
	StatusUnexpected       Status = "unexpected"
	StatusAmountMismatch   Status = "amount_mismatch"
	StatusCurrencyMismatch Status = "currency_mismatch"
)

// Difference contains both sides of a comparison. A zero-value side indicates
// that the reference was absent from that side; Status disambiguates absence.
type Difference struct {
	Reference          string
	Status             Status
	ExpectedCurrency   string
	ExpectedMinorUnits int64
	ActualCurrency     string
	ActualMinorUnits   int64
}

// Report is a deterministic reconciliation result.
type Report struct {
	Matched            int
	Missing            int
	Unexpected         int
	AmountMismatches   int
	CurrencyMismatches int
	Differences        []Difference
}

// Service is stateless and safe for concurrent use.
type Service struct{}

// NewService constructs a reconciliation service.
func NewService() *Service {
	return &Service{}
}

// Reconcile compares expected internal records with an external statement.
// References are trimmed, must be unique on each side, and results are sorted
// lexicographically by reference so repeated runs are deterministic.
func (s *Service) Reconcile(expected, actual []Record) (Report, error) {
	if s == nil {
		return Report{}, errors.New("reconciliation service is unavailable")
	}
	if len(expected) == 0 && len(actual) == 0 {
		return Report{}, ErrEmptyInput
	}

	expectedByReference, err := indexRecords(expected)
	if err != nil {
		return Report{}, fmt.Errorf("validate expected records: %w", err)
	}
	actualByReference, err := indexRecords(actual)
	if err != nil {
		return Report{}, fmt.Errorf("validate actual records: %w", err)
	}

	references := make(map[string]struct{}, len(expectedByReference)+len(actualByReference))
	for reference := range expectedByReference {
		references[reference] = struct{}{}
	}
	for reference := range actualByReference {
		references[reference] = struct{}{}
	}

	ordered := make([]string, 0, len(references))
	for reference := range references {
		ordered = append(ordered, reference)
	}
	sort.Strings(ordered)

	report := Report{Differences: make([]Difference, 0, len(ordered))}
	for _, reference := range ordered {
		expectedRecord, hasExpected := expectedByReference[reference]
		actualRecord, hasActual := actualByReference[reference]

		difference := Difference{Reference: reference}
		switch {
		case !hasActual:
			difference.Status = StatusMissing
			difference.ExpectedCurrency = expectedRecord.Currency
			difference.ExpectedMinorUnits = expectedRecord.MinorUnits
			report.Missing++
		case !hasExpected:
			difference.Status = StatusUnexpected
			difference.ActualCurrency = actualRecord.Currency
			difference.ActualMinorUnits = actualRecord.MinorUnits
			report.Unexpected++
		default:
			difference.ExpectedCurrency = expectedRecord.Currency
			difference.ExpectedMinorUnits = expectedRecord.MinorUnits
			difference.ActualCurrency = actualRecord.Currency
			difference.ActualMinorUnits = actualRecord.MinorUnits
			switch {
			case expectedRecord.Currency != actualRecord.Currency:
				difference.Status = StatusCurrencyMismatch
				report.CurrencyMismatches++
			case expectedRecord.MinorUnits != actualRecord.MinorUnits:
				difference.Status = StatusAmountMismatch
				report.AmountMismatches++
			default:
				difference.Status = StatusMatched
				report.Matched++
			}
		}
		report.Differences = append(report.Differences, difference)
	}
	return report, nil
}

func indexRecords(records []Record) (map[string]Record, error) {
	indexed := make(map[string]Record, len(records))
	for _, record := range records {
		record.Reference = strings.TrimSpace(record.Reference)
		if record.Reference == "" || record.MinorUnits == 0 {
			return nil, ErrInvalidRecord
		}
		if _, err := clearing.NewAmount(record.Currency, record.MinorUnits); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidRecord, err)
		}
		if _, exists := indexed[record.Reference]; exists {
			return nil, fmt.Errorf("%w: %q", ErrDuplicateReference, record.Reference)
		}
		indexed[record.Reference] = record
	}
	return indexed, nil
}
