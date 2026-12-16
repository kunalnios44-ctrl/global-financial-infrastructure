// Package api exposes the clearing engine's HTTP API.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/kunalnios44-ctrl/nordic-clearing-engine/internal/clearing"
	"github.com/kunalnios44-ctrl/nordic-clearing-engine/internal/ledger"
)

const maxRequestBodyBytes = 1 << 20

// Handler serves the public HTTP endpoints for the clearing engine.
type Handler struct {
	ledger *ledger.Service
}

// NewHandler constructs an HTTP handler backed by the supplied ledger service.
func NewHandler(ledgerService *ledger.Service) *Handler {
	return &Handler{ledger: ledgerService}
}

// ServeHTTP routes requests to the supported API endpoints.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/healthz":
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	case "/v1/transactions":
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h.createTransaction(w, r)
	default:
		http.NotFound(w, r)
	}
}

type createTransactionRequest struct {
	Postings []postingRequest `json:"postings"`
}

type postingRequest struct {
	AccountID  string `json:"account_id"`
	Currency   string `json:"currency"`
	MinorUnits int64  `json:"minor_units"`
}

type transactionResponse struct {
	ID             string            `json:"id"`
	IdempotencyKey string            `json:"idempotency_key"`
	Postings       []postingResponse `json:"postings"`
}

type postingResponse struct {
	AccountID  string `json:"account_id"`
	Currency   string `json:"currency"`
	MinorUnits int64  `json:"minor_units"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func (h *Handler) createTransaction(w http.ResponseWriter, r *http.Request) {
	if h.ledger == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorResponse{Error: "ledger service unavailable"})
		return
	}

	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idempotencyKey == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "Idempotency-Key header is required"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	defer r.Body.Close()

	var request createTransactionRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "request body must contain one JSON object"})
		return
	}

	postings := make([]ledger.Posting, 0, len(request.Postings))
	for _, item := range request.Postings {
		amount, err := clearing.NewAmount(item.Currency, item.MinorUnits)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, errorResponse{Error: fmt.Sprintf("invalid currency for account %q", item.AccountID)})
			return
		}
		postings = append(postings, ledger.Posting{AccountID: item.AccountID, Amount: amount})
	}

	transaction, err := h.ledger.Post(idempotencyKey, postings)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errorResponse{Error: err.Error()})
		return
	}

	response := transactionResponse{
		ID:             transaction.ID,
		IdempotencyKey: transaction.IdempotencyKey,
		Postings:       make([]postingResponse, 0, len(transaction.Postings)),
	}
	for _, posting := range transaction.Postings {
		response.Postings = append(response.Postings, postingResponse{
			AccountID:  posting.AccountID,
			Currency:   posting.Amount.Currency(),
			MinorUnits: posting.Amount.MinorUnits(),
		})
	}
	writeJSON(w, http.StatusCreated, response)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
