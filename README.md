# go-ledger

![CI](https://github.com/Dong79/go-ledger/actions/workflows/ci.yml/badge.svg)

A double-entry payment ledger service in Go: idempotent transfers, ordered row locking,
a transactional outbox, and concurrency-tested correctness.

> Work in progress. Design notes will be added as the project evolves.

## Run locally

```powershell
docker compose up -d
$env:GOOSE_DRIVER = "postgres"
$env:GOOSE_DBSTRING = "postgres://ledger:ledger@localhost:5433/ledger?sslmode=disable"
goose -dir migrations up

$env:DATABASE_URL = $env:GOOSE_DBSTRING
go test ./...
```