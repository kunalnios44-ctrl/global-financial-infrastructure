# ADR-0001: Store money as integer minor units

- **Status:** Accepted
- **Date:** 2026-12-25
- **Scope:** `internal/clearing`, `internal/ledger`

## Context

Ledger values must be exact. Floating-point arithmetic can introduce rounding errors, and adding amounts from different currencies is invalid.

## Decision

Represent every amount as a signed `int64` count of the currency's minor units plus an ISO 4217 currency code. Reject malformed currency codes, cross-currency addition, and integer overflow. Ledger balance is evaluated independently for each currency.

## Implementation contract

- Construct values through `clearing.NewAmount`.
- Use `Amount.Add` for checked addition.
- Never convert a ledger amount to `float32` or `float64` for posting or balancing.
- Keep currency identity attached to every posting.

## Consequences

- Arithmetic and equality are deterministic at the stored precision.
- Callers must supply amounts in the correct minor unit for the currency.
- FX conversion and currency-specific decimal formatting are outside this package.

## Verification

Tests must cover valid and invalid currency codes, same-currency addition, currency mismatch, positive and negative overflow, and per-currency ledger balancing. The current implementation provides integer storage, checked addition, and currency mismatch rejection; additional cases must remain covered as the package evolves.
