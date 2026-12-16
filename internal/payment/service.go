// Package payment validates payment instructions and records their ledger entries.
package payment

import (
	"errors"
	"strings"

	"github.com/kunalnios44-ctrl/nordic-clearing-engine/internal/clearing"
	"github.com/kunalnios44-ctrl/nordic-clearing-engine/internal/ledger"
)

var (
	ErrLedgerUnavailable = errors.New("payment ledger is unavailable")
	ErrInvalidAccount    = errors.New("payer and payee must be different, non-empty accounts")
	ErrInvalidAmount     = errors.New("payment amount must be positive and use a valid currency")
)

// Payment is a payment instruction accepted by the ledger. It does not imply
// that an external bank or clearing network has settled the funds.
type Payment struct {
	LedgerTransactionID string
	PayerAccountID      string
	PayeeAccountID      string
	Amount              clearing.Amount
}

// Service validates payment instructions and posts them to the ledger.
type Service struct {
	ledger *ledger.Service
}

// NewService constructs a payment service backed by the supplied ledger.
func NewService(ledgerService *ledger.Service) *Service {
	return &Service{ledger: ledgerService}
}

// Create debits the payer and credits the payee in one balanced ledger
// transaction. The ledger owns idempotency and retry conflict handling.
func (s *Service) Create(idempotencyKey, payerAccountID, payeeAccountID string, amount clearing.Amount) (Payment, error) {
	if s == nil || s.ledger == nil {
		return Payment{}, ErrLedgerUnavailable
	}

	payerAccountID = strings.TrimSpace(payerAccountID)
	payeeAccountID = strings.TrimSpace(payeeAccountID)
	if payerAccountID == "" || payeeAccountID == "" || payerAccountID == payeeAccountID {
		return Payment{}, ErrInvalidAccount
	}
	if amount.MinorUnits() <= 0 {
		return Payment{}, ErrInvalidAmount
	}

	credit, err := clearing.NewAmount(amount.Currency(), amount.MinorUnits())
	if err != nil {
		return Payment{}, ErrInvalidAmount
	}
	debit, err := clearing.NewAmount(credit.Currency(), -credit.MinorUnits())
	if err != nil {
		return Payment{}, ErrInvalidAmount
	}

	transaction, err := s.ledger.Post(idempotencyKey, []ledger.Posting{
		{AccountID: payerAccountID, Amount: debit},
		{AccountID: payeeAccountID, Amount: credit},
	})
	if err != nil {
		return Payment{}, err
	}

	return Payment{
		LedgerTransactionID: transaction.ID,
		PayerAccountID:      payerAccountID,
		PayeeAccountID:      payeeAccountID,
		Amount:              credit,
	}, nil
}
