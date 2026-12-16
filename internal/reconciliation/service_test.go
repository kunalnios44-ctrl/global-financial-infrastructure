package reconciliation

import (
	"errors"
	"reflect"
	"sync"
	"testing"
)

func TestReconcileClassifiesEveryOutcome(t *testing.T) {
	expected := []Record{
		{Reference: "matched", Currency: "DKK", MinorUnits: 1250},
		{Reference: "amount", Currency: "SEK", MinorUnits: 200},
		{Reference: "currency", Currency: "EUR", MinorUnits: 300},
		{Reference: "missing", Currency: "EUR", MinorUnits: 400},
	}
	actual := []Record{
		{Reference: "matched", Currency: "DKK", MinorUnits: 1250},
		{Reference: "amount", Currency: "SEK", MinorUnits: 201},
		{Reference: "currency", Currency: "DKK", MinorUnits: 300},
		{Reference: "unexpected", Currency: "EUR", MinorUnits: 500},
	}

	got, err := NewService().Reconcile(expected, actual)
	if err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}
	if got.Matched != 1 || got.Missing != 1 || got.Unexpected != 1 ||
		got.AmountMismatches != 1 || got.CurrencyMismatches != 1 {
		t.Fatalf("unexpected summary: %+v", got)
	}
	wantReferences := []string{"amount", "currency", "matched", "missing", "unexpected"}
	wantStatuses := []Status{
		StatusAmountMismatch, StatusCurrencyMismatch, StatusMatched, StatusMissing, StatusUnexpected,
	}
	for i, difference := range got.Differences {
		if difference.Reference != wantReferences[i] || difference.Status != wantStatuses[i] {
			t.Errorf("difference[%d] = (%q, %q), want (%q, %q)",
				i, difference.Reference, difference.Status, wantReferences[i], wantStatuses[i])
		}
	}
}

func TestReconcileNormalizesReferencesAndSupportsSignedAmounts(t *testing.T) {
	expected := []Record{{Reference: " settlement-1 ", Currency: "EUR", MinorUnits: -250}}
	actual := []Record{{Reference: "settlement-1", Currency: "EUR", MinorUnits: -250}}

	got, err := NewService().Reconcile(expected, actual)
	if err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}
	if got.Matched != 1 || got.Differences[0].Reference != "settlement-1" {
		t.Fatalf("unexpected normalized result: %+v", got)
	}
}

func TestReconcileRejectsInvalidAndDuplicateRecords(t *testing.T) {
	tests := []struct {
		name     string
		expected []Record
		actual   []Record
		wantErr  error
	}{
		{name: "both sides empty", wantErr: ErrEmptyInput},
		{name: "blank reference", expected: []Record{{Currency: "EUR", MinorUnits: 1}}, wantErr: ErrInvalidRecord},
		{name: "zero amount", expected: []Record{{Reference: "ref", Currency: "EUR"}}, wantErr: ErrInvalidRecord},
		{name: "invalid currency", expected: []Record{{Reference: "ref", Currency: "eur", MinorUnits: 1}}, wantErr: ErrInvalidRecord},
		{name: "duplicate expected", expected: []Record{
			{Reference: "ref", Currency: "EUR", MinorUnits: 1},
			{Reference: "ref", Currency: "EUR", MinorUnits: 1},
		}, wantErr: ErrDuplicateReference},
		{name: "duplicate actual", actual: []Record{
			{Reference: "ref", Currency: "EUR", MinorUnits: 1},
			{Reference: "ref", Currency: "EUR", MinorUnits: 1},
		}, wantErr: ErrDuplicateReference},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewService().Reconcile(test.expected, test.actual)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("Reconcile() error = %v, want %v", err, test.wantErr)
			}
		})
	}
}

func TestReconcileDoesNotMutateInputsAndIsDeterministic(t *testing.T) {
	expected := []Record{
		{Reference: "z", Currency: "EUR", MinorUnits: 1},
		{Reference: "a", Currency: "EUR", MinorUnits: 2},
	}
	actual := []Record{
		{Reference: "a", Currency: "EUR", MinorUnits: 2},
		{Reference: "z", Currency: "EUR", MinorUnits: 1},
	}
	expectedBefore := append([]Record(nil), expected...)
	actualBefore := append([]Record(nil), actual...)

	service := NewService()
	first, err := service.Reconcile(expected, actual)
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.Reconcile(expected, actual)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("repeated reports differ: first=%+v second=%+v", first, second)
	}
	if !reflect.DeepEqual(expected, expectedBefore) || !reflect.DeepEqual(actual, actualBefore) {
		t.Fatal("Reconcile() mutated caller input")
	}
}

func TestReconcileCanBeUsedConcurrently(t *testing.T) {
	service := NewService()
	expected := []Record{{Reference: "batch-1", Currency: "SEK", MinorUnits: 100}}
	actual := []Record{{Reference: "batch-1", Currency: "SEK", MinorUnits: 100}}

	const workers = 24
	var group sync.WaitGroup
	errorsFound := make(chan error, workers)
	group.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer group.Done()
			report, err := service.Reconcile(expected, actual)
			if err != nil {
				errorsFound <- err
				return
			}
			if report.Matched != 1 {
				errorsFound <- errors.New("concurrent reconciliation returned an unexpected result")
			}
		}()
	}
	group.Wait()
	close(errorsFound)
	for err := range errorsFound {
		t.Errorf("concurrent Reconcile(): %v", err)
	}
}

func TestNilServiceReturnsError(t *testing.T) {
	var service *Service
	if _, err := service.Reconcile([]Record{{Reference: "ref", Currency: "EUR", MinorUnits: 1}}, nil); err == nil {
		t.Fatal("nil service Reconcile() error = nil, want error")
	}
}
