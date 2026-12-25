# ADR-0003: Use an explicit country-to-currency catalogue

- **Status:** Accepted
- **Date:** 2026-12-25
- **Scope:** `internal/region`

## Context

The clearing domain needs an explicit way to identify supported country and settlement-currency combinations across the Nordics, United States, Europe, and the United Kingdom. A broad region label alone is not enough to validate a transaction's country context.

## Decision

Maintain an explicit, code-reviewed catalogue keyed by ISO 3166-1 alpha-2 country code. Each entry declares its region and configured ISO 4217 currency. Provide lookup, region filtering, and country/currency validation through the `internal/region` package. Reject countries not in the catalogue and reject a currency that does not match the configured country currency.

## Implementation contract

- Normalize country codes and currency input before comparison.
- Return a copy when exposing a list of countries.
- Add or change a country/currency mapping through a reviewed code change and corresponding tests.
- Keep the catalogue separate from payment execution and ledger arithmetic.

## Consequences

- Supported country scope is explicit and testable.
- The catalogue does not imply FX conversion, bank connectivity, scheme membership, or payment-rail support.
- Countries with multiple practical settlement currencies or special payment arrangements require a deliberate model change; they must not be silently inferred from a region.

## Verification

Tests must cover representative Nordic, US, EU, UK, and other configured European entries; unsupported country rejection; currency mismatch; input normalization; and defensive copying. Review the catalogue against current ISO country and currency references whenever it is updated.
