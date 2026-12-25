# ADR-0005: Restore ledger state before serving requests

- **Status:** Proposed
- **Date:** 2026-12-25
- **Scope:** `cmd/api`, `internal/persistence`, `internal/ledger`

## Decision

At startup, the API must:

1. Open and verify the PostgreSQL connection.
2. Apply the versioned ledger schema.
3. Load persisted transactions.
4. Restore transaction IDs and idempotency-key mappings into the ledger service.
5. Start the HTTP listener only after recovery succeeds.

If any startup step fails, the process must exit without accepting ledger requests.

## Required implementation

- Add a ledger restore path that preserves transaction IDs and idempotency keys.
- Reject invalid or inconsistent persisted records during recovery.
- Set the next transaction ID above the highest restored ID.
- Ensure a retry after restart returns the original transaction instead of creating a duplicate.
- Keep recovery atomic from the API's perspective: no requests are served against partially restored state.

## Current status

`PostgresStore.LoadTransactions` reads persisted records, but `cmd/api` still starts with `ledger.NewService()`. The service has no restore method. This decision remains Proposed until recovery and restart tests are implemented.

## Verification

- Restart with existing transactions and replay the same idempotency key.
- Confirm the original transaction ID and postings are returned.
- Confirm new transactions receive non-colliding IDs.
- Confirm the API does not listen when database connection or recovery fails.
