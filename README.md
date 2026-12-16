<div align="center">

<img src="https://capsule-render.vercel.app/api?type=waving&color=0:0B1F33,50:145A72,100:2A9D8F&height=190&section=header&text=Nordic%20Clearing%20Engine&fontSize=38&fontColor=FFFFFF&fontAlignY=38&desc=Financial%20clearing%20and%20settlement%20engineering&descAlignY=60&descSize=15" width="100%" alt="Nordic Clearing Engine banner" />

[![Go](https://img.shields.io/badge/Go-1.26.0-00ADD8?logo=go&logoColor=white)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)
[![CI](https://github.com/kunalnios44-ctrl/nordic-clearing-engine/actions/workflows/verify.yml/badge.svg)](https://github.com/kunalnios44-ctrl/nordic-clearing-engine/actions/workflows/verify.yml)

**A Go-based engineering project exploring financial clearing workflows for Denmark, Sweden, and Finland.**

</div>

---

## Overview

Nordic Clearing Engine is a software engineering project focused on the core building blocks of a financial clearing and settlement system. The repository is being developed incrementally, with an emphasis on clear domain boundaries, testable services, and automated Go verification.

### Initial country and currency scope

| Country | Currency |
|---|---|
| Denmark 🇩🇰 | DKK |
| Sweden 🇸🇪 | SEK |
| Finland 🇫🇮 | EUR |

> Country and currency references describe the project's intended scope; they do not imply connectivity to national payment rails, banks, or clearing networks.

## Current code areas

The current repository contains these Go packages and components:

| Path | Responsibility |
|---|---|
| `cmd/api` | API application entry point |
| `internal/api` | HTTP handlers and middleware |
| `internal/audit` | Audit-related domain component |
| `internal/clearing` | Clearing amount logic |
| `internal/ledger` | Ledger service |
| `internal/payment` | Payment service |
| `internal/persistence` | PostgreSQL persistence component |
| `internal/reconciliation` | Reconciliation service |
| `internal/settlement` | Settlement service |

The implementation is evolving. See the source code and tests for the exact behaviour currently available.

## Technology

- **Language:** Go 1.26.0 (see `go.mod`)
- **HTTP layer:** Go application and internal API packages
- **Persistence:** PostgreSQL-oriented persistence package
- **Automation:** GitHub Actions
- **Quality checks:** gofmt, go vet, race-enabled tests, and go build

## Verification

The GitHub Actions workflow at [`.github/workflows/verify.yml`](.github/workflows/verify.yml) runs on pushes and pull requests targeting `main`.

Run the same core checks locally:

```bash
gofmt -w $(git ls-files '*.go')
go vet ./...
go test -race -count=1 ./...
go build ./...
```

Check the [Actions tab](https://github.com/kunalnios44-ctrl/nordic-clearing-engine/actions) for the latest run result. A workflow badge reflects GitHub Actions status; it is not a claim that every future run will pass.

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
