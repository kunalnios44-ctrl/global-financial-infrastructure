<div align="center">

<img src="https://capsule-render.vercel.app/api?type=waving&color=0:0B1F33,50:145A72,100:2A9D8F&height=190&section=header&text=Nordic%20Clearing%20Engine&fontSize=38&fontColor=FFFFFF&fontAlignY=38&desc=Financial%20clearing%20and%20settlement%20engineering&descAlignY=60&descSize=15" width="100%" alt="Global Financial Infrastructure banner" />

[![Go](https://img.shields.io/badge/Go-1.26.0-00ADD8?logo=go&logoColor=white)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)
[![CI](https://github.com/kunalnios44-ctrl/global-financial-infrastructure/actions/workflows/verify.yml/badge.svg)](https://github.com/kunalnios44-ctrl/global-financial-infrastructure/actions/workflows/verify.yml)

**A Go-based engineering project exploring financial clearing workflows across the Nordics, United States, Europe, and the United Kingdom.**

</div>

---

## Overview

Global Financial Infrastructure is a software engineering project focused on the core building blocks of a financial clearing and settlement system. The repository is being developed incrementally, with an emphasis on clear domain boundaries, testable services, and automated Go verification.

### Initial country and currency scope

| Country | Currency |
|---|---|
| Denmark 🇩🇰 | DKK |
| Sweden 🇸🇪 | SEK |
| Finland 🇫🇮 | EUR |
| Norway 🇳🇴 | NOK |
| Iceland 🇮🇸 | ISK |
| United States 🇺🇸 | USD |
| European Union (27 member states) 🇪🇺 | EUR or the configured national currency |
| United Kingdom 🇬🇧 | GBP |
| Switzerland 🇨🇭 | CHF |

The `internal/region` package contains an explicit country-to-currency catalogue and helpers for country lookup and currency matching. It currently covers the United States, all 27 EU member states, the United Kingdom, Switzerland, and the Nordic countries. The package is a domain catalogue only: it does not provide foreign-exchange conversion, bank connectivity, or payment-rail integration.

> Country and currency references describe configured domain support; they do not imply connectivity to national payment rails, banks, or clearing networks.

## Current code areas

The current repository contains these Go packages and components:

| Path | Responsibility |
|---|---|
| `cmd/api` | API application entry point |
| `internal/api` | HTTP handlers and middleware |
| `internal/audit` | Audit-related domain component |
| `internal/clearing` | Clearing amount logic |
| `internal/region` | Country and settlement-currency catalogue |
| `internal/ledger` | In-memory ledger service |
| `internal/payment` | Payment service |
| `internal/persistence` | PostgreSQL persistence adapter |
| `internal/reconciliation` | Reconciliation service |
| `internal/settlement` | Settlement service |

The implementation is evolving. See the source code and tests for the exact behaviour currently available.

## Persistence status

A PostgreSQL adapter exists in `internal/persistence`. It uses Go's `database/sql` interface and accepts an already-open database handle.

**The adapter is not yet wired into the HTTP API.** The API currently creates an in-memory ledger service, so ledger data is not durable across application restarts. The repository does not yet include PostgreSQL driver registration, database connection configuration, or schema migrations. These are integration tasks still to be completed.

The adapter expects the following database tables and constraints to be provided by the caller:

- `ledger_transactions` with `id` and `idempotency_key` columns; `idempotency_key` should be unique.
- `ledger_postings` with `transaction_id`, `account_id`, `currency`, and `amount_minor_units` columns; `transaction_id` should reference `ledger_transactions.id`.

## Proof of Work and Local API Demo

The following links point to implementation and verification evidence in this repository:

- [HTTP API handlers](internal/api/handler.go) — request validation, idempotency-key requirement, and transaction posting.
- [API application entry point](cmd/api/main.go) — server startup, configurable HTTP address, and graceful shutdown.
- [Ledger service](internal/ledger) — current in-memory ledger implementation.
- [Automated verification workflow](.github/workflows/verify.yml) — formatting, static analysis, tests, and build checks.
- [Architecture Decision Records](docs/adr) — documented decisions and current implementation boundaries.

### Run the API locally

Requirements: Go version declared in [go.mod](go.mod).

Start the server:

```bash
go run ./cmd/api
```

The server listens on `:8080` by default. Override this with `HTTP_ADDR` if needed.

Check health:

```bash
curl -i http://localhost:8080/healthz
```

Create a balanced demo transaction:

```bash
curl -i -X POST http://localhost:8080/v1/transactions \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: demo-001" \
  -d '{
    "postings": [
      {"account_id":"cash","currency":"USD","minor_units":10000},
      {"account_id":"clearing","currency":"USD","minor_units":-10000}
    ]
  }'
```

The request posts equal and opposite USD minor-unit amounts. The API requires an `Idempotency-Key` header and returns the transaction response when the request is accepted.

### Verification evidence

- [Latest GitHub Actions runs](https://github.com/kunalnios44-ctrl/global-financial-infrastructure/actions)
- [Verification workflow](.github/workflows/verify.yml)

Run the repository checks locally:

```bash
gofmt -l $(git ls-files '*.go')
go vet ./...
go test -race -count=1 ./...
go build ./...
```

**Scope note:** This is a local API demo, not a hosted public demo. The current HTTP API uses an in-memory ledger. The PostgreSQL adapter is not yet connected to the API request path, and startup recovery is not implemented. A successful local request therefore does not demonstrate durable PostgreSQL persistence or restart recovery.

---

## Technology

- **Language:** Go 1.26.0 (see `go.mod`)
- **HTTP layer:** Go application and internal API packages
- **Persistence:** PostgreSQL adapter using `database/sql`; API integration is pending
- **Automation:** GitHub Actions
- **Quality checks:** gofmt, go vet, race-enabled tests, and go build

## Verification

The GitHub Actions workflow at [`.github/workflows/verify.yml`](.github/workflows/verify.yml) runs on pushes and pull requests targeting `main`.

Run the same core checks locally:

```bash
gofmt -l $(git ls-files '*.go')
go vet ./...
go test -race -count=1 ./...
go build ./...
```

The `gofmt -l` command lists files that need formatting; an empty result means no formatting changes are needed. Check the [Actions tab](https://github.com/kunalnios44-ctrl/global-financial-infrastructure/actions) for the latest run result. A workflow badge reflects GitHub Actions status; it is not a claim that every future run will pass.

## Repository layout

```text
.
├── .github/
│   └── workflows/
│       └── verify.yml
├── cmd/
│   └── api/
├── internal/
│   ├── api/
│   ├── audit/
│   ├── clearing/
│   ├── ledger/
│   ├── payment/
│   ├── persistence/
│   ├── reconciliation/
│   └── settlement/
├── go.mod
├── LICENSE
└── README.md
```

## Development principles

- Build and verify one logical component at a time.
- Keep domain logic testable and responsibilities explicit.
- Document implemented behaviour accurately.
- Avoid claiming production readiness, regulatory certification, or external network integrations unless they are implemented and independently verified.

## Project status

This is an actively developed engineering project. Features, interfaces, and architecture may change as implementation and verification progress.

## License

This project is licensed under the [MIT License](LICENSE).
