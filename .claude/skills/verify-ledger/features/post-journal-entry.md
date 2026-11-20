# Post a journal entry

A client posts a double-entry journal entry to `POST /journal-entries`. A balanced entry (per currency, debits equal credits, at least one line) is stored with its lines and returns `201 {"id":N}`. The database rejects any other entry at commit and writes nothing.

## Sub-features

- `je-post-balanced` stores a balanced entry and its lines, and returns 201 with the entry id.
- `je-multi-currency` accepts an entry that balances separately in each currency.
- `je-reject-unbalanced` returns 422 `constraint_violation` naming the currency and both sums.
- `je-reject-no-lines` returns 422 `constraint_violation` `journal entry N has no lines`.
- `je-reject-unknown-account` returns 422 `constraint_violation` with the generic message.
- `je-reject-bad-body` returns 400 `invalid_body` for unknown fields, non-integer amounts, or trailing JSON.

## How to get to it (user POV)

- HTTP `POST /journal-entries` with `Content-Type: application/json`, an `X-API-Key` header and an `Idempotency-Key` header.

## Driving it with vl

Preconditions:

- Baseline run, doctor healthy. `$V post` sends the `demo` client's API key by default. Accounts 1 and 2 exist (`$V sql accts --as svc 'SELECT id,name FROM accounts'`).

- **Post balanced.** Run `$V post je-balanced je-1 '{"description":"sale","lines":[{"account_id":1,"direction":"debit","amount_minor":1250,"currency":"USD"},{"account_id":2,"direction":"credit","amount_minor":1250,"currency":"USD"}]}'`. The response is `HTTP/1.1 201 Created` with body `{"id":N}`.
- **Read back rows.** Run `$V sql je-balanced-rows --as svc 'SELECT e.id,e.description,l.account_id,l.direction,l.amount_minor,l.currency FROM journal_entries e JOIN journal_lines l ON l.entry_id=e.id ORDER BY l.id'`. Two lines for entry N: debit 1250 USD on account 1, credit 1250 USD on account 2.
- **Multi-currency.** Post USD 100 debit/credit plus EUR 50 debit/credit in one entry with key `je-2`. The response is 201.
- **Unbalanced.** Run `$V post je-unbalanced je-3` with a debit of 100 and a credit of 99 USD. The response is `422` with `{"error":"constraint_violation","message":"journal entry N is unbalanced in USD: debits 100 <> credits 99"}`.
- **No lines.** Run `$V post je-nolines je-4 '{"description":"empty","lines":[]}'`. The response is `422` and the message is `journal entry N has no lines`.
- **Unknown account.** Post a balanced entry that uses `account_id` 999 with key `je-5`. The response is `422` and the message is `request violates a database constraint`.
- **Bad body.** Post `amount_minor: 1.5`, or add an extra field `"memo":"x"`, with key `je-6`. The response is `400` with `{"error":"invalid_body",...}`.
- **Proof of no write.** Run `$V sql je-after-rejects --as svc 'SELECT id, description FROM journal_entries ORDER BY id'`. Only the entries that got 201 are listed. Rejected ids appear as gaps.

## Gotchas

- Rejected entries still use up sequence ids, so the next successful id jumps. Do not treat the gap as a bug.
- The balance check is a deferred trigger, so it fires at commit. The error message names the id of the rolled-back entry, which never appears in the table.
- The JSON error escapes `<>` as `<>`. Assert on that exact text, or decode the JSON first.
- `direction` must be exactly `debit` or `credit`, and `currency` must be three uppercase letters. Both are row CHECKs and return 422 with the generic constraint message.
- There is no GET route. Read-back is SQL only until a read API exists.
