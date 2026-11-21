# payments-ledger

## Overview
A Go payments ledger service: double-entry bookkeeping (accounts, balanced journal entries, transfers) over Postgres, with idempotent write APIs, a transactional outbox publishing events to Redpanda (Kafka API), and Temporal workflows for retries and reconciliation. One app built in phases so later infra work (Kubernetes, EKS) deploys a real service.

### Phase 1: Ledger core (current)
- Double-entry ledger in Postgres: accounts, balanced journal entries, transfers.
- Idempotency keys on every write endpoint.
- Transactional outbox publishing events to Redpanda.
- Temporal (self-hosted dev server) for retries and reconciliation workflows.
- Webhook/ingestion from a rate-limited external API, with retries and deduplication.
- OAuth2 client credentials plus API keys.
- Versioned schema migrations, plus a short write-up on tuning one slow query with `EXPLAIN`.
- Runs entirely on Docker Compose locally. No cloud spend in this phase.

### Later phases
Kubernetes deployment on EKS. Scope to be defined per phase.

## Tech Stack
- Language: Go
- Database: PostgreSQL
- Streaming: Redpanda (Kafka API)
- Workflows: Temporal (self-hosted dev server)
- Local infra: Docker Compose
- Deploy target (later phases): Kubernetes on EKS

## Commands
- `docker compose up -d --wait` -- Start Postgres, Redpanda, Temporal and the mock OAuth2 issuer (`localhost:8081`, issuer `http://localhost:8081/default`) locally (ports bound to 127.0.0.1)
- `go run ./cmd/ledger` -- Run the service (placeholder binary for now)
- `go build ./...` -- Build
- `go test ./...` -- Run tests
- `go vet ./...` -- Vet
- `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run` -- Lint (config `.golangci.yml`)
- `go run ./cmd/ledger migrate up` -- Apply migrations as the owner (`ADMIN_DATABASE_URL`) and ensure the `ledger_svc` login role
- `go run ./cmd/ledger apikey create --client <id>` / `apikey revoke <prefix>` / `apikey list` -- Issue (prints the key once), revoke and list API keys as the owner (`ADMIN_DATABASE_URL`); refuse to run when `API_KEY_PEPPER` is empty or `changeme`
- Tests against Postgres: set `ADMIN_DATABASE_URL` or `DATABASE_URL` pointing at the owner role (DB tests create schemas, so the `ledger_svc` role cannot run them; they skip without either, and CI fails on skips)

## Architecture
Planned flow: HTTP API (`Authorization: Bearer` OAuth2 client-credentials token validated against `OAUTH_ISSUER_URL`/`OAUTH_AUDIENCE`, or API key via `X-API-Key`, never both; one client-id namespace; every request authenticated) -> idempotency check -> single Postgres transaction that writes balanced journal entries and an outbox row -> outbox relay publishes to Redpanda. Temporal workflows drive retries and reconciliation. An ingestion worker pulls from or receives webhooks from a rate-limited external API, deduplicates, and posts through the same ledger write path.

Hard rules:
- Every journal entry balances (sum of debits equals sum of credits) and is enforced in the database, not only in Go.
- Ledger rows are append-only. Corrections are reversing entries, never updates or deletes.
- Every write endpoint requires an idempotency key; replays return the original result.
- Events are published only via the outbox, written in the same transaction as the ledger change. Never publish to Kafka directly from a request handler.
- Money is integer minor units plus currency code. No floats.
- Schema changes only through versioned migrations.

Project memory lives in `.mex/` (mex scaffold). Software factory config lives in `factory/`.

## Environment Variables
See `.env.example` for placeholders.
- `DATABASE_URL` (service connection as the `ledger_svc` role)
- `ADMIN_DATABASE_URL` (owner role; used by `ledger migrate up` and DB tests)
- `LEDGER_SVC_PASSWORD` (password `ledger migrate up` sets on `ledger_svc`)
- `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` (docker-compose.yml only; must match `ADMIN_DATABASE_URL`)
- `KAFKA_BROKERS`, `OUTBOX_TOPIC`
- `TEMPORAL_HOST`, `TEMPORAL_NAMESPACE`, `TEMPORAL_TASK_QUEUE`
- `API_KEY_PEPPER` (used by `ledger apikey` and the authenticator; must not be empty or `changeme`)
- `OAUTH_ISSUER_URL` (`http://localhost:8081/default` for the compose mock; matched exactly against token `iss`), `OAUTH_AUDIENCE` (must be in token `aud`)
- `INGEST_API_BASE_URL`, `INGEST_API_TOKEN`, `INGEST_RATE_LIMIT_RPS`
- `HTTP_ADDR`

## Workflow
- After completing any job (a task, feature, fix, or factory job), invoke the `using-mex-scaffolds` skill to update `.mex/` so project memory matches the code.
