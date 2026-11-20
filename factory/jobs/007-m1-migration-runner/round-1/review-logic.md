VERDICT: CHANGES

Commands: I did not rerun them. commands.md records HEAD cef57ba, which matches the worktree HEAD, and everything in it passes (build, test, vet, lint, 0 skips).

1. migrations/0004_function_search_path.up.sql:13-14 (also internal/ledger/search_path_test.go:34-94). `SET search_path FROM CURRENT` does not stop a caller from shadowing `journal_lines` through `pg_temp`. Postgres searches `pg_temp` first for relations unless it is listed explicitly, and `FROM CURRENT` stores only `"$user", public` or the test schema. `ledger_svc` and `ledger_app` have TEMP by default, because PUBLIC holds TEMP on the database. A caller can therefore create a temp `journal_lines`, fill it with balancing rows, and commit an unbalanced entry.

   I confirmed this against the compose Postgres in a scratch schema (since dropped):
   - Migrations 0001-0004 were applied.
   - A temp `journal_lines` was created in `pg_temp`, holding a debit and a credit of 1000 USD for entry 1.
   - The real `journal_lines` got only a single 1000 USD debit for entry 1.
   - COMMIT succeeded, so the deferred balance trigger read the temp table.

   This defeats the step's purpose and the hard rule that balance is "enforced in the database", for exactly the least-privilege role this job introduces. `TestHostileSearchPath` passes because it only adds a schema to `search_path`, never `pg_temp`.

   Fix, in the unmerged 0004 or a follow-up migration:
   - Pin each function with `pg_temp` last. `FROM CURRENT` cannot do this, so use a DO block: `EXECUTE format('ALTER FUNCTION check_journal_entry_balanced() SET search_path = %I, pg_temp', current_schema())`, and the same for `reject_ledger_mutation()`. This keeps the per-test-schema behaviour, and `current_schema()` is `public` for the real schema.
   - Update the 0004 down migration only if its behaviour changes.
   - Extend `TestHostileSearchPath` (or add a sibling test) to `CREATE TEMP TABLE journal_lines` with balancing look-alike rows, insert an unbalanced real entry, and assert the commit fails with check_violation (23514).
   - Extend `TestTriggerFunctionsPinSearchPath` to assert that `pg_temp` is in the pinned value.

No other defects found. Checked and fine:
- The advisory lock in the golang-migrate pgx driver, and the concurrent `CREATE ROLE` race handling in 0005.
- Identity-column inserts under `ledger_app` (no sequence grant needed).
- The `ledger_app` privilege set and the `TestAppRole` assertions (42501 for each denied statement).
- `EnsureLoginRole` idempotency and password rotation.
- `migrate up` failing before any work when the admin URL or password is unset.
- CI, which keeps `DATABASE_URL` as the owner.
