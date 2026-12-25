# ADR-0004: Persist ledger transactions in PostgreSQL

- **Status:** Accepted (adapter scope)
- **Date:** 2026-12-25
- **Scope:** `internal/persistence`, `migrations/0001_ledger.sql`

## Decision

- Use PostgreSQL through Go's `database/sql` interface.
- Store each transaction and its ordered postings in one SQL transaction.
- Enforce unique idempotency keys and posting order in the schema.
- Store money as signed integer minor units with a three-letter currency code.
- Load persisted transactions in stable order for recovery.
- Keep database driver registration, connection lifecycle, and API wiring outside this adapter.

## Implemented

- `NewPostgresStore` validates the database handle.
- `ApplySchema` creates the ledger tables and index transactionally.
- `SaveTransaction` inserts the transaction and postings atomically.
- `LoadTransactions` restores transactions and ordered postings.
- `FindTransactionByIdempotencyKey` loads a persisted transaction.

## Boundary

The HTTP API still constructs an in-memory ledger. PostgreSQL durability is not active in the running API until connection setup, startup recovery, and request-path persistence are integrated and tested.

## Verification

- Test rollback when a posting insert fails.
- Test unique-key conflicts and transaction atomicity.
- Test loading multiple transactions with stable posting order.
- Run PostgreSQL integration tests against a real PostgreSQL instance.
