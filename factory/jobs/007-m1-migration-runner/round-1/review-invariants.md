VERDICT: CHANGES

Commands at HEAD cef57ba (build, test, vet, lint, 0 skips) all pass per round-1/commands.md. Checked: migrations 0001-0005, internal/migrate, cmd/ledger, internal/dbtest, app_role_test.go. No applied migration (0001-0003) was edited; 0004 and 0005 are new files. No UPDATE/DELETE was added to ledger tables. Idempotency, outbox and money paths are untouched by this job. The password is not in any migration file. The one defect is below.

1. migrations/0004_function_search_path.up.sql:13 (and internal/ledger/search_path_test.go) - The balance trigger can still be bypassed by the app role, so the "enforced in the database" rule fails for the new least-privilege role.

   `SET search_path FROM CURRENT` pins the function to `"$user", public` (or the test schema). Postgres always searches `pg_temp` first for relations unless `pg_temp` is listed explicitly in the search_path. `TEMP` on the database is granted to PUBLIC by default, so `ledger_app` and `ledger_svc` can create a temp table named `journal_lines`. `check_journal_entry_balanced()` reads `journal_lines` unqualified, so it reads the temp look-alike instead of the real table.

   I reproduced this against the compose Postgres in a throwaway schema (since dropped). The schema had migrations 0001-0005 applied, and I ran as `SET ROLE ledger_app`, in one transaction:
   - `CREATE TEMP TABLE journal_lines (entry_id bigint, direction text, amount_minor bigint, currency char(3))`
   - insert a balanced debit 100 / credit 100 pair for entry 1 into `pg_temp.journal_lines`
   - insert the entry into `journal_entries`
   - insert only a single debit 100 line into the real `journal_lines`
   - `COMMIT`

   The commit succeeded, and the real `journal_lines` was left with one debit line and no credit line. That is an unbalanced committed entry written by the least-privilege role.

   `TestHostileSearchPath` only covers a look-alike in a schema on the search_path. It does not cover `pg_temp`, so the test passes while the hole remains.

   Fix:
   - Add a new migration `0006` rather than editing 0004. Per build.md, 0004 and 0005 were already applied to the compose dev DB.
   - In 0006, re-pin `check_journal_entry_balanced()` with `pg_temp` explicitly last. Use a `DO` block with `format('ALTER FUNCTION check_journal_entry_balanced() SET search_path = %I, pg_temp', current_schema())`. Do the same for `reject_ledger_mutation()` for consistency.
   - Alternatively, schema-qualify `journal_lines` inside the function. That needs `CREATE OR REPLACE` with `current_schema()` dynamic SQL, so the `ALTER ... SET search_path` route is simpler.
   - Include a matching `0006` down migration.
   - Bump `latestVersion` in `internal/migrate/migrate_test.go` to 6.
   - Add a test in `internal/ledger/search_path_test.go`, run under `SET ROLE ledger_app`, that does the temp-table shadow above. It should assert that the commit fails with `check_violation` (23514) and that no rows land in the real `journal_lines`.
   - Update `TestTriggerFunctionsPinSearchPath` to expect `pg_temp` last in `proconfig`.
