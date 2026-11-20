## Round 1
Commits:
- 0ad3e03 M1 step 1: golang-migrate runner and ledger migrate up
- 231c76a M1 step 2: shared dbtest helper applies migrations via the runner
- 6b761af M1 step 3: pin search_path on trigger functions (migration 0004)
- 7e5b0e4 M1 step 4: ledger_app role (migration 0005) and ledger_svc login role
- cef57ba M1 step 5: app role privilege test, env and docs for ledger_svc

Changed: go.mod, go.sum, migrations/embed.go, migrations/0004_function_search_path.{up,down}.sql, migrations/0005_app_role.{up,down}.sql, internal/migrate/{migrate.go,migrate_test.go}, internal/dbtest/dbtest.go, cmd/ledger/{main.go,main_test.go}, internal/ledger/{balance_test.go,search_path_test.go,app_role_test.go}, internal/api/db_test.go, .env.example, CLAUDE.md, .mex/context/setup.md

Steps:
- [x] Step 1: golang-migrate (pgx/v5 driver, iofs source) in `internal/migrate.Up`, `migrations/embed.go`, `ledger migrate up` using `ADMIN_DATABASE_URL`. Tests: `TestUpTwice` (internal/migrate; version at latest, second run Changed=false), `TestMigrateUpPrintsVersion`, `TestRunCommandErrors`, `TestRunCommandNoArgs` (cmd/ledger). At step 1 the version asserted was 3; it is bumped to 4 and 5 in steps 3 and 4 (constant `latestVersion` in migrate_test.go).
- [x] Step 2: `internal/dbtest` (`Schema`, `Connect`, `Role`); both `connect` helpers (internal/ledger, internal/api) now call `dbtest.Connect` and seed accounts as before. All existing tests pass with unchanged assertions, 0 skips with DB up.
- [x] Step 3: migration 0004 (`SET search_path FROM CURRENT` on both functions). Tests: `TestTriggerFunctionsPinSearchPath`, `TestHostileSearchPath` (look-alike empty `journal_lines` first in search_path; balanced entry still commits and rows land in the real table).
- [x] Step 4: migration 0005 (NOLOGIN `ledger_app`, SELECT+INSERT on the 4 tables, USAGE on the current schema); `migrate.EnsureLoginRole` creates/updates `ledger_svc` with `LEDGER_SVC_PASSWORD` and grants `ledger_app`; wired into `ledger migrate up` (fails before migrating if the password or admin URL is unset). Tests: `TestEnsureLoginRole` (logs in as the role, INSERT ok, DELETE gives 42501, password rotation), `TestEnsureLoginRoleRejectsEmptyPassword`, `TestMigrateUpPrintsVersion` (uses a throwaway role name via `dbtest.Role`, so tests never touch the real `ledger_svc`).
- [x] Step 5: `internal/ledger/app_role_test.go` `TestAppRole` (INSERT ok; UPDATE, DELETE, TRUNCATE, DISABLE TRIGGER, `session_replication_role` all fail with 42501; data unchanged). `.env.example`, `CLAUDE.md`, `.mex/context/setup.md` updated.

Commands: build `go build ./...` -> pass; test `go test ./...` -> pass (DATABASE_URL set to compose Postgres, 0 `--- SKIP`); vet `go vet ./...` -> pass; lint golangci-lint v2.15.0 -> 0 issues

Observable: ran `go run ./cmd/ledger migrate up` twice against the compose Postgres (public schema): "migrated to version 5 / role ledger_svc ready", then "no change, at version 5 / role ledger_svc ready". `\du` lists `ledger_app` and `ledger_svc`; `DELETE FROM journal_lines` as `ledger_svc` gives "permission denied for table journal_lines". Note this left the dev DB migrated with `ledger_svc` password `changeme-svc`.

Notes:
- Tests connect with `ADMIN_DATABASE_URL`, falling back to `DATABASE_URL`, because they create schemas and need the owner. CI keeps `DATABASE_URL` as the owner and is unchanged. With `.env.example` now pointing `DATABASE_URL` at `ledger_svc`, a dev must set `ADMIN_DATABASE_URL` (or override `DATABASE_URL`) to run DB tests; documented in CLAUDE.md.
- 0005 also grants USAGE on the current schema (not listed in the spec) because per-test schemas are not `public`; without it `ledger_app` cannot reach its tables there. Down migration revokes grants but does not drop the cluster-wide role.
- The `CREATE ROLE ledger_app` tolerates `duplicate_object`/`unique_violation` because parallel test packages run migrations concurrently.
- `SET search_path FROM CURRENT` pins to the search_path of the migrating connection. For `ledger migrate up` that is the server default (`"$user", public`); the owner role `ledger` resolves to `public`.
- The runner opens a `database/sql` handle via `pgx/stdlib` and `postgres.WithInstance` (no URL scheme rewriting), so `search_path=<schema>` in the URL places `schema_migrations` in the throwaway schema.
- A lint errcheck fix (`m.Close`) landed in the step 5 commit rather than step 1.
- `.mex/` beyond `setup.md` (ROUTER, architecture, AGENTS commands) was not updated; the project workflow does that after the job.

## Round 2
Commits: cd123c5 Pin pg_temp last in trigger search_path (0006), single latest-version source; d5a66dd Update mex scaffold for migration runner and roles
Changed: migrations/0006_function_search_path_pg_temp.{up,down}.sql, internal/migrate/{migrate.go,migrate_test.go}, internal/ledger/search_path_test.go, cmd/ledger/main_test.go, internal/dbtest/dbtest.go, .mex/{ROUTER.md,AGENTS.md,patterns/add-migration.md,context/stack.md,context/conventions.md,context/setup.md}
Acceptance criteria:
- [x] pg_temp shadow of journal_lines no longer bypasses the balance trigger (TestTempTableShadow: as ledger_app, commit fails 23514, real journal_lines empty)
- [x] Pinned config is `<schema>, pg_temp` for both functions (TestTriggerFunctionsPinSearchPath)
- [x] Latest version has one source (TestLatest, TestUpTwice, TestMigrateUpPrintsVersion use migrate.Latest)
Commands: build -> pass; test -> pass (ADMIN_DATABASE_URL and DATABASE_URL set to the compose owner, 0 skips); vet -> pass; lint -> 0 issues
Review items addressed:
- invariants/logic/security item 1 (pg_temp bypass) -> new migration 0006 (0004 untouched, already applied in dev) re-pins both functions with `SET search_path = <current_schema>, pg_temp` via a DO block, plus a down migration restoring the 0004 state; new `TestTempTableShadow`; `TestTriggerFunctionsPinSearchPath` now expects `search_path=<schema>, pg_temp`. Ran `migrate up` on the dev DB (now version 6).
- maintainability item 1 (.mex stale) -> updated add-migration.md, stack.md, conventions.md, ROUTER.md, AGENTS.md; bumped last_updated.
- maintainability note A (hardcoded version) -> added `migrate.Latest()` (scans embedded up files); tests use it, so new migrations need no constant bump (documented in add-migration.md).
- maintainability note B (skip messages) -> now name ADMIN_DATABASE_URL and DATABASE_URL.
- security item 2 (plaintext password in DDL log) -> documented on `EnsureLoginRole` that the server must not log DDL; no code change.
Notes: Security's alternative (REVOKE TEMPORARY) was not taken; pinning pg_temp last fixes the function regardless of who holds TEMP. The contract-api review passed with no changes.
