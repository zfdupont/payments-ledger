# Idempotent writes

Every write route requires an `Idempotency-Key` header. The first successful request for a key stores its exact response. A replay with the same key and the same request returns the stored response byte for byte and writes nothing new. A different request with a used key is refused.

## Sub-features

- `idem-key-required` returns 400 `idempotency_key_required` when the header is missing.
- `idem-key-too-long` returns 400 `idempotency_key_invalid` for keys over 255 bytes.
- `idem-replay` returns the original status and body for the same key and body, with no new rows.
- `idem-reuse-refused` returns 422 `idempotency_key_reused` for the same key with a different body.
- `idem-failure-not-stored` leaves a key free for a corrected retry after a 4xx.

## How to get to it (user POV)

- HTTP `POST /journal-entries` with a valid `X-API-Key`, with or without the `Idempotency-Key` header.

## Driving it with vl

Preconditions:

- Baseline run, doctor healthy. `$V post` sends the `demo` client's API key, so every response below is for client `demo`. Let `B` be the balanced body from `post-journal-entry.md`.

- **Missing key.** Run `$V post idem-nokey - "$B"`. The response is `400` with `{"error":"idempotency_key_required","message":"Idempotency-Key header is required"}`.
- **Key too long.** Run `$V post idem-longkey "$(printf 'k%.0s' $(seq 256))" "$B"`. The response is `400` with `idempotency_key_invalid`.
- **First write.** Run `$V post idem-first idem-1 "$B"`. The response is `201` with `{"id":N}`.
- **Replay.** Run `$V post idem-replay idem-1 "$B"`. The response is `201` with the identical body `{"id":N}`.
- **Reuse with a different body.** Run `$V post idem-reuse idem-1 '{"description":"other","lines":[]}'`. The response is `422` with `{"error":"idempotency_key_reused","message":"Idempotency-Key was already used with a different request"}`.
- **Failed request leaves the key free.** Post an unbalanced body with `idem-2` (the response is 422). Then post the corrected balanced body with `idem-2`. The response is 201 with a new id.
- **Side-effect proof.** Run `$V sql idem-entries --as svc "SELECT count(*) FROM journal_entries WHERE description='sale'"`. The count is 1 per distinct successful key. Run `$V sql idem-keys --as svc "SELECT idempotency_key,response_status,convert_from(response_body,'UTF8') FROM idempotency_keys ORDER BY created_at"`. Only 2xx responses are stored, one row per key.

## Gotchas

- The request hash covers method, path and raw body bytes. Reformatting the JSON (spaces, key order) counts as a different request and gives 422, not a replay.
- Keys are scoped by the authenticated client id. The same `Idempotency-Key` from two clients is two independent records (see `api-keys.md`, `keys-client-scoped`). Within one client the rules above apply.
- A request without a valid API key is a 401 before the idempotency layer runs, so `idem-key-required` needs a valid key. `$V post` supplies one.
- Prove a replay with the row count. Two 201 responses alone do not show that nothing was written twice.
- Concurrent same-key requests are settled by the primary key. To verify that, send both in parallel (`&` plus `wait`). Expect one row and two identical 201 responses.
