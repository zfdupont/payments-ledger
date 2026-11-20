# API keys

An operator issues API keys with the `ledger apikey` CLI (create, list, revoke), run as the database owner with `ADMIN_DATABASE_URL` and a real `API_KEY_PEPPER`. A client sends its key in the `X-API-Key` header on every request. A missing, malformed, unknown or revoked key gets 401 and writes nothing. The authenticated client id scopes the client's idempotency keys.

## Sub-features

- `keys-create` prints the full key once (`plk_<16 hex>_<64 hex>`) with its prefix, and stores only the prefix and a peppered hash.
- `keys-list` shows client, prefix, created and revoked time, and never a secret.
- `keys-revoke` marks a key revoked by prefix; the key then gets 401. Revoking twice is a no-op; an unknown prefix is an error.
- `keys-pepper-refused` makes every `ledger apikey` subcommand refuse to run when `API_KEY_PEPPER` is empty or `changeme`.
- `keys-401-missing` returns 401 `api_key_required` when `X-API-Key` is absent.
- `keys-401-invalid` returns 401 `api_key_invalid` for a malformed, unknown, wrong-secret or revoked key (one response for all four).
- `keys-401-every-route` applies to every path, including paths with no route.
- `keys-client-scoped` lets two clients use the same `Idempotency-Key` independently.

## How to get to it (user POV)

- CLI: `ledger apikey create --client <id>`, `ledger apikey revoke <prefix>`, `ledger apikey list`.
- HTTP: any request with an `X-API-Key` header.

## Driving it with vl

Preconditions:

- Baseline run, doctor healthy. Let `B` be the balanced body from `post-journal-entry.md`. Evidence for `vl apikey` and `vl post` is in `.verify/evidence/$VL_RUN/`; the full key is redacted there and kept only in the run dir.

- **List the baseline key.** Run `$V apikey keys-list-demo list`. A header line `PREFIX CLIENT CREATED REVOKED` and one row for `demo` with a `plk_` prefix and `-` under REVOKED. No 64-hex secret appears anywhere in the output. (`vl up` already ran `create demo`; read its evidence in `apikey-create-demo.txt`: `client: demo`, `prefix: plk_...`, `key: plk_..._<redacted>`, exit code 0.)
- **Create.** Run `$V apikey keys-create-alice create alice`. The output has `client: alice`, `prefix: plk_...`, a `key:` line (redacted in evidence only) and the "shown once" notice. Run `$V apikey keys-list list`: `alice` and `demo` both appear. Read back with `$V sql keys-rows 'SELECT client_id, prefix, octet_length(key_hash) FROM api_keys ORDER BY id'`: the hash length is 32 for each row, and there is no column holding the key.
- **Authenticate.** Run `$V post --client alice keys-alice-ok key-a "$B"`. The response is `201`.
- **Missing key.** Run `$V post --no-api-key keys-nokey key-b "$B"`. The response is `401` with `{"error":"api_key_required","message":"X-API-Key header is required"}`. Read back `$V sql keys-nokey-rows --as svc "SELECT count(*) FROM idempotency_keys WHERE idempotency_key='key-b'"`: 0.
- **Malformed and unknown.** Run `$V post --api-key not-a-key keys-malformed key-c "$B"`, then `$V post --api-key plk_0000000000000000_$(printf '0%.0s' $(seq 64)) keys-unknown key-c "$B"`. Both return `401` with `{"error":"api_key_invalid","message":"API key is invalid"}`.
- **Wrong secret.** Take alice's key from `.verify/run/$VL_RUN/keys/alice`, change its last character, pass it with `--api-key`. The response is the same 401 `api_key_invalid`.
- **No route.** `curl -sS -i $LEDGER_URL/nope` (after `eval "$($V env)"`). The response is 401 `api_key_required`, not 404.
- **Revoke.** Run `$V apikey keys-create-temp create temp`, read the prefix from its output, run `$V post --client temp keys-temp-ok key-d "$B"` (201), then `$V apikey keys-revoke revoke <prefix>` (`revoked <prefix>`), then `$V post --client temp keys-temp-revoked key-e "$B"`. The last response is 401 `api_key_invalid`. `$V apikey keys-list2 list` shows a timestamp under REVOKED for `temp`. Revoking again prints `revoked <prefix>` and leaves the timestamp unchanged. `$V apikey keys-revoke-unknown revoke plk_ffffffffffffffff` exits non-zero with `no api key with prefix plk_ffffffffffffffff`.
- **Two clients, one Idempotency-Key.** Run `$V post --client demo keys-scope-demo shared-1 "$B"` and `$V post --client alice keys-scope-alice shared-1 "$B2"` where `B2` is a different balanced body (for example 2000 instead of 1250). Both return `201` with different ids. Read back `$V sql keys-scope-rows --as svc "SELECT client_id, idempotency_key FROM idempotency_keys WHERE idempotency_key='shared-1' ORDER BY client_id"`: one row for `alice`, one for `demo`. Replay each with its own body: the original response comes back and the row count stays 2. Send `B2` as `demo` with `shared-1`: 422 `idempotency_key_reused`.
- **Pepper refusal.** Run the CLI by hand with `eval "$($V env)"` then `ADMIN_DATABASE_URL=$ADMIN_DATABASE_URL API_KEY_PEPPER=changeme go run ./cmd/ledger apikey list`. It exits non-zero with `API_KEY_PEPPER must be set to a secret value`. Repeat with `API_KEY_PEPPER=` (empty).

## Gotchas

- `vl post` sends the latest key issued for the client. After you revoke the only key of a client, `vl post --client <id>` gets 401 by design. Issue a new key for a clean one.
- The same 401 `api_key_invalid` covers malformed, unknown, wrong-secret and revoked keys on purpose, so a caller cannot tell which prefixes exist or were revoked. Use `vl apikey list` to see the real state.
- The service role (`ledger_svc`) can read `api_keys` but not write it. Prove that with `$V sql keys-svc-insert --as svc "INSERT INTO api_keys (client_id, prefix, key_hash) VALUES ('x','plk_x',decode(repeat('00',32),'hex'))"`, which fails with `permission denied for table api_keys`. Issuance only works as the owner, through `ledger apikey`.
- Keys are only comparable per run: the pepper is generated per run, so a key from another run never authenticates.
- No OAuth2 yet. API keys are the only authentication.
