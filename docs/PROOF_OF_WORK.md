# Proof of Work — Global Financial Infrastructure

This document is an evidence-oriented guide to the repository: what it is intended to demonstrate, where the implementation lives, how to run the local API, how verification is configured, and what is not yet implemented.

It distinguishes **implemented code**, **documented design decisions**, and **remaining integration work**. A package name or an accepted ADR is not, by itself, proof that a production capability is complete.

## 1. Project purpose

Global Financial Infrastructure is an independent Go engineering project exploring backend building blocks used in financial clearing and settlement workflows.

The engineering themes are:

- explicit domain boundaries;
- money represented in integer minor units;
- balanced ledger postings and idempotent request handling;
- country and currency catalogue logic;
- API request validation and middleware;
- persistence adapter design;
- reconciliation and settlement-related package boundaries;
- automated code-quality and build verification.

This repository is an engineering demonstration. It is **not** a live clearing network, a bank integration, a regulated financial product, or a production-ready payment platform.

## 2. Technology and runtime

| Area | Current repository evidence |
|---|---|
| Language | Go; version declared in [go.mod](../go.mod) |
| HTTP server | Standard Go HTTP server in [cmd/api/main.go](../cmd/api/main.go) |
| API handlers | [internal/api](../internal/api) |
| Ledger | In-memory ledger service in [internal/ledger](../internal/ledger) |
| Persistence interface | PostgreSQL adapter using Go's database/sql in [internal/persistence](../internal/persistence) |
| CI | [GitHub Actions verification workflow](../.github/workflows/verify.yml) |
| Architecture decisions | [docs/adr](adr/README.md) |

## 3. Repository map

| Path | Responsibility / current scope |
|---|---|
| `cmd/api` | Starts the HTTP API process and handles graceful shutdown. |
| `internal/api` | HTTP routes, request decoding, validation, and middleware. |
| `internal/audit` | Audit-related domain component. |
| `internal/clearing` | Clearing amount logic. |
| `internal/region` | Explicit country and settlement-currency catalogue. |
| `internal/ledger` | Current in-memory ledger service. |
| `internal/payment` | Payment service component. |
| `internal/persistence` | PostgreSQL persistence adapter. |
| `internal/reconciliation` | Reconciliation service component. |
| `internal/settlement` | Settlement service component. |
| `docs/adr` | Architecture Decision Records and their status. |

For exact behaviour, inspect the source and tests in each package. The table describes code areas, not a claim that every area is integrated into the running HTTP request path.

## 4. Request path: local HTTP API

The current API entry point is [cmd/api/main.go](../cmd/api/main.go). It:

1. reads the HTTP listen address from `HTTP_ADDR`, falling back to `:8080`;
2. constructs the API handler with an in-memory ledger service;
3. wraps the handler with request-ID and recovery middleware;
4. starts the HTTP server with a read-header timeout;
5. listens for process shutdown signals and attempts graceful shutdown with a timeout.

The current handler is in [internal/api/handler.go](../internal/api/handler.go). Its exposed routes are:

- `GET /healthz` — health endpoint;
- `POST /v1/transactions` — accepts a ledger transaction request.

The transaction handler requires an `Idempotency-Key` header, limits the request body, rejects unknown JSON fields, converts posting amounts through the clearing amount logic, and submits the postings to the ledger service. Check the source and tests for the precise response behaviour.

### Request flow (simplified)

```text
HTTP client
   |
   v
Go HTTP server
   |
   v
Request ID / recovery middleware
   |
   v
POST /v1/transactions
   |
   +--> decode and validate request
   |
   +--> require Idempotency-Key
   |
   v
In-memory ledger service
   |
   v
HTTP response
```

This diagram describes the current local API path. It does **not** show PostgreSQL because the HTTP API is not currently wired to the PostgreSQL adapter.

## 5. Financial domain decisions

The Architecture Decision Records are the authoritative place to read the rationale and status of design choices.

| ADR | Decision | Status |
|---|---|---|
| [ADR 0001](adr/0001-integer-minor-unit-money.md) | Integer minor-unit money | Accepted |
| [ADR 0002](adr/0002-balanced-idempotent-ledger-posting.md) | Balanced, idempotent ledger posting | Accepted |
| [ADR 0003](adr/0003-explicit-country-currency-catalogue.md) | Explicit country/currency catalogue | Accepted |
| [ADR 0004](adr/0004-postgresql-ledger-persistence.md) | PostgreSQL ledger persistence | Accepted (adapter scope) |
| [ADR 0005](adr/0005-startup-ledger-recovery.md) | Startup ledger recovery | Proposed |

### Money representation

The project uses integer minor units rather than floating-point values for monetary amounts. This avoids floating-point representation errors in core amount handling. Currency-specific minor-unit conventions still need to be respected by any complete application using the domain model.

### Balanced postings

The ledger design requires postings in a transaction to balance. The relevant implementation and tests should be inspected in the clearing and ledger packages; the accepted ADR records the intended invariant.

### Idempotency

The API requires an idempotency key for transaction requests. The ledger implementation and tests define the behaviour currently supported. This should not be confused with a fully durable, distributed idempotency guarantee: the current HTTP API uses an in-memory ledger, so state does not survive process restarts.

### Region and currency catalogue

The region package contains an explicit catalogue for the configured Nordic countries, the United States, EU member states, the United Kingdom, and Switzerland. This is domain lookup/catalogue logic only. It does not provide FX conversion, bank connectivity, or access to national payment and clearing rails.

## 6. PostgreSQL persistence: precise status

A PostgreSQL adapter exists in `internal/persistence` and uses Go's `database/sql` interface with a database handle supplied by its caller.

**Current limitation:** the HTTP API does not use this adapter. The API currently constructs an in-memory ledger service. The repository documentation also identifies the following integration work as outstanding:

- PostgreSQL driver registration;
- database connection configuration and lifecycle;
- schema migrations and deployment configuration;
- wiring the persistence adapter into the application and API path;
- durable idempotency and transaction semantics across restarts;
- startup recovery (ADR 0005 is Proposed).

The adapter expects caller-provided tables and constraints, including:

- `ledger_transactions` with `id` and a unique `idempotency_key`;
- `ledger_postings` with `transaction_id`, `account_id`, `currency`, and `amount_minor_units`;
- a foreign-key relationship from postings to transactions.

These expectations are not evidence that migrations or production database integration are already present.

## 7. Run the local API

### Requirements

Install the Go version declared in [go.mod](../go.mod).

### Start

From the repository root:

```bash
go run ./cmd/api
```

By default, the server listens on `:8080`. To use another address:

```bash
HTTP_ADDR=:9090 go run ./cmd/api
```

### Health check

```bash
curl -i http://localhost:8080/healthz
```

### Submit a balanced demo transaction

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

The example contains equal and opposite USD minor-unit postings. It is a local API demonstration, not a real funds movement.

## 8. Automated verification

The workflow is defined in [.github/workflows/verify.yml](../.github/workflows/verify.yml). Its configured checks include:

- Go formatting check for tracked Go files;
- `go vet ./...`;
- `go test -race -count=1 ./...`;
- `go build ./...`.

Run the core checks locally:

```bash
gofmt -l $(git ls-files '*.go')
go vet ./...
go test -race -count=1 ./...
go build ./...
```

An empty `gofmt -l` result means no formatting changes were reported. To establish the result of a particular CI run, inspect the [GitHub Actions runs](https://github.com/kunalnios44-ctrl/global-financial-infrastructure/actions). The presence of a workflow file does not prove that a run passed; report the actual run status and commit SHA when presenting CI evidence.

## 9. Evidence checklist for a technical review

Use these links as a review path:

1. [API handler](../internal/api/handler.go) — inspect route handling, input limits, JSON decoding, and idempotency-key requirement.
2. [API entry point](../cmd/api/main.go) — inspect server configuration, middleware wiring, and shutdown behaviour.
3. [Ledger package](../internal/ledger) — inspect the current ledger implementation and tests.
4. [Clearing package](../internal/clearing) — inspect amount representation and validation.
5. [Persistence package](../internal/persistence) — inspect the PostgreSQL adapter and its actual interface.
6. [ADR index](adr/README.md) — compare documented decisions with implementation status.
7. [Verification workflow](../.github/workflows/verify.yml) — inspect which automated checks are configured.
8. [Actions history](https://github.com/kunalnios44-ctrl/global-financial-infrastructure/actions) — verify the actual result for the commit being reviewed.

When sharing this project, distinguish source-code evidence from CI evidence. A source link proves where code is located; a passing Actions run proves only that the configured checks passed for that run and commit.

## 10. Known limitations and non-claims

The current repository should not be presented as having capabilities that are not evidenced by the implementation.

- The HTTP API uses an in-memory ledger.
- The PostgreSQL adapter is not connected to the HTTP API request path.
- Database migrations and application database configuration are not currently documented as implemented.
- Startup ledger recovery is proposed, not implemented.
- No real bank, payment-rail, or clearing-network connectivity is provided.
- The country/currency catalogue does not perform FX conversion.
- A local API demo does not prove production deployment, operational resilience, regulatory compliance, or security certification.
- CI configuration does not itself prove that the latest run passed.

## 11. Next engineering milestones

The following are candidate next steps, not claims of completed work:

1. align the Go module path and internal imports with the current repository identity;
2. add explicit PostgreSQL driver and connection configuration;
3. add versioned schema migrations and integration tests against PostgreSQL;
4. wire persistence into application construction without silently falling back to in-memory state;
5. define durable idempotency behaviour and transaction boundaries;
6. design and implement startup recovery, updating ADR 0005 when the decision and implementation are ready;
7. add reproducible local infrastructure and document operational configuration;
8. capture passing CI evidence tied to an exact commit SHA.

## 12. Engineering summary

This repository demonstrates independent work on Go backend structure, financial domain modelling, HTTP API handling, ledger concepts, persistence adapter design, architecture documentation, and automated verification configuration.

Its strongest honest presentation is as an **incremental financial backend engineering project** with a runnable local API and clearly documented persistence-integration boundaries. It should be evaluated from the source, tests, ADRs, and actual Actions results—not from feature labels alone.
