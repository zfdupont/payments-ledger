# Milestones

## Conventions
- One commit per step.
- Run the factory `commands` (build, test, vet, lint) after the last step.
- A step marked `[ESCALATE: why]` stops the milestone for the owner before merge.
- Last step: run `using-mex-scaffolds` and update `.mex/` and `CLAUDE.md` (Commands, Environment Variables, Architecture) on the job branch, in the same job. Do not defer it to the orchestrator.
- `[VERIFY-SKILL: before merge]` means the milestone breaks the `verify-ledger` skill (`.claude/skills/verify-ledger/`), so run `/maintain-verification-skill` as the last step. `[VERIFY-SKILL: after merge]` means it adds user-facing behavior the feature map does not cover yet, so run it after the merge. Either way, finish by driving the milestone's **Observable** with `verify-ledger`. Milestones without a marker (M1, M19) need no skill changes.

## M1. Migration runner and least-privilege app role

**Goal:** Run the ledger as an authenticated service
**Steps:**
1. Add golang-migrate (it already matches the `NNNN_<name>.up.sql`/`.down.sql` naming), embed `migrations/` through a `migrations/embed.go` package, and add a `ledger migrate up` subcommand in `cmd/ledger` that connects with a new `ADMIN_DATABASE_URL` (the owner role); test that running it twice on a fresh schema leaves version 3 and is a no-op the second time.
2. Replace the file-reading migration code in the `connect` helpers of `internal/ledger` and `internal/api` tests with one shared helper (e.g. `internal/dbtest`) that applies migrations through the same runner into the throwaway schema; every existing test still passes unchanged in what it asserts.
3. Add migration 0004 that sets `search_path` on `check_journal_entry_balanced()` and `reject_ledger_mutation()` with `SET search_path FROM CURRENT` (works for per-test schemas and for the real schema), with a test that calling an insert under a hostile `search_path` still hits the real `journal_lines`.
4. Add migration 0005 that creates the NOLOGIN role `ledger_app` if it does not exist and grants it only SELECT and INSERT on `accounts`, `journal_entries`, `journal_lines` and `idempotency_keys` (no UPDATE, DELETE, TRUNCATE, TRIGGER, no ownership); have `ledger migrate up` also ensure a LOGIN role `ledger_svc` that is a member of `ledger_app`, with its password read from `LEDGER_SVC_PASSWORD` (never written into a migration file).
5. Add `internal/ledger/app_role_test.go` that, under `SET ROLE ledger_app`, asserts INSERT of a balanced entry succeeds while UPDATE, DELETE, `ALTER TABLE ... DISABLE TRIGGER` and `SET session_replication_role = replica` all fail; update `.env.example`, `CLAUDE.md` env list and `.mex/context/setup.md` step 3 so `DATABASE_URL` uses `ledger_svc` and `ADMIN_DATABASE_URL` uses the owner.
**Observable:** `docker compose up -d --wait && go run ./cmd/ledger migrate up` prints the applied version; then `docker compose exec postgres psql -U ledger -c '\du'` lists `ledger_app` and `ledger_svc`, and `psql "$DATABASE_URL" -c 'DELETE FROM journal_lines'` fails with permission denied.

## M2. API keys: CLI issuance and authentication

**Goal:** Run the ledger as an authenticated service
**Steps:**
1. Add migration 0006 creating `api_keys` (`id`, `client_id`, `prefix` unique, `key_hash` bytea = HMAC-SHA256 of the secret with `API_KEY_PEPPER`, `created_at`, `revoked_at`), with `ledger_app` granted SELECT only.
2. Add `ledger apikey create --client <id>` (prints the full key once, stores only the prefix and peppered hash), `ledger apikey revoke <prefix>` and `ledger apikey list` (never prints secrets), all using `ADMIN_DATABASE_URL`; refuse to run when `API_KEY_PEPPER` is empty or `changeme`; tests for each subcommand.
3. Add `internal/auth` with middleware that reads `X-API-Key`, looks the key up by prefix, compares the hash with `hmac.Equal`, rejects missing, malformed, unknown and revoked keys with 401 in the existing JSON error shape, and puts the client id in the request context; tests for every case.
4. Make `api.New` take an authenticator and wrap every route with it; replace `anonymousClientID` in `internal/api/idempotency.go` with the authenticated client id, update the existing `internal/api` tests to authenticate, and add a test that two clients can use the same `Idempotency-Key` independently.
**Observable:** `go run ./cmd/ledger apikey create --client demo` prints a key once; `go run ./cmd/ledger apikey list` shows `demo` with its prefix and no secret; `go test ./internal/auth/... ./internal/api/...` passes.
**[VERIFY-SKILL: before merge]** Run `/maintain-verification-skill`. Step 4 puts auth on every route, so the `vl serve` readiness probe (expects 400 `idempotency_key_required`) and every `vl post` get 401. Add API key issuance to `vl up` (`ledger apikey create`), send `X-API-Key` from `vl post`, and add an `api-keys` feature file (create, list, revoke, 401 cases, two clients sharing one Idempotency-Key).

## M3. OAuth2 client credentials with a mock issuer

**Goal:** Run the ledger as an authenticated service
**Steps:**
1. Add a `mock-oauth2-server` service to `docker-compose.yml` bound to `127.0.0.1:8081` with a healthcheck, and set `OAUTH_ISSUER_URL` in `.env.example` to its issuer URL.
2. Add bearer-token validation to `internal/auth`: OIDC discovery and a cached JWKS from `OAUTH_ISSUER_URL`, RS256 only, required `iss`, `aud` equal to `OAUTH_AUDIENCE`, unexpired `exp`, and the client id taken from the token subject (one client-id namespace shared with API keys).
3. Make the middleware accept either `Authorization: Bearer <token>` or `X-API-Key`, with 401 when neither is valid and when both are sent; tests use an in-process `httptest` issuer that signs tokens (valid, expired, wrong audience, wrong issuer, bad signature, `alg: none`), so CI needs no new container.
4. Document in `.mex/context/setup.md` the `curl` call that fetches a client-credentials token from the mock issuer.
**Observable:** `docker compose up -d --wait` shows the mock issuer healthy, and the documented `curl -s -X POST localhost:8081/.../token -d grant_type=client_credentials ...` returns a JWT whose `aud` is `payments-ledger`.
**[VERIFY-SKILL: after merge]** Run `/maintain-verification-skill`. Add the mock issuer to `compose.verify.yml`, add a bearer-token mode to `vl post`, and add an `oauth2` feature file (valid token, wrong audience, expired, both credentials sent).

## M4. Per-account permissions and serving from cmd/ledger

**Goal:** Run the ledger as an authenticated service
**Steps:**
1. Add migration 0007 creating `account_grants` (`client_id`, `account_id` FK, `permission` in `read`/`write`, PK on all three), with `ledger_app` granted SELECT and INSERT; add `ledger grant add|revoke|list --client <id> --account <id> --permission read|write` using `ADMIN_DATABASE_URL`, with tests.
2. Authorize `POST /journal-entries`: the client needs `write` on every account the entry touches, checked inside the idempotency transaction; otherwise 403 `account_forbidden`, the same response whether or not the account exists; tests for granted, missing, read-only and nonexistent accounts.
3. Add `ledger serve`, also the default with no arguments: load config from env, open a pgx pool on `DATABASE_URL`, serve the router on `HTTP_ADDR` with every route behind auth, and shut down gracefully on SIGINT and SIGTERM; add `/ledger` to `.gitignore`.
4. Replace the placeholder `run` in `cmd/ledger/main.go` and its smoke test in `cmd/ledger/main_test.go` with tests for config errors (missing env prints to stderr and exits 1, the error path noted in job 001) and for subcommand dispatch. [ESCALATE: removes the existing placeholder smoke test in cmd/ledger/main_test.go]
5. Add a table-driven test in `internal/api` that iterates `Router.Routes()` and asserts every route returns 401 without credentials, failing when a route is missing from the table.
**Observable:** With Compose up and migrations applied, insert two accounts with `psql`, run `go run ./cmd/ledger`, then `curl -i -X POST localhost:8080/journal-entries -H 'Idempotency-Key: k1' -d '{...}'` returns 401; with `-H "X-API-Key: <key>"` it returns 403; after `go run ./cmd/ledger grant add --client demo --account 1 --permission write` (and account 2) the same request returns 201, and repeating it returns the same body.
**[VERIFY-SKILL: before merge]** Run `/maintain-verification-skill`. `ledger serve` replaces the shim: point `cmd_serve` at `ledger serve`, delete `serve/`, and grant `write` on the seeded accounts in `vl up`. Add an `account-grants` feature file (401, 403 `account_forbidden`, 201 after grant).
**Note (HTTP stand-in server):** Until this milestone, `go run ./cmd/ledger` only prints `payments-ledger`, and nothing serves HTTP. To test `POST /journal-entries`, the `verify-ledger` skill runs a stand-in server, `.claude/skills/verify-ledger/serve/main.go`. It runs the real router (`api.New`) unchanged, logs in as `ledger_svc`, and adds no routes. It lives under `.claude/`, so `go build ./...`, `go vet ./...` and golangci-lint skip it. Once step 3 lands `ledger serve`, delete `serve/`, change `cmd_serve` in `scripts/vl` to start `ledger serve`, and remove the stand-in sections from the skill's `SKILL.md` and `.mex/ROUTER.md`.

## M5. Typed accounts and the account API

**Goal:** Accounts, transfers and balances through the API
**Steps:**
1. Add a migration that adds `currency char(3)`, `type` (`asset`, `liability`, `equity`, `revenue`, `expense`) and `allow_negative boolean NOT NULL DEFAULT false` to `accounts`, all NOT NULL and immutable under the existing append-only trigger (Phase 1 has no data to keep; document `docker compose down -v` for local databases).
2. Enforce in the database that a journal line's currency equals its account's currency (a unique key on `accounts (id, currency)` and a composite FK from `journal_lines`), with a test in `internal/ledger` (follow-up from job 003).
3. Add `ledger.CreateAccount` and an idempotent `POST /accounts` (`name`, `currency`, `type`, `allow_negative`) that grants the creating client `read` and `write` on the new account in the same transaction; add it to the idempotency test table.
4. Add `GET /accounts/{id}`, requiring `read`, returning the account's fields; 403 `account_forbidden` otherwise.
**Observable:** `curl -X POST localhost:8080/accounts -H "X-API-Key: $KEY" -H 'Idempotency-Key: a1' -d '{"name":"cash","currency":"USD","type":"asset"}'` returns 201 with an id; `curl localhost:8080/accounts/<id> -H "X-API-Key: $KEY"` returns it; a journal line in EUR against that account is rejected.
**[VERIFY-SKILL: after merge]** Run `/maintain-verification-skill`. Seed accounts through `POST /accounts` instead of owner SQL, add a `vl get`, and add an `accounts` feature file (create, read, currency mismatch rejected).

## M6. Transfers with overdraft protection and reversals

**Goal:** Accounts, transfers and balances through the API
**Steps:**
1. Add `ledger.PostTransfer` and an idempotent `POST /transfers` (`debit_account_id`, `credit_account_id`, `amount_minor`, `currency`, `description`) that posts a two-line entry; the client needs `write` on both accounts.
2. Enforce `allow_negative = false` in `ledger.PostEntry` for every write path: take `pg_advisory_xact_lock` on each touched account in id order, compute the balance in the account type's normal direction, and reject with `insufficient_funds` if it would go below zero; add a test that runs concurrent transfers on separate pool connections against one account and asserts the balance never goes negative and exactly the affordable number succeed.
3. Add a migration with a nullable unique `reverses_entry_id` FK on `journal_entries` and a deferred trigger that rejects a reversal whose lines do not exactly mirror the original per account and currency, with tests (follow-up from job 004).
4. Add an idempotent `POST /journal-entries/{id}/reversal` that posts the mirror entry, needs `write` on every touched account, and returns 409 `already_reversed` on a second reversal of the same entry; add both new routes to the idempotency and 401 test tables.
**Observable:** Create two USD accounts, a `POST /transfers` larger than the balance of an account with `allow_negative` false returns 422 `insufficient_funds`; a valid transfer returns 201; `POST /journal-entries/<id>/reversal` returns 201 and a second call with a new idempotency key returns 409.
**[VERIFY-SKILL: after merge]** Run `/maintain-verification-skill`. Add `transfers` and `reversals` feature files (`insufficient_funds`, concurrent transfers, 409 `already_reversed`), and update `append-only.md` to post reversals through the new route.

## M7. Two-phase holds: authorize, capture, void

**Goal:** Accounts, transfers and balances through the API
**Steps:**
1. Add a migration creating `holds` (`id`, `client_id`, `debit_account_id`, `credit_account_id`, `amount_minor`, `currency`, `created_at`) and `hold_settlements` (`hold_id` PK FK, `outcome` in `captured`/`voided`, `entry_id` nullable FK, `created_at`), both append-only with the existing trigger and `ledger_app` SELECT and INSERT only.
2. Add `ledger.AuthorizeHold`, which under the same per-account advisory lock checks available balance (posted balance minus open holds) and rejects with `insufficient_funds`; change the `PostEntry` overdraft check to subtract open holds too, with a test that a hold blocks a transfer that would spend the held funds.
3. Add idempotent `POST /holds`, `POST /holds/{id}/capture` (posts the entry and the settlement row in one transaction) and `POST /holds/{id}/void` (settlement row only), returning 409 `hold_already_settled` once settled; capture is for the full amount only.
4. Add `GET /holds/{id}` with status derived from `hold_settlements` (`authorized`, `captured`, `voided`), requiring `read` on the debit account.
5. Add a concurrency test where capture and void race on one hold across separate connections and exactly one wins; add all new write routes to the idempotency and 401 test tables.
**Observable:** `POST /holds` for 500 on an account with balance 800 returns 201; a `POST /transfers` for 400 from that account returns 422 `insufficient_funds`; `POST /holds/<id>/void` returns 200 and the same transfer then succeeds; `GET /holds/<id>` shows `voided`.
**[VERIFY-SKILL: after merge]** Run `/maintain-verification-skill`. Add a `holds` feature file (authorize, capture, void, hold blocks a transfer, capture/void race).

## M8. Balances, statements and stable error codes

**Goal:** Accounts, transfers and balances through the API
**Steps:**
1. Add `GET /accounts/{id}/balance`, requiring `read`, returning `posted_minor`, `held_minor`, `available_minor` and `currency`, signed by the account type's normal balance.
2. Add `GET /accounts/{id}/statement?limit=&cursor=`, requiring `read`, returning lines newest first with entry id, direction, amount and running balance, using keyset pagination on line id; add no new index (M19 tunes this query).
3. Replace the raw Postgres message in `writeError` with stable typed codes: name the constraints and triggers so each rejection maps to one of `entry_unbalanced`, `currency_mismatch`, `account_not_found`, `insufficient_funds`, `already_reversed`, `hold_already_settled`, with a table-driven test in `internal/api` asserting status and code for each (follow-up from job 003).
4. Return JSON errors for unmatched routes and wrong methods (404/405), cap request bodies with `http.MaxBytesReader` (413), and return 400 for a non-UTF-8 `Idempotency-Key`, each with a test (follow-ups from job 005).
5. Add `docs/api.md` listing every route, its required permission, request and response shapes, and every error code.
**Observable:** `curl localhost:8080/accounts/<id>/balance -H "X-API-Key: $KEY"` shows posted, held and available amounts; `curl '.../statement?limit=2'` returns two lines and a cursor that fetches the next page; posting an unbalanced entry returns 422 with `"error":"entry_unbalanced"` and no Postgres text.
**[VERIFY-SKILL: before merge]** Run `/maintain-verification-skill`. Step 3 changes the error codes that `post-journal-entry.md` asserts (`constraint_violation` becomes `entry_unbalanced` and the others). Update every expected output, and add `balances-statements` and `error-responses` (404/405/413) feature files.

## M9. Outbox rows in the ledger transaction

**Goal:** Ledger events on Redpanda via the transactional outbox
**Steps:**
1. Add a migration creating `outbox` (`id` identity, `event_id` uuid unique, `type`, `version`, `partition_key`, `payload` jsonb, `occurred_at`, `published_at` nullable) with a partial index on unpublished rows; grant `ledger_app` SELECT, INSERT, UPDATE (`published_at`) and DELETE on `outbox` only, and extend the app-role test to show ledger tables are still not updatable.
2. Add `internal/outbox` with the versioned JSON envelope (`event_id`, `type`, `version`, `occurred_at`, `payload`) and event types `account.created`, `entry.posted` (payload carries kind: journal entry, transfer, reversal or capture, its lines and `reverses_entry_id`), `hold.authorized`, `hold.captured`, `hold.voided`; partition key is the journal entry id for entry events, the account id for account events and the hold id for hold events.
3. Write the outbox row inside each `internal/ledger` write function (`CreateAccount`, `PostEntry`, `PostTransfer`, reversal, hold functions), in the caller's transaction, so no handler can write a ledger change without its event.
4. Add a table-driven test in `internal/api` that iterates every write route in `Router.Routes()` and asserts a 2xx writes exactly one outbox row of the expected type, a rejected request writes none, and a replay writes no second row; fail when a route is missing from the table.
**Observable:** After `POST /transfers`, `psql "$ADMIN_DATABASE_URL" -c "SELECT type, partition_key, published_at FROM outbox ORDER BY id DESC LIMIT 1"` shows one `entry.posted` row with the entry id as key and a null `published_at`.
**[VERIFY-SKILL: after merge]** Run `/maintain-verification-skill`. Add an `outbox` feature file: one outbox row per 2xx write, none on rejection or replay, read back with `vl sql`.

## M10. Outbox relay to Redpanda

**Goal:** Ledger events on Redpanda via the transactional outbox
**Steps:**
1. Add franz-go and `internal/relay`: claim unpublished rows with `SELECT ... ORDER BY id LIMIT n FOR UPDATE SKIP LOCKED`, produce each to `OUTBOX_TOPIC` with the row's partition key and an `event_id` header, wait for acks from all in-sync replicas, then set `published_at` in the same transaction.
2. Add `ledger relay`, which creates `OUTBOX_TOPIC` with kadm if it is missing (partitions from `OUTBOX_TOPIC_PARTITIONS`, default 3), runs the relay loop, and shuts down gracefully.
3. Prune in the relay on a ticker: delete rows whose `published_at` is older than `OUTBOX_RETENTION` (default 7 days), never unpublished rows, with a test.
4. Test with franz-go's in-process `kfake` cluster: rows are published in id order per key, a broker outage leaves rows unpublished and they publish after recovery, no row is marked published without an ack, and two relays running at once never publish the same row in the same pass.
**Observable:** With Compose up, run `go run ./cmd/ledger relay`, post a transfer, then `docker compose exec redpanda rpk topic consume ledger.events -n 1` prints the JSON envelope, and the outbox row now has `published_at` set.
**[VERIFY-SKILL: after merge]** Run `/maintain-verification-skill`. Add Redpanda to `compose.verify.yml` (random port, per-run topic), add `vl relay` and `vl consume`, and extend `outbox.md` with the published event and `published_at`.

## M11. Event contract and a deduplicating consumer

**Goal:** Ledger events on Redpanda via the transactional outbox
**Steps:**
1. Add `docs/events.md`: the envelope, each event type and version with an example, partition keys, at-least-once delivery, dedup by `event_id`, and the versioning rule (additive changes keep the version, breaking changes bump it).
2. Add golden files under `internal/outbox/testdata/` for every event type and a test that fails when a marshalled event no longer matches its golden file.
3. Add `cmd/ledger-consumer`, an example consumer-group reader that dedupes by `event_id` in its own table and logs each event once, with a `kfake` test that delivers the same event twice and asserts it is processed once.
**Observable:** Run `go run ./cmd/ledger relay` and `go run ./cmd/ledger-consumer`, post a transfer, and the consumer logs one `entry.posted` event; restarting the relay before it marks the row published does not make the consumer log it twice.
**[VERIFY-SKILL: after merge]** Run `/maintain-verification-skill`. Add `ledger-consumer` to the harness and an `event-consumer` feature file (each event logged once across a relay restart).

## M12. In-repo fake payment provider

**Goal:** Ingest external payment events with retries and dedup
**Steps:**
1. Add `internal/fakeprovider` and `cmd/fakeprovider`: an HTTP server that requires `INGEST_API_TOKEN`, generates `charge`, `refund` (with `charge_id`) and `payout` events in integer minor units, lists them at `GET /v1/events?cursor=&limit=`, and creates events on demand via `POST /admin/events`.
2. Add a token-bucket rate limit (`FAKE_RATE_LIMIT_RPS`) returning 429 with `Retry-After`, and fault injection flags for a 5xx rate, added latency and duplicate entries in list pages.
3. Deliver each new event as a webhook to `FAKE_WEBHOOK_URL` with an `Idempotency-Key` header equal to the event id and an HMAC-SHA256 signature header over timestamp and body using `INGEST_WEBHOOK_SECRET`, retrying on failure, with a flag that drops a percentage of webhooks so polling has something to backfill.
4. Add a multi-stage, non-root `Dockerfile.fakeprovider` and a `fakeprovider` Compose service on `127.0.0.1:8090` with a healthcheck; set `INGEST_API_BASE_URL` and add `INGEST_WEBHOOK_SECRET` in `.env.example`.
5. Unit tests in `internal/fakeprovider` for listing, pagination, rate limiting, fault injection and signature generation.
**Observable:** `docker compose up -d --wait` shows `fakeprovider` healthy; `curl -X POST localhost:8090/admin/events -H "Authorization: Bearer $INGEST_API_TOKEN" -d '{"type":"charge","amount_minor":1200,"currency":"USD"}'` then `curl localhost:8090/v1/events -H ...` lists it; calling faster than the limit returns 429.
**[VERIFY-SKILL: after merge]** Run `/maintain-verification-skill`. Add the fake provider to `compose.verify.yml` and a `fake-provider` feature file (create, list, 429, signed webhooks).

## M13. Temporal worker and exactly-once posting of external events

**Goal:** Ingest external payment events with retries and dedup
**Steps:**
1. Add `ledger worker`, which connects to `TEMPORAL_HOST`, `TEMPORAL_NAMESPACE` and `TEMPORAL_TASK_QUEUE`, registers workflows and activities, and shuts down gracefully.
2. Add `internal/ingest/provider`, a client for the provider limited by `golang.org/x/time/rate` at `INGEST_RATE_LIMIT_RPS`, honoring `Retry-After` and classifying errors as retryable or not, with tests against `internal/fakeprovider` in `httptest`.
3. Add a migration creating `ingested_events` (`provider`, `external_id`, `type`, `entry_id`, `received_at`, PK on provider and external id) and `ingest_accounts` (currency and role `clearing`, `revenue`, `bank` to account id), plus `ledger ingest setup --currency USD` that creates the three system accounts and their mapping.
4. Add activity `PostExternalEvent` that maps charge (debit clearing, credit revenue), refund (the reverse) and payout (debit bank, credit clearing) to a balanced entry through `internal/ledger`, inserting `ingested_events` and the outbox row in the same transaction; an already-ingested external id returns the existing entry id, and a refund of an unknown charge is a non-retryable error.
5. Add `IngestEventWorkflow` with workflow id `ingest-<provider>-<external_id>` and a retry policy, tested with the Temporal `testsuite` (transient DB failure retried, duplicate event posts once).
**Observable:** Run `go run ./cmd/ledger worker`, start a workflow with `temporal workflow start --type IngestEventWorkflow ...` for a charge payload twice; the Temporal UI at `localhost:8233` shows it completed, and `psql` shows one `ingested_events` row and one journal entry.
**[VERIFY-SKILL: after merge]** Run `/maintain-verification-skill`. Add a Temporal dev server to the verify stack (own ports and namespace), add `vl worker`, and add an `ingest-workflow` feature file (duplicate event posts once).

## M14. Polling ingestion with backfill

**Goal:** Ingest external payment events with retries and dedup
**Steps:**
1. Add a migration creating `ingest_cursors` (`provider` PK, `cursor`, `updated_at`), and `PollProviderWorkflow` whose activity fetches one page from the stored cursor, starts `IngestEventWorkflow` per event, and advances the cursor only after all of them complete.
2. Have `ledger worker` create or update a Temporal schedule `ingest-poll-fake` (interval from `INGEST_POLL_INTERVAL`, default 30s, overlap policy skip) on startup, idempotently.
3. Test with the Temporal `testsuite` and `internal/fakeprovider`: 429s are retried with backoff, a page with duplicate events posts each once, a posting failure leaves the cursor unchanged, and a later run picks up where it stopped.
**Observable:** With Compose and `ledger worker` running, create five charges on the fake provider with webhooks dropped at 100%; within one poll interval `psql` shows five `ingested_events` rows and the Temporal UI shows the `ingest-poll-fake` schedule.
**[VERIFY-SKILL: after merge]** Run `/maintain-verification-skill`. Add a `polling-ingestion` feature file (webhooks dropped, poll backfills, cursor advances only on success).

## M15. Webhook receiver

**Goal:** Ingest external payment events with retries and dedup
**Steps:**
1. Add `POST /webhooks/fake` to the ledger router through `addWrite` (the provider sends `Idempotency-Key`), authenticated by verifying the HMAC signature against `INGEST_WEBHOOK_SECRET` with constant-time compare and a 5-minute timestamp tolerance instead of API key or token; the client id is `provider:fake`.
2. The handler validates the payload and starts `IngestEventWorkflow` with the deterministic workflow id (an already-started workflow counts as success) and returns 202; it never writes ledger tables itself.
3. Tests: bad or stale signature returns 401, a replay with the same key returns the same 202 body, and a webhook plus a poll for the same event produce one entry; add the route to the idempotency, 401 and outbox test tables (the outbox row comes from the workflow, so mark it as asynchronous there).
4. Add `docs/ingestion.md` covering the event mapping, dedup keys, retry behaviour and how to run the fake provider, worker and server together.
**Observable:** With the server, worker and fake provider running (`FAKE_WEBHOOK_URL` pointing at the server), `curl -X POST localhost:8090/admin/events ...` for a charge produces a journal entry within seconds; `curl -X POST localhost:8080/webhooks/fake -d '{}'` without a signature returns 401.
**[VERIFY-SKILL: after merge]** Run `/maintain-verification-skill`. Add a `webhooks` feature file (bad or stale signature 401, replay 202, webhook plus poll gives one entry).

## M16. Discrepancy store and internal consistency checks

**Goal:** Reconcile the ledger against the external source
**Steps:**
1. Add a migration creating append-only `recon_runs` (`id`, `scope_date`, `trigger` in `schedule`/`api`, `started_at`), `recon_run_results` (`run_id` PK, `status`, counts, `finished_at`), `discrepancies` (`id`, `run_id`, `kind`, `ref`, `details` jsonb, `created_at`, unique on `kind` and `ref` so a re-run does not duplicate an open finding) and `discrepancy_resolutions` (`discrepancy_id` PK, `action`, `entry_id` nullable, `note`, `resolved_by`, `created_at`).
2. Add activity `CheckInternalConsistency` that finds entries whose lines do not net to zero per currency, entries created within `OUTBOX_RETENTION` with no `entry.posted` outbox row, `allow_negative = false` accounts with a negative balance, and reversals that do not mirror their original.
3. Record each finding as a discrepancy and write a `discrepancy.recorded` outbox event in the same transaction; add the event to `docs/events.md` and its golden file.
4. Tests that seed each inconsistency as the owner role (bypassing triggers on purpose) and assert one discrepancy and one event per finding, and nothing on a clean ledger.
**Observable:** `go test ./internal/recon/...` passes; after deleting an outbox row by hand with `psql "$ADMIN_DATABASE_URL"` and running the check from a test helper or `temporal workflow start`, `SELECT kind, ref FROM discrepancies` shows a `missing_outbox_event` row.
**[VERIFY-SKILL: after merge]** Run `/maintain-verification-skill`. Add a `consistency-checks` feature file (owner-seeded inconsistency, workflow started with `temporal workflow start`, discrepancy row plus event).

## M17. External reconciliation, daily and on demand

**Goal:** Reconcile the ledger against the external source
**Steps:**
1. Add `GET /v1/transactions?date=YYYY-MM-DD` to `internal/fakeprovider` (the provider's daily list of charges, refunds and payouts) and a fault flag that alters or omits a transaction for a date, with tests.
2. Add activity `ReconcileProviderDay` that compares the provider's list for a UTC day with `ingested_events` and their entries (treating reversed entries as removed) and records `missing_in_ledger`, `missing_at_provider`, `amount_mismatch` and `duplicate_posting` discrepancies, never posting journal entries.
3. Add `ReconcileWorkflow(date, trigger)` that writes the run row, runs `CheckInternalConsistency` and `ReconcileProviderDay`, and writes the result row; have `ledger worker` create a Temporal schedule `recon-daily` at 01:00 UTC for the previous day on startup.
4. Add an `operator` permission (`ledger grant add --client <id> --operator`) and idempotent `POST /reconciliations` (`date`) that starts the workflow and returns 202 with the run id, plus `GET /reconciliations/{id}`, both operator-only; add the route to the idempotency and 401 test tables.
5. Testsuite tests: a clean day records nothing, each injected fault records the matching discrepancy, and the reconciliation run writes no journal entries.
**Observable:** Inject an altered transaction on the fake provider, then `curl -X POST localhost:8080/reconciliations -H "X-API-Key: $OPERATOR_KEY" -H 'Idempotency-Key: r1' -d '{"date":"2026-11-20"}'` returns a run id; `GET /reconciliations/<id>` shows `completed` with one `amount_mismatch`; the Temporal UI lists the `recon-daily` schedule.
**[VERIFY-SKILL: after merge]** Run `/maintain-verification-skill`. Add an operator key to `vl up` and a `reconciliation` feature file (`POST /reconciliations`, injected fault, run status, `recon-daily` schedule).

## M18. Discrepancy review and resolution

**Goal:** Reconcile the ledger against the external source
**Steps:**
1. Add operator-only `GET /discrepancies?status=open|resolved&cursor=` and `GET /discrepancies/{id}`, with open meaning no resolution row.
2. Add idempotent operator-only `POST /discrepancies/{id}/resolve` with action `reversal` (posts the reversal of a named entry through the existing reversal path and writes the resolution row in the same transaction) or `acknowledged` (note only, for findings fixed by re-ingesting or confirmed false), returning 409 if already resolved; it writes a `discrepancy.resolved` outbox event.
3. Test end to end with the testsuite and fake provider: a duplicated posting is found, resolved by reversal, and a re-run of the same day records nothing new; add the route to the idempotency, 401 and outbox test tables and the event to `docs/events.md` and golden files.
4. Add `docs/reconciliation.md`, an operator runbook: triggers, each discrepancy kind, and how to resolve it.
**Observable:** `curl localhost:8080/discrepancies?status=open -H "X-API-Key: $OPERATOR_KEY"` lists the finding from M17's check; `POST /discrepancies/<id>/resolve` with `{"action":"reversal","entry_id":<id>,"note":"duplicate"}` returns 201, the list no longer shows it, and the balance endpoint shows the corrected amount.
**[VERIFY-SKILL: after merge]** Run `/maintain-verification-skill`. Add a `discrepancy-resolution` feature file (list open, resolve by reversal, 409 on a second resolve, corrected balance).

## M19. EXPLAIN write-up for the balance and statement query

**Goal:** EXPLAIN write-up
**Steps:**
1. Add `ledger seed --accounts N --entries M` (using `ADMIN_DATABASE_URL`, batched inserts through the normal tables so every trigger still runs) that builds a large, skewed dataset with a few hot accounts.
2. Add `docs/perf/statement.sql` with the exact balance and statement queries the API runs and an `EXPLAIN (ANALYZE, BUFFERS)` for each, and capture the before plans and timings on the seeded data.
3. Add a migration with the index that serves those queries (e.g. `journal_lines (account_id, id)` with the summed columns included), and capture the after plans and timings.
4. Add a test in `internal/ledger` that seeds a modest dataset, runs `ANALYZE`, and asserts the statement query's `EXPLAIN (FORMAT JSON)` plan uses the new index.
5. Write `docs/perf/statement-query.md`: the problem, before and after plans, timings, why the planner changed, and the write cost of the index.
**Observable:** `go run ./cmd/ledger seed --accounts 1000 --entries 1000000`, then `psql "$ADMIN_DATABASE_URL" -f docs/perf/statement.sql` shows an index scan on the new index, and `docs/perf/statement-query.md` shows the before and after plans with timings.
