# Milestone job: build every step in order, one commit per step, no separate spec.

## Conventions
- One commit per step.
- Run the factory `commands` (build, test, vet, lint) after the last step.
- A step marked `[ESCALATE: why]` stops the milestone for the owner before merge.

## M1. Migration runner and least-privilege app role

**Goal:** Run the ledger as an authenticated service
**Steps:**
1. Add golang-migrate (it already matches the `NNNN_<name>.up.sql`/`.down.sql` naming), embed `migrations/` through a `migrations/embed.go` package, and add a `ledger migrate up` subcommand in `cmd/ledger` that connects with a new `ADMIN_DATABASE_URL` (the owner role); test that running it twice on a fresh schema leaves version 3 and is a no-op the second time.
2. Replace the file-reading migration code in the `connect` helpers of `internal/ledger` and `internal/api` tests with one shared helper (e.g. `internal/dbtest`) that applies migrations through the same runner into the throwaway schema; every existing test still passes unchanged in what it asserts.
3. Add migration 0004 that sets `search_path` on `check_journal_entry_balanced()` and `reject_ledger_mutation()` with `SET search_path FROM CURRENT` (works for per-test schemas and for the real schema), with a test that calling an insert under a hostile `search_path` still hits the real `journal_lines`.
4. Add migration 0005 that creates the NOLOGIN role `ledger_app` if it does not exist and grants it only SELECT and INSERT on `accounts`, `journal_entries`, `journal_lines` and `idempotency_keys` (no UPDATE, DELETE, TRUNCATE, TRIGGER, no ownership); have `ledger migrate up` also ensure a LOGIN role `ledger_svc` that is a member of `ledger_app`, with its password read from `LEDGER_SVC_PASSWORD` (never written into a migration file).
5. Add `internal/ledger/app_role_test.go` that, under `SET ROLE ledger_app`, asserts INSERT of a balanced entry succeeds while UPDATE, DELETE, `ALTER TABLE ... DISABLE TRIGGER` and `SET session_replication_role = replica` all fail; update `.env.example`, `CLAUDE.md` env list and `.mex/context/setup.md` step 3 so `DATABASE_URL` uses `ledger_svc` and `ADMIN_DATABASE_URL` uses the owner.
**Observable:** `docker compose up -d --wait && go run ./cmd/ledger migrate up` prints the applied version; then `docker compose exec postgres psql -U ledger -c '\du'` lists `ledger_app` and `ledger_svc`, and `psql "$DATABASE_URL" -c 'DELETE FROM journal_lines'` fails with permission denied.
