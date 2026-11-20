VERDICT: CHANGES

Scope: HEAD cef57ba. Commands in commands.md all pass. This job adds no HTTP routes, tokens, API keys or idempotency-key handling, so the auth, token-validation, API-key and idempotency-scoping checks do not apply to it. Checked the rest: SQL parameterization, secrets, role privileges.

1. migrations/0004_function_search_path.up.sql:13-14 (SET search_path FROM CURRENT): the balance trigger can still be bypassed by a temp-table shadow. Severity: high, since this is the invariant the job is meant to harden.
   Postgres searches `pg_temp` first for relations unless `pg_temp` appears explicitly in the search_path. The pinned path (`"$user", public` or the test schema) does not list it. `check_journal_entry_balanced()` reads unqualified `journal_lines` (0001:50 and 0001:59). Any role with TEMP on the database can therefore shadow that table. PUBLIC has TEMP by default, so `ledger_app` and `ledger_svc` have it.
   I reproduced this against the compose Postgres in a rolled-back transaction with a scratch schema, migrations 0001-0005 applied. As `ledger_app`:
   - `CREATE TEMP TABLE journal_lines (...)`
   - insert a balancing debit/credit pair for entry 1 into `pg_temp.journal_lines`
   - insert a journal entry plus ONE real debit line of 100 USD into the schema-qualified real tables
   - `SET CONSTRAINTS ALL IMMEDIATE` passed, leaving the real table with a single unbalanced debit.
   With an unbalanced temp row instead, the error text reported the temp row's totals, which confirms the function reads the temp table.
   The 0004 test (`TestHostileSearchPath`) only uses a look-alike table in a regular schema, so it misses this case.
   Fix, either or both:
   - In 0004 pin the path with `pg_temp` last, using dynamic SQL so it works for per-test schemas: `EXECUTE format('ALTER FUNCTION check_journal_entry_balanced() SET search_path = %I, pg_temp', current_schema())`. Do the same for `reject_ledger_mutation()`. Schema-qualifying `journal_lines` inside the function body would also work, but 0001 is already applied, so use `CREATE OR REPLACE` in a new migration only if you take that route.
   - In 0005 add `REVOKE TEMPORARY ON DATABASE <db> FROM PUBLIC` and `ledger_app`. This needs `current_database()` via `format('%I')`, and the service does not need temp tables.
   Add a test in `internal/ledger/search_path_test.go` and/or `app_role_test.go`. As `ledger_app` (or the owner), create a temp `journal_lines` with balancing rows, post a single-sided entry, and assert the commit fails with the unbalanced error.

2. migrations/0005_app_role.up.sql:27 (and the `ledger_svc` path in internal/migrate/migrate.go:80-95): low, no change required, just be aware. `ledger_svc` is created with `CREATE ROLE ... PASSWORD '<plaintext>'` sent as a statement. If that statement fails, or the server runs with `log_statement=ddl` or `log_min_error_statement`, Postgres can write the plaintext password to the server log. The Go code never logs the password, and it is quoted with `format(%L)`/`%I`, so there is no injection. Optional hardening: document that the server must not log DDL statements, or pre-hash the password client-side (SCRAM) before sending.

3. Notes on the rest, no action:
   - SQL: the role statements are built server-side with `format(%I/%L)` and `pgx.Identifier.Sanitize()`. Test schema and role names come from `crypto/rand` hex, not request input.
   - Secrets: `.env.example` has placeholders only, and `.env` is ignored (`git check-ignore .env` confirms) and untracked. No secrets appear in code, errors or logs.
   - Privileges: `ledger_app` gets SELECT and INSERT only plus schema USAGE, and `TestAppRole` covers UPDATE, DELETE, TRUNCATE, DISABLE TRIGGER and `session_replication_role`. Postgres is 18.7, so PUBLIC has no CREATE on `public`.
