# Append-only ledger

Committed rows in `accounts`, `journal_entries` and `journal_lines` can never be changed or removed. The service role has no UPDATE, DELETE or TRUNCATE privilege. Even the owner is stopped by triggers, with a hint to post a reversing entry. Corrections are new entries.

## Sub-features

- `ao-svc-denied` makes UPDATE, DELETE and TRUNCATE as `ledger_svc` fail with `permission denied`.
- `ao-owner-trigger` makes UPDATE and DELETE as the owner fail with `<table> is append-only` and the reversing-entry hint.
- `ao-reversal` shows that a correction posted as a reversing entry through the API succeeds and leaves the original unchanged.

## How to get to it (user POV)

- Any SQL session as the service role (`--as svc`) or the owner (`--as owner`) against the run's database.
- The HTTP API for the reversing entry.

## Driving it with vl

Preconditions:

- Baseline run with at least one entry posted (run `je-post-balanced` from `post-journal-entry.md` first).

- **Service update.** Run `$V sql ao-svc-update --as svc 'UPDATE journal_lines SET amount_minor = 1'`. The output is `ERROR:  permission denied for table journal_lines` with exit code 1.
- **Service truncate.** Run `$V sql ao-svc-truncate --as svc 'TRUNCATE journal_lines'`. The output is `permission denied` with exit code 1.
- **Owner update.** Run `$V sql ao-owner-update 'UPDATE journal_lines SET amount_minor = 1'`. The output is `journal_lines is append-only: UPDATE is not allowed`, with `HINT:  Ledger rows are never changed; post a reversing journal entry to correct one.` and exit code 1.
- **Owner delete.** Run `$V sql ao-owner-delete 'DELETE FROM journal_entries'`. The output is `journal_entries is append-only: DELETE is not allowed` with exit code 1.
- **Reversal.** Post the mirror of the original entry (credit account 1, debit account 2, same amount) with a new key. The response is 201.
- **Proof.** Run `$V sql ao-after --as svc 'SELECT entry_id, account_id, direction, amount_minor FROM journal_lines ORDER BY id'`. The original lines are unchanged and the reversal lines follow them.

## Gotchas

- Owner `TRUNCATE` on `accounts` or `journal_entries` without CASCADE fails with a foreign-key error (0A000) before the trigger runs. Only `TRUNCATE journal_lines`, or `... CASCADE`, reaches the trigger. Both outcomes refuse the change.
- The owner can still disable triggers or drop them. That bypass is known and out of scope, so do not report it as a regression.
- `ledger_svc` has no USAGE on sequences. Raw SQL that calls `currval()` as svc fails with `permission denied for sequence`. That is unrelated to append-only. Post through the API instead.
