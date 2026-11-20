VERDICT: PASS

Commands at HEAD d5a66dd (build, test, vet, lint, 0 skips) all pass per round-2/commands.md.

Round 1 item 1 (stale `.mex/`) is fixed. These files now match the code:
- `.mex/patterns/add-migration.md:34` describes the embedded runner, `migrate up` and `internal/dbtest`. Its Debug line names `ADMIN_DATABASE_URL`.
- `.mex/context/stack.md:59-60` lists golang-migrate and the owner, `ledger_app` and `ledger_svc` roles.
- `.mex/context/conventions.md` Layout and Naming list `internal/migrate`, `internal/dbtest` and `migrations/embed.go`, and give the ADMIN-then-DATABASE_URL fallback.
- `.mex/ROUTER.md` Current Project State no longer says "stdlib only" or "Migration runner" under Not yet built, and it covers migrations 0004 to 0006 and the roles.
- `.mex/AGENTS.md:22` has the Migrate command.
- `.mex/context/setup.md` step 3 and the env list are updated.

Round 1 note A (hardcoded version) is fixed. `migrate.Latest()` is the single source and `TestLatest`, `TestUpTwice` and `TestMigrateUpPrintsVersion` use it. `add-migration.md` step 4 documents this.

Round 1 note B (skip messages) is fixed. `dbtest.Schema` now names both env vars.

Checklist:
- Ledger table writes are still only in `internal/ledger`. `cmd/ledger` and `internal/migrate` touch only roles and migrations.
- Naming is snake_case. Migrations 0004 to 0006 use the next versions, have up and down files, and leave applied files untouched (0006 supersedes 0004 as the `add-migration` runbook requires).
- New env vars `ADMIN_DATABASE_URL` and `LEDGER_SVC_PASSWORD` are in `.env.example`, the `CLAUDE.md` Environment Variables list, and `.mex/context/setup.md`.
- No dead code was found. `Latest`, `Role`, `Schema` and `EnsureLoginRole` are all used. The one addition beyond the spec (USAGE on the schema in 0005, plus the pg_temp pin in 0006) is justified in comments and in build.md.

Non-blocking notes:
A. `migrations/0004_function_search_path.up.sql:5-8` says the functions are pinned with `FROM CURRENT`. That is accurate for 0004 but incomplete now that 0006 re-pins them. A one-line pointer to 0006 would help a reader. 0004 is applied, so the edit is optional and comment-only.
B. `.mex/context/setup.md` still has the `[TO BE DETERMINED]` marker for step 4 (run the service). That predates this job and is not in scope.
