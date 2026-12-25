# ADR-0002: Require balanced, idempotent ledger postings

- **Status:** Accepted
- **Date:** 2026-12-25
- **Scope:** `internal/ledger`, `internal/api`

## Context

A retry after a timeout must not create a second journal entry. A transaction must also preserve double-entry integrity independently for each currency.

## Decision

Accept a transaction only when it contains at least two non-zero postings, every posting has a non-empty account and valid currency, no account/currency pair is repeated, and the signed sum is zero for every currency. Require a non-empty idempotency key. Reusing a key with identical ordered postings returns the original transaction; reusing it with different postings returns a conflict.

## Implementation contract

- Trim the idempotency key before lookup.
- Validate all postings before recording the transaction.
- Protect ID allocation and idempotency indexes with the ledger mutex.
- Return a copy of stored postings so callers cannot mutate the journal through a returned slice.
- Treat posting order as part of the current idempotency comparison.

## Consequences

- Retries are safe within the lifetime of the current in-memory service.
- Different currencies cannot cancel each other's imbalance.
- The current service is not durable: process restart loses transactions and idempotency history. Durable PostgreSQL-backed posting is a separate integration decision and must be atomic with journal persistence before it is described as production durability.

## Verification

Tests must cover balanced and unbalanced entries, multiple currencies, duplicate account/currency pairs, missing keys, identical replay, conflicting replay, concurrent posting, and returned-slice isolation. API tests should verify the corresponding HTTP status and response behaviour.
