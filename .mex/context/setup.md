---
name: setup
description: Dev environment setup and commands. Load when setting up the project for the first time or when environment issues arise.
triggers:
  - "setup"
  - "install"
  - "environment"
  - "getting started"
  - "how do I run"
  - "local development"
edges:
  - target: context/stack.md
    condition: when specific technology versions or library details are needed
  - target: context/architecture.md
    condition: when understanding how components connect during setup
  - target: context/conventions.md
    condition: when writing code after setup
# Ground only setup behavior implemented by specific code symbols.
# Entry shape: { node: "function:<tier-1-id>" } (MEX records the fingerprint)
grounds_to: []
last_updated: 2026-11-20
mex:
  id: mx_01M7SQ5NGEAW9G41KJ3AV8A9GE
  type: guide
  status: promoted
  revision: 4
  title: setup
  relations:
    - type: related_to
      target: mx_01M7SQ5NGJ7NVKAB5BYQW34E29
      note: when specific technology versions or library details are needed
    - type: related_to
      target: mx_01M7SQ5NG2T3V9BSHGFF8CDBY1
      note: when understanding how components connect during setup
    - type: related_to
      target: mx_01M7SQ5NGAK5NFEJGTJ9MQEYHG
      note: when writing code after setup
---

# Setup

<!-- Commands and environment facts need no code grounding. For a concrete symbol:
```markdown
[`someFunction()`](mex://function:<tier-1-id>)
```
-->

## Prerequisites
- Go 1.27 or newer (`go.mod` declares `go 1.27`)
- Docker with Docker Compose
- Temporal CLI (optional, for inspecting workflows)

## First-time Setup
1. Copy `.env.example` to `.env` and fill in values
2. `docker compose up -d --wait` (Postgres, Redpanda, Temporal dev server; `POSTGRES_USER`/`POSTGRES_PASSWORD`/`POSTGRES_DB` must match `ADMIN_DATABASE_URL`)
3. `go run ./cmd/ledger migrate up` -- applies migrations as the owner (`ADMIN_DATABASE_URL`), prints the version, and ensures the `ledger_svc` login role (member of `ledger_app`, SELECT and INSERT only) with the password from `LEDGER_SVC_PASSWORD`. `DATABASE_URL` uses `ledger_svc`; `ADMIN_DATABASE_URL` uses the owner
4. Issue an API key: `API_KEY_PEPPER=<secret> go run ./cmd/ledger apikey create --client <id>` prints the full key once (stores only its prefix and peppered hash). Also `apikey revoke <prefix>` and `apikey list` (never prints secrets). All use the owner `ADMIN_DATABASE_URL` and refuse to run when `API_KEY_PEPPER` is empty or `changeme`
5. Get an OAuth2 access token from the mock issuer (see "OAuth2 token from the mock issuer" below)
6. Run the service [TO BE DETERMINED: command]

## OAuth2 token from the mock issuer
`docker compose up -d --wait` also starts `mock-oauth2` (navikt/mock-oauth2-server) on `127.0.0.1:8081`. Its issuer id is `default`, so the issuer URL (`OAUTH_ISSUER_URL`) is `http://localhost:8081/default`, discovery is at `/default/.well-known/openid-configuration`, and the token endpoint is `/default/token`. Fetch a client-credentials token:
```
curl -s -X POST localhost:8081/default/token \
  -d grant_type=client_credentials -d client_id=demo -d client_secret=anything \
  -d scope=payments-ledger
```
The response is JSON with an RS256 `access_token`. The mock sets `sub` to the `client_id` (this becomes the ledger client id, the same namespace as API keys) and `aud` to the `scope` you send, so `scope=payments-ledger` (`OAUTH_AUDIENCE`) is required: without it `aud` is `default` and the ledger rejects the token. The mock accepts any `client_secret`. Inspect the claims with:
```
curl -s -X POST localhost:8081/default/token -d grant_type=client_credentials -d client_id=demo \
  -d client_secret=anything -d scope=payments-ledger \
  | sed -n 's/.*"access_token" *: *"\([^"]*\)".*/\1/p' | cut -d. -f2 | base64 -d
```
Send the token as `Authorization: Bearer <access_token>`. Send it or `X-API-Key`, not both (401 `credentials_conflict`).

## Environment Variables
- `DATABASE_URL` (required) -- service connection as the least-privilege `ledger_svc` role
- `ADMIN_DATABASE_URL` (required for `migrate up` and DB tests) -- owner role connection
- `LEDGER_SVC_PASSWORD` (required for `migrate up`) -- password set on `ledger_svc`; never in a migration file
- `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` (compose only) -- must match `ADMIN_DATABASE_URL`
- `KAFKA_BROKERS` (required) -- Redpanda brokers
- `OUTBOX_TOPIC` (required) -- topic the outbox relay publishes to
- `TEMPORAL_HOST`, `TEMPORAL_NAMESPACE`, `TEMPORAL_TASK_QUEUE` (required) -- Temporal connection
- `OAUTH_ISSUER_URL` (required; `http://localhost:8081/default` for the compose mock issuer, matched exactly against the token `iss` and used for OIDC discovery), `OAUTH_AUDIENCE` (required; `payments-ledger`, must be in the token `aud`) -- bearer token validation
- `API_KEY_PEPPER` (required for `ledger apikey` and the authenticator) -- secret mixed into API key hashes; must not be empty or `changeme`
- `INGEST_API_BASE_URL`, `INGEST_API_TOKEN` (required for ingestion) -- external API
- `INGEST_RATE_LIMIT_RPS` (optional) -- client-side rate limit
- `HTTP_ADDR` (optional) -- listen address

## Common Commands
- `docker compose up -d --wait` -- start local infra (including the mock OAuth2 issuer on 8081); `docker compose down -v` to reset
- `go run ./cmd/ledger` -- run the (placeholder) service
- `go test ./...` -- run tests
- `go vet ./...` -- vet
- `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run` -- lint (first run builds the tool, about a minute)
- `go build ./...` -- build (writes a `ledger` binary in the repo root)
- `.claude/skills/verify-ledger/scripts/vl up|doctor|post|sql|migrate|down` -- isolated verification instance (own compose project, random ports, per-run credentials) that drives `POST /journal-entries` through a shim mounting `api.New`; evidence in `.verify/evidence/<run>/` (gitignored). See the `verify-ledger` skill

## Common Issues
- `ADMIN_DATABASE_URL is not set` from `ledger migrate up`: a `.env` written before the migration runner lacks `ADMIN_DATABASE_URL`, `LEDGER_SVC_PASSWORD` and `POSTGRES_*`. Copy them from `.env.example`, then `set -a; source .env; set +a` (Go does not read `.env`)
