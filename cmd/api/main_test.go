package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPHandlerHealthAndRequestID(t *testing.T) {
	handler := newHTTPHandler()
	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("health status = %d, want %d", response.Code, http.StatusOK)
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	if got := response.Header().Get("X-Request-ID"); len(got) != 32 {
		t.Fatalf("X-Request-ID = %q, want 32 hexadecimal characters", got)
	}

	var body struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode health response: %v", err)
	}
	if body.Status != "ok" {
		t.Fatalf("health status body = %q, want %q", body.Status, "ok")
	}
}

func TestHTTPHandlerCreatesReplaysAndRejectsConflictingTransaction(t *testing.T) {
	handler := newHTTPHandler()
	const idempotencyKey = "integration-test-transaction"
	const originalBody = `{"postings":[{"account_id":"customer-1","currency":"SEK","minor_units":-1250},{"account_id":"merchant-1","currency":"SEK","minor_units":1250}]}`

	first := performTransactionRequest(handler, idempotencyKey, originalBody)
	if first.Code != http.StatusCreated {
		t.Fatalf("first transaction status = %d, want %d: %s", first.Code, http.StatusCreated, first.Body.String())
	}

	var firstBody struct {
		ID             string `json:"id"`
		IdempotencyKey string `json:"idempotency_key"`
		Postings       []struct {
			AccountID  string `json:"account_id"`
			Currency   string `json:"currency"`
			MinorUnits int64  `json:"minor_units"`
		} `json:"postings"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &firstBody); err != nil {
		t.Fatalf("decode first transaction response: %v", err)
	}
	if firstBody.ID == "" || firstBody.IdempotencyKey != idempotencyKey {
		t.Fatalf("unexpected transaction response: %+v", firstBody)
	}
	if len(firstBody.Postings) != 2 || firstBody.Postings[0].MinorUnits != -1250 || firstBody.Postings[1].MinorUnits != 1250 {
		t.Fatalf("unexpected transaction postings: %+v", firstBody.Postings)
	}

	replay := performTransactionRequest(handler, idempotencyKey, originalBody)
	if replay.Code != http.StatusCreated {
		t.Fatalf("replay status = %d, want %d: %s", replay.Code, http.StatusCreated, replay.Body.String())
	}
	var replayBody struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(replay.Body.Bytes(), &replayBody); err != nil {
		t.Fatalf("decode replay response: %v", err)
	}
	if replayBody.ID != firstBody.ID {
		t.Fatalf("replay transaction ID = %q, want original %q", replayBody.ID, firstBody.ID)
	}

	conflictingBody := `{"postings":[{"account_id":"customer-1","currency":"SEK","minor_units":-1500},{"account_id":"merchant-1","currency":"SEK","minor_units":1500}]}`
	conflict := performTransactionRequest(handler, idempotencyKey, conflictingBody)
	if conflict.Code != http.StatusUnprocessableEntity {
		t.Fatalf("conflict status = %d, want %d: %s", conflict.Code, http.StatusUnprocessableEntity, conflict.Body.String())
	}
}

func TestHTTPHandlerRejectsInvalidRequests(t *testing.T) {
	oversizedBody := `{"postings":"` + strings.Repeat("x", (1<<20)+1) + `"}`
	tests := []struct {
		name           string
		idempotencyKey string
		body           string
		wantStatus     int
	}{
		{name: "missing idempotency key", body: `{"postings":[]}`, wantStatus: http.StatusBadRequest},
		{name: "malformed JSON", idempotencyKey: "bad-json", body: `{"postings":`, wantStatus: http.StatusBadRequest},
		{name: "unknown field", idempotencyKey: "unknown-field", body: `{"unexpected":true}`, wantStatus: http.StatusBadRequest},
		{name: "multiple JSON values", idempotencyKey: "multiple-values", body: `{"postings":[]} {}`, wantStatus: http.StatusBadRequest},
		{name: "oversized body", idempotencyKey: "oversized", body: oversizedBody, wantStatus: http.StatusBadRequest},
		{name: "unbalanced postings", idempotencyKey: "unbalanced", body: `{"postings":[{"account_id":"a","currency":"SEK","minor_units":1},{"account_id":"b","currency":"SEK","minor_units":2}]}`, wantStatus: http.StatusUnprocessableEntity},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := performTransactionRequest(newHTTPHandler(), test.idempotencyKey, test.body)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d: %s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}

func TestHTTPHandlerMethodAndUnknownRoute(t *testing.T) {
	handler := newHTTPHandler()

	methodRequest := httptest.NewRequest(http.MethodGet, "/v1/transactions", nil)
	methodResponse := httptest.NewRecorder()
	handler.ServeHTTP(methodResponse, methodRequest)
	if methodResponse.Code != http.StatusMethodNotAllowed {
		t.Fatalf("transaction GET status = %d, want %d", methodResponse.Code, http.StatusMethodNotAllowed)
	}
	if got := methodResponse.Header().Get("Allow"); got != http.MethodPost {
		t.Fatalf("transaction GET Allow = %q, want %q", got, http.MethodPost)
	}

	unknownRequest := httptest.NewRequest(http.MethodGet, "/not-found", nil)
	unknownResponse := httptest.NewRecorder()
	handler.ServeHTTP(unknownResponse, unknownRequest)
	if unknownResponse.Code != http.StatusNotFound {
		t.Fatalf("unknown route status = %d, want %d", unknownResponse.Code, http.StatusNotFound)
	}
}

func performTransactionRequest(handler http.Handler, idempotencyKey, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/v1/transactions", strings.NewReader(body))
	if idempotencyKey != "" {
		request.Header.Set("Idempotency-Key", idempotencyKey)
	}
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
