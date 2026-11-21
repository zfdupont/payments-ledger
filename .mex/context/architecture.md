---
name: architecture
description: How the major pieces of this project connect and flow. Load when working on system design, integrations, or understanding how components interact.
triggers:
  - "architecture"
  - "system design"
  - "how does X connect to Y"
  - "integration"
  - "flow"
edges:
  - target: context/stack.md
    condition: when specific technology details are needed
  - target: context/decisions.md
    condition: when understanding why the architecture is structured this way
  - target: context/conventions.md
    condition: when implementing a component described here
  - target: patterns/INDEX.md
    condition: when starting a task on one of these components
  - target: patterns/add-idempotent-write-endpoint.md
    condition: when adding a write endpoint on the ledger write path
  - target: patterns/add-migration.md
    condition: when a component needs schema changes
  - target: patterns/debug-event-delivery.md
    condition: when events from the outbox relay or Temporal are missing or duplicated
# Broad overview: keep this empty unless a claim depends on a few specific symbols.
# Entry shape: { node: "function:<tier-1-id>" } (MEX records the fingerprint)
grounds_to: []
last_updated: 2026-11-20
mex:
  id: mx_01M7SQ5NG2T3V9BSHGFF8CDBY1
  type: architecture
  status: promoted
  revision: 4
  title: architecture
  relations:
    - type: related_to
      target: mx_01M7SQ5NGJ7NVKAB5BYQW34E29
      note: when specific technology details are needed
    - type: related_to
      target: mx_01M7SQ8TQ4XGJT42CCJFDZ8QT4
      note: when understanding why the architecture is structured this way
    - type: related_to
      target: mx_01M7SQ5NGAK5NFEJGTJ9MQEYHG
      note: when implementing a component described here
---

# Architecture

<!-- Read broad, ground tight. Architecture usually grounds sparsely. When a
     specific symbol is worth navigating to, use this inline form:
```markdown
[`someFunction()`](mex://function:<tier-1-id>)
```
-->

## System Overview
Planned flow (built so far: Go module skeleton, Compose stack, ledger schema with DB-enforced balance and append-only triggers, API-key auth, OAuth2 bearer validation):

Client -> HTTP API -> auth (OAuth2 client credentials or API key) -> idempotency check
(key + request hash; a replay returns the stored response) -> ledger service opens one
Postgres transaction -> writes balanced journal entry lines + outbox row + idempotency
record -> commit -> outbox relay polls unpublished rows and publishes to Redpanda ->
marks rows published.

Temporal workflows wrap anything that must retry or reconcile: posting ingested external
events, and periodic reconciliation of ledger balances against the external source.
The ingestion worker receives webhooks or pulls from a rate-limited external API,
deduplicates by external event id, and posts through the same ledger write path.

## Key Components
- **HTTP API** -- write and read endpoints; every write requires an `Idempotency-Key`. Router is stdlib `http.ServeMux` in `internal/api`; write routes register only via `Router.addWrite`, which always wraps them in the idempotency layer (table `idempotency_keys`, PK `(client_id, idempotency_key)`, check-or-insert in the same tx as the ledger write). Every request, including unknown paths, goes through the `Authenticator` passed to `api.New(db, authn)` first (401 JSON error otherwise), and idempotency keys are scoped to the authenticated client id (`auth.ClientID`). Not yet served by `cmd/ledger`.
- **Ledger service** -- accounts, journal entries, transfers; the only code that writes ledger tables
- **Idempotency store** -- Postgres table keyed by (client, key); stores request hash and response
- **Outbox relay** -- publishes outbox rows to Redpanda in order, at-least-once
- **Temporal worker** -- retry and reconciliation workflows and their activities
- **Ingestion worker** -- rate-limited client for the external API plus webhook receiver, dedup by external id
- **Auth** -- `internal/auth`. API keys are built: `plk_<16 hex>_<64 hex>`, looked up by the unique prefix, secret checked as HMAC-SHA256(`API_KEY_PEPPER`, secret) with `hmac.Equal`; revoked, unknown, malformed and wrong-secret keys all get 401 `api_key_invalid`, a missing `X-API-Key` gets 401 `api_key_required`. Keys are issued with `ledger apikey` as the owner and shown once. Bearer tokens (`token.go`, stdlib only): `TokenValidator` does OIDC discovery from `OAUTH_ISSUER_URL` (the discovery `issuer` must equal it) and caches the JWKS (1 hour TTL; an unknown `kid` refetches at most once a minute, which picks up rotation). It accepts RS256 only (`none`, HS256 and every other alg are refused), needs a `kid` present in the JWKS (RSA keys of 2048 bits or more), `iss` equal to the issuer, `OAUTH_AUDIENCE` in `aud` (string or array), a future `exp`, an `nbf` not more than 30s ahead, and a `sub` that passes the same client-id check as `apikey create`; the `sub` is the client id, one namespace shared with API keys. `Authenticator.Middleware` accepts `Authorization: Bearer <token>` or `X-API-Key` (enabled with `auth.WithBearer(validator)`): both headers is 401 `credentials_conflict` even when both are valid; a bad token (or an `Authorization` header that is not a single `Bearer` token, or any `Authorization` when bearer is not configured) is 401 `token_invalid`; no credential is 401 `api_key_required`; failing to reach the issuer for keys is 500. Tests run an in-process `httptest` issuer (`token_test.go`), so CI needs no container. Not yet wired into a served `cmd/ledger` (config would come from `OAUTH_ISSUER_URL` and `OAUTH_AUDIENCE`)

## External Dependencies
- **PostgreSQL** -- system of record; balance and append-only invariants enforced in schema/constraints
- **Redpanda (Kafka API)** -- event stream fed only by the outbox relay; consumers must tolerate duplicates
- **Temporal (self-hosted dev server)** -- durable retries and reconciliation; activities must be idempotent
- **External rate-limited API** -- ingestion source. [TO BE DETERMINED: which API]
- **OAuth2 issuer** -- issues client-credentials tokens. Local dev: `mock-oauth2` compose service (navikt/mock-oauth2-server 7.0.1) on `127.0.0.1:8081`, issuer `http://localhost:8081/default`; `sub` is the request `client_id` and `aud` is the request `scope` (send `scope=payments-ledger`). Chosen over hand-rolled fixtures because it serves real discovery and JWKS; a production issuer is a later-phase decision

## What Does NOT Exist Here
- No direct Kafka publishing from request handlers; only the outbox relay publishes
- No updates or deletes on ledger rows; corrections are reversing entries
- No cloud infra in Phase 1; Kubernetes/EKS comes in a later phase
- No UI; this is an API service
