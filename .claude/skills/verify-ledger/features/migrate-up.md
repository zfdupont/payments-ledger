# Migrate up

An operator runs `ledger migrate up` with `ADMIN_DATABASE_URL` and `LEDGER_SVC_PASSWORD` set. It applies every pending embedded migration, prints the version, and makes sure the `ledger_svc` login role exists with that password and belongs to `ledger_app`. Running it again is a no-op that still resets the role password.

## Sub-features

- `mig-fresh` takes an empty database to the latest version and prints `migrated to version N` and `role ledger_svc ready`.
- `mig-noop` re-runs on a current schema and prints `no change, at version N` with exit code 0.
- `mig-role` shows that afterwards `ledger_svc` can log in and has only SELECT and INSERT on the ledger tables.
- `mig-missing-env` exits 1 with `ADMIN_DATABASE_URL is not set` or `LEDGER_SVC_PASSWORD is not set`.

## How to get to it (user POV)

- Terminal: `go run ./cmd/ledger migrate up` (vl runs the binary it built from the same package).

## Driving it with vl

Preconditions:

- A bare run: `eval "$($V up --bare | tail -1)"`. Doctor shows `schema at latest migration` as FAIL (`db has none`). That is expected here.

- **Fresh migrate.** Run `$V migrate mig-fresh`. The output is `migrated to version N` (N is the highest number in `migrations/*.up.sql`, currently 7), then `role ledger_svc ready`, then `exit code: 0`.
- **No-op re-run.** Run `$V migrate mig-noop`. The output is `no change, at version N`, then `role ledger_svc ready`, then exit code 0.
- **Role and grants.** Run `$V sql mig-grants "SELECT table_name, string_agg(privilege_type, ',' ORDER BY privilege_type) FROM information_schema.role_table_grants WHERE grantee='ledger_app' GROUP BY 1 ORDER BY 1"`. Each of `accounts`, `idempotency_keys`, `journal_entries` and `journal_lines` shows `INSERT,SELECT`, and `api_keys` shows `SELECT` only. Then run `$V sql mig-svc-login --as svc 'SELECT current_user'`, which returns `ledger_svc`.
- **Missing env.** Run `$RUN_BIN/ledger migrate up` with `ADMIN_DATABASE_URL` unset, where `RUN_BIN=.verify/run/$VL_RUN/bin`. Capture stderr and the exit code: `ADMIN_DATABASE_URL is not set`, exit code 1.
- **Doctor.** Run `$V seed`, `$V apikey apikey-create-demo create demo`, `$V serve`, then `$V doctor`. The result is `doctor: healthy`.

## Gotchas

- A developer `.env` written before job 007 has no `ADMIN_DATABASE_URL` or `LEDGER_SVC_PASSWORD`, so the CLI fails with `ADMIN_DATABASE_URL is not set`. The fix is to copy those lines from `.env.example` and `source` the file (Go does not read `.env`). vl does not need this because it passes per-run values.
- Roles are cluster-wide. Each vl run has its own container, so its `ledger_svc` is separate from the developer stack's.
- golang-migrate keeps `schema_migrations` in the current schema. A `dirty` flag there makes the CLI exit with `schema version N is dirty`. vl starts on tmpfs, so a new run starts clean.
- The recorded command line shows credentials as placeholders. Do not paste real URLs into evidence.
