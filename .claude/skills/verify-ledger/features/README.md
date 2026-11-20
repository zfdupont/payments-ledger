# payments-ledger verification map

This directory is the maintained source for verifying the user-facing behavior of payments-ledger. Read this index before driving the app, then use the matching feature file as the recipe.

## Baseline preconditions

- A run started with `eval "$(.claude/skills/verify-ledger/scripts/vl up | tail -1)"` from the repo root, so `VL_RUN` is set.
- `vl doctor` prints `doctor: healthy` and `binaries built from HEAD ..., clean`.
- Seeded accounts: `1 cash`, `2 revenue`, `3 customer:alice`. One API key for client `demo` (see `$V apikey list`). No journal entries, no idempotency keys.
- Never drive the developer's `payments-ledger` compose stack or `.env` credentials.

## Driving conventions

- `V=.claude/skills/verify-ledger/scripts/vl`. Every recipe uses `$V post`, `$V sql`, `$V migrate` and `$V apikey`. `$V post` sends the API key of client `demo` (issued by `vl up`) unless you pass `--client <id>`, `--api-key <key>` or `--no-api-key`.
- Use a new Idempotency-Key per recipe step unless the step is a replay. Keys persist for the life of the run.
- Entry ids come from a sequence. Read them from the 201 body. Do not assume `1`. Failed requests consume ids too.
- Read back with `--as svc` to show what the service role sees.
- The ledger is append-only, so a mutation cannot be undone. For a clean baseline, `vl down` and `vl up`.

## Proof and skip reporting

- Capture the user action and the resulting state: every `post` or `migrate` is followed by a `sql` read-back.
- HTTP proof is the `<name>.http.txt` file (request plus full response). SQL proof is `<name>.sql.txt` with its exit code.
- Rejection proof includes a read-back showing that no row was written.
- Evidence lives in `.verify/evidence/$VL_RUN/`. Report that path and the feature IDs covered.
- If a precondition cannot be met, report the command you ran and the unmet precondition. Do not report a skipped sub-feature as verified through a different path.

## Feature entry contract

Each feature file starts with an H1 title and one paragraph describing the user-visible behavior. It then uses exactly four H2 sections, in this order: `Sub-features`, `How to get to it (user POV)`, `Driving it with vl`, `Gotchas`.

## Features

- [Post a journal entry](./post-journal-entry.md): balanced posts over HTTP, plus every rejection (unbalanced, no lines, unknown account, malformed body).
- [Idempotent writes](./idempotency.md): Idempotency-Key required, replay returns the original response, key reuse with a different body is refused.
- [API keys](./api-keys.md): `ledger apikey create/list/revoke`, `X-API-Key` authentication with 401 for missing, malformed, unknown and revoked keys, and idempotency keys scoped per client.
- [Append-only ledger](./append-only.md): committed ledger rows cannot be updated, deleted or truncated by the service or the owner.
- [Migrate up](./migrate-up.md): the `ledger migrate up` CLI from an empty database, re-run as a no-op, plus service role setup.
