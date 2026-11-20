VERDICT: PASS

No findings. The HTTP API contract is not touched by this job.

Checked at HEAD cef57ba:
1. The only file under internal/api that changed is internal/api/db_test.go (/Users/zfdupont/payments-ledger-factory/007-m1-migration-runner/internal/api/db_test.go). It swaps the file-reading migration loop for `dbtest.Connect` and keeps the same account seeding. Handlers (router.go, idempotency.go, journal_entries.go) and their tests are unchanged. Request and response shapes, status codes, error bodies, `Idempotency-Key` handling (missing key rejected, replay returns the stored response, conflicting replay returns a conflict) and the integer-minor-units-plus-currency rule are all unchanged. The job adds no endpoints and no breaking changes.
2. The new `ledger migrate up` subcommand in cmd/ledger/main.go is a CLI surface, not HTTP. It fails clearly when `ADMIN_DATABASE_URL` or `LEDGER_SVC_PASSWORD` is unset. It is covered by `TestMigrateUpPrintsVersion`, `TestRunCommandErrors` and `TestRunCommandNoArgs`.
3. Runtime effect of the least-privilege role on the existing write path. The `ledger_app` grant is SELECT and INSERT on `accounts`, `journal_entries`, `journal_lines` and `idempotency_keys`. The only non-INSERT write statement in the non-test API and ledger code is `INSERT ... ON CONFLICT (client_id, idempotency_key) DO NOTHING` (internal/api/idempotency.go:129), which needs only INSERT. The tables use `GENERATED ALWAYS AS IDENTITY` keys, which need no separate sequence grant. A service connecting as `ledger_svc` can therefore still serve the idempotent write endpoints. `TestAppRole` confirms INSERT of a balanced entry succeeds under `SET ROLE ledger_app`.
4. The commands result shows build, test, vet and lint all exit 0 with 0 skips.

Non-blocking note, not a defect. No HTTP-level test runs the idempotency endpoints as `ledger_svc`. The spec did not require one, and the privilege analysis above shows the existing statements are covered by the grants. An end-to-end HTTP test under the app role could be added in a later job, once the service binary serves HTTP.
