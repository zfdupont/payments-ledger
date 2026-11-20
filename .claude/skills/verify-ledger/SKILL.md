---
name: verify-ledger
description: Launch and drive an isolated payments-ledger instance (Postgres plus the HTTP API for POST /journal-entries, and the `ledger migrate up` and `ledger apikey` CLIs) and capture proof. Use when you need to show a ledger, idempotency, migration or DB-invariant change working in the real app rather than only in go test, or to check what the running service actually does.
---

# verify-ledger

Drive the real payments-ledger the way a client and an operator do, and keep proof. Everything goes through one helper:

```
V=.claude/skills/verify-ledger/scripts/vl     # run from the repo root
$V --help
```

## What the app is today (read this first)

- **Surfaces:** (1) HTTP API: `POST /journal-entries`, the only route; every request needs an `X-API-Key` header. (2) CLI: `ledger migrate up` and `ledger apikey create|revoke|list`. (3) Postgres. The DB enforces the ledger rules (balance, append-only, least privilege). Those rules are product behavior, so driving them with SQL as the `ledger_svc` role is a real user path.
- **No HTTP server yet.** `go run ./cmd/ledger` only prints `payments-ledger`. To drive the API, `vl` runs `serve/main.go`, which is verification scaffolding. It mounts the production router `internal/api.New` with the production `auth.NewAuthenticator` on a real port and logs in as `ledger_svc`. It adds no routes. When `cmd/ledger` gets a serve command, switch `cmd_serve` in `scripts/vl` to it and delete `serve/`.
- **Not built yet, nothing to verify:** accounts API, outbox/Redpanda, Temporal, ingestion, OAuth2. API keys are built (see `features/api-keys.md`); `vl up` issues one for client `demo` and `vl post` sends it by default. Redpanda and Temporal from `docker-compose.yml` are not needed.
- **No account API.** `vl seed` inserts accounts as the DB owner.

## Isolation

Each run gets its own compose project `ledger-verify-<run-id>` (Postgres only, on tmpfs, random host port), its own binaries built from the checkout, an HTTP port from 18080 upward, and new random credentials. It never touches the developer's `payments-ledger` stack on 5432/9092/7233. Never drive that stack or `.env` for proof. Several runs can exist at once. Set `VL_RUN` to pick one.

## Launch

```
eval "$($V up | tail -1)"      # exports VL_RUN; takes ~15s
```

`up` does these steps in order: `docker compose up --wait`, a real `SELECT 1` over the published port (a healthy container is not proof that it accepts queries), `go build` of `cmd/ledger` and the shim, then the real CLI `ledger migrate up` (which creates the schema and the `ledger_svc` role; output saved as `migrate-up.txt`), `seed`, the real CLI `ledger apikey create --client demo` (evidence `apikey-create-demo.txt`, key saved in the run dir with a per-run pepper), and `serve`. Ready means the last line `export VL_RUN=...` printed and the log line `serve ready on http://127.0.0.1:<port>`. Readiness is a real POST with the demo API key and no Idempotency-Key that returns `400 idempotency_key_required`. It has no side effects.

`$V up --bare` stops after the build: an empty database with no schema and no server. Use it to drive `migrate` from scratch. Then run `$V migrate`, `$V seed`, `$V apikey apikey-create-demo create demo`, `$V serve` yourself.

`$V env` prints `ADMIN_DATABASE_URL`, `DATABASE_URL` (ledger_svc), `LEDGER_URL` and `VL_EVIDENCE` for ad hoc curl/psql/go test against this run.

## Doctor

```
$V doctor
```

This check is read-only. It checks that the container is healthy, that the port belongs to our container, that the schema is at the latest migration in `migrations/`, that `ledger_svc` can log in, that the serve pid is our binary and owns the HTTP port, that an unauthenticated request gets 401, that the route answers for the demo key, and that the binaries were built from HEAD with no changes in `cmd/ internal/ migrations/ go.mod go.sum`. A `WARN` about the build means you edited code after `up`. The instance runs old code, so run `vl down && vl up` before you capture proof. Run doctor first whenever a result looks wrong.

## Drive

```
$V post [--client <id> | --api-key <key> | --no-api-key] <name> <idempotency-key|-> '<json>'
                                                 # or @file.json; "-" sends no Idempotency-Key.
                                                 # sends the latest key of --client (default demo) as X-API-Key
$V apikey <name> create <client> | list | revoke <prefix>   # the real `ledger apikey` CLI as the owner
$V sql  <name> [--as owner|svc] '<sql>'          # default owner; svc = the service's role
$V migrate [<name>]                              # real `ledger migrate up` CLI
```

Request body shape (unknown fields are rejected):

```json
{"description":"sale","lines":[
  {"account_id":1,"direction":"debit","amount_minor":1250,"currency":"USD"},
  {"account_id":2,"direction":"credit","amount_minor":1250,"currency":"USD"}]}
```

Seeded accounts are `1 cash`, `2 revenue`, `3 customer:alice`. Feature recipes with exact expected outputs are in `features/README.md`. Read the matching file before you drive.

## Evidence

All evidence goes in `.verify/evidence/<run-id>/` (gitignored) and survives `down`:

- `<name>.http.txt`: the request (method, X-API-Key prefix with the secret redacted, Idempotency-Key, body) followed by the full response (status line, headers, body).
- `<name>.sql.txt`: the role, the query, the output, and the exit code.
- `apikey-create-demo.txt` and any `vl apikey <name>`: the command, output and exit code. The full key is redacted; it lives only in `.verify/run/<run-id>/keys/` until `down`.
- `migrate-up.txt` and any `vl migrate <name>`: the command, stdout+stderr, and the exit code. The command line records credentials as placeholders.
- `seed-accounts.txt`, `serve.log` (copied at `down`), and `index.tsv`, a timestamped log of every step with the git rev.

Proof standards:

- Drive the HTTP route or the CLI. Do not call Go functions or write rows that the feature should write.
- Pair every action with a separate read-back of the resulting state. After a POST, use `vl sql` to show the `journal_entries`/`journal_lines` rows and the `idempotency_keys` row. After a rejection, show that no row exists.
- Check side effects, not only status codes. A replayed 201 is proven only when the row count did not change.
- Read back with `--as svc` when the claim is about what the service can see or do. Use owner when the claim is about stored state the service cannot read (none today) or when you need schema metadata.

## Cleanup

```
$V down          # uses $VL_RUN, or the only active run
$V list          # runs that still have state
```

`down` kills only the pid in this run's pidfile, and only after it confirms that the process is this run's shim binary. Then it runs `docker compose down -v` for this run's project and deletes `.verify/run/<run-id>` (binaries, generated credentials). It never kills by process name and never touches other projects. Evidence stays in `.verify/evidence/<run-id>/`. Run `down` after every failed attempt too, so stale containers and ports do not pile up. To remove old evidence, delete its directory by hand.

## Helpers

- `scripts/vl`: the harness (bash; needs docker compose, go, curl, lsof, openssl; uses host `psql` if present, else `psql` inside the container).
- `compose.verify.yml`: the disposable Postgres (same image as `docker-compose.yml` and CI).
- `serve/main.go`: the HTTP shim described above. `go build ./...` and lint ignore it because it lives under `.claude/`.
