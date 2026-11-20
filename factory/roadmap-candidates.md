# Roadmap candidates 2026-11-20

1. Run the ledger as an authenticated service
   Outcome: `go run ./cmd/ledger` applies migrations, listens on `HTTP_ADDR` as a least-privilege DB role, and accepts only requests that carry a valid OAuth2 client-credentials token or a peppered API key, with idempotency keys scoped to the authenticated client.
   Why: nothing in the repo is reachable today; the router is deliberately unserved until auth lands, so every other Phase 1 feature waits on this.  Source: CLAUDE.md:12; .mex/ROUTER.md:37-38,42; .mex/context/architecture.md:84; factory/backlog.md:26,33,43,44 (jobs 003, 004, 005 follow-ups)
   Size: 3 milestones (migration runner and app DB role; API key and OAuth2 auth middleware; serve from `cmd/ledger` with per-client idempotency)
   Questions:
   - Which OAuth2 issuer should local dev and tests use? | options: a small mock issuer container in Compose such as mock-oauth2-server (recommended: $0, deterministic tokens, no account to set up) / Keycloak in Compose (realistic, heavier) / a hosted issuer such as Auth0 free tier / other
   - How are API keys issued and revoked? | options: a `ledger apikey create|revoke` CLI subcommand that prints the key once (recommended: no admin HTTP surface to secure yet) / an admin HTTP endpoint behind an OAuth2 scope / keys seeded from env or SQL only / other
   - Should authorization be split by scope? | options: two scopes, `ledger:read` and `ledger:write`, checked per route (recommended: cheap now, painful to retrofit) / any authenticated client can call every route / per-account permissions / other

2. Accounts, transfers and balances through the API
   Outcome: a client can create currency-typed accounts, move money between them with `POST /transfers`, reverse a mistaken entry by id, and read an account's balance and statement, with every DB rejection mapped to a stable typed error.
   Why: the API only accepts raw journal entries against accounts that must be inserted by hand; transfers and reads are the core user features named in the project overview and nothing schedules them.  Source: CLAUDE.md:4,7; .mex/ROUTER.md:37; .mex/context/architecture.md:71-72; factory/backlog.md:28,29,34 (jobs 003, 004 follow-ups)
   Size: 3-4 milestones (account model and currency check; transfers and reversals; balance and statement reads; typed errors)
   Questions:
   - What does an account carry? | options: one currency plus a type (asset, liability, equity, revenue, expense) that sets its normal balance (recommended: enables the currency-match check and correctly signed balances) / one currency, no type / multi-currency accounts / other
   - What lifecycle does a transfer have? | options: immediate posting only, with reversals for corrections (recommended: fits append-only directly, smallest scope) / two-phase holds (authorize, then capture or void) / both / other
   - Should the ledger refuse transfers that overdraw an account? | options: per-account `allow_negative` flag, default false, enforced under row locks (recommended: realistic and testable under concurrency) / never check balances / always reject negatives with no override / other

3. Ledger events on Redpanda via the transactional outbox
   Outcome: every committed ledger change writes an outbox row in the same transaction, and a relay publishes it at least once to `OUTBOX_TOPIC` on Redpanda, where a consumer can read a documented, versioned event and dedupe it by id.
   Why: the outbox is a hard rule and a headline Phase 1 feature, but today no write emits any event.  Source: CLAUDE.md:9,43; .mex/ROUTER.md:39; .mex/context/stack.md (Kafka client TBD); factory/jobs/002-docker-compose/spec.md Out of scope (topic creation); factory/jobs/004-append-only/spec.md Out of scope (outbox append-only decision)
   Size: 3 milestones (outbox table written in the ledger tx; relay with topic creation and mark-published; event schema doc, consumer dedup example, end-to-end test)
   Questions:
   - What format should events use? | options: JSON with a versioned envelope (`event_id`, `type`, `version`, `occurred_at`, payload) (recommended: easy to inspect with `rpk`, no extra infra) / Protobuf with the Redpanda schema registry / CloudEvents JSON / other
   - What ordering should consumers be able to rely on? | options: partition key is the journal entry id, no cross-entry ordering (recommended: simplest, consumers already dedupe) / per-account ordering, one event per affected account / one partition, global order / other
   - What happens to outbox rows after publish? | options: set `published_at`, prune rows older than N days in a scheduled job (recommended: bounded table, relay updates only its own column) / keep every row forever / delete on publish / other

4. Ingest external payment events with retries and dedup
   Outcome: payment events from a rate-limited external API, received by webhook or pulled, are deduplicated by external id and posted through the ledger write path by Temporal workflows that retry safely, so each external event lands exactly once.
   Why: named in Phase 1 scope, and the external source is still marked "to be determined", so it cannot start without an owner choice.  Source: CLAUDE.md:10,11; .mex/ROUTER.md:40-41; .mex/context/architecture.md:65-68,83; .env.example (INGEST_* vars)
   Size: 4 milestones (Temporal worker skeleton; rate-limited client and fake provider; dedup and posting workflow; webhook receiver with signature check)
   Questions:
   - Which external API is the source? | options: an in-repo fake payment provider in Compose with configurable rate limits and failures (recommended: $0, deterministic, can inject 429s and outages) / Stripe test mode / another real public API / other
   - Webhooks, polling, or both? | options: both, polling as backfill for missed webhooks (recommended: matches the planned flow and shows real-world recovery) / webhooks only / polling only / other
   - Which external event types map to ledger entries? | options: charges and refunds (recommended: covers a debit and its reversal path) / charges, refunds and payouts / charges only / other

5. Reconcile the ledger against the external source
   Outcome: a scheduled Temporal workflow compares ledger balances and postings with the external provider's records, stores every mismatch as a discrepancy, and lets an operator list them and resolve each with a reversing entry.
   Why: reconciliation is half of Temporal's stated job in Phase 1, and it is the main way a payments team learns that money is wrong.  Source: CLAUDE.md:4,10; .mex/context/architecture.md:65-66; .mex/context/decisions.md (Temporal for retries and reconciliation)
   Size: 3 milestones (discrepancy table and comparison activity; scheduled workflow; list and resolve API)
   Questions:
   - What is reconciled against what? | options: ledger postings against the external provider's transaction list per day (recommended: catches missed and duplicated ingests) / internal consistency only (all lines net to zero, every entry has an outbox row) / both / other
   - What happens on a mismatch? | options: record a discrepancy and emit an event; a person resolves it with a reversing entry (recommended: no automatic money movement, keeps append-only) / auto-post a correcting entry / alert only, store nothing / other
   - How is a run triggered? | options: a daily Temporal schedule plus an on-demand API call (recommended: shows durable scheduling and is easy to demo) / schedule only / on demand only / other

6. Operable and deploy-ready service with a tuned query
   Outcome: the service ships as a container image with health and readiness endpoints, structured logs, metrics and graceful shutdown, runs in Compose next to its dependencies with non-default credentials, and the repo has the `EXPLAIN` write-up for one tuned slow query.
   Why: the `EXPLAIN` write-up is Phase 1 scope, and the later EKS phase needs a real deployable artifact, which nothing plans for yet.  Source: CLAUDE.md:13,16-17; .mex/ROUTER.md:43,46; .mex/context/decisions.md (Build one app in phases: "Phase 1 must be deployable as-is later"); factory/backlog.md:21 (job 002 follow-up); factory/jobs/002-docker-compose/spec.md Out of scope (ledger app Compose service)
   Size: 3 milestones (health, logs, metrics, shutdown; container image and Compose service with hardened defaults; seeded load and `EXPLAIN` write-up)
   Questions:
   - Which query should the `EXPLAIN` write-up tune? | options: account balance or statement over `journal_lines` on a seeded large dataset (recommended: the realistic hot path, with a clear index win) / the outbox relay's unpublished-rows poll / idempotency key lookup / other
   - Which observability stack? | options: `log/slog` JSON logs plus Prometheus `/metrics` (recommended: Kubernetes-native, $0, few dependencies) / full OpenTelemetry with a collector in Compose / logs only / other
   - Where does this goal stop? | options: a container image running in Compose; Kubernetes stays in the EKS phase (recommended: keeps Phase 1 at $0, as decided) / also local Kubernetes manifests tested on kind or k3d / also Terraform for EKS / other
