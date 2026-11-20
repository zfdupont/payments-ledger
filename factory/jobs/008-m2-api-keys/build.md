## Round 1
Milestone M2, one commit per step (migration number adjusted: 0006 was already taken, so api_keys is `0007`; app role is `ledger_app`).
Commits:
- 9185f5f M2 step 1: add api_keys migration 0007 (ledger_app SELECT only)
- ea5e66f M2 step 2: ledger apikey create/revoke/list (peppered HMAC hashes)
- c08ba35 M2 step 3: internal/auth X-API-Key middleware with 401 JSON errors
- 642b5f3 M2 step 4: authenticate every route, scope idempotency keys to the client
- a2d90e4 M2 step 5: update verify-ledger skill for API keys (vl apikey, X-API-Key, api-keys feature)

Changed:
- Step 1: migrations/0007_api_keys.{up,down}.sql, internal/ledger/api_keys_grants_test.go
- Step 2: internal/auth/{key,store}.go (+ key_test.go, store_test.go), cmd/ledger/apikey.go (+ apikey_test.go), cmd/ledger/main.go, .env.example
- Step 3: internal/auth/middleware.go (+ middleware_test.go); cmd/ledger/apikey.go now uses auth.CheckPepper
- Step 4: internal/api/{router,idempotency}.go, internal/api/{db,idempotency,journal_entries}_test.go, new internal/api/auth_test.go
- Step 5: .claude/skills/verify-ledger/{SKILL.md,scripts/vl,serve/main.go,features/*.md} incl. new features/api-keys.md

Steps:
- [x] Step 1: migration 0007 `api_keys` (id, client_id, prefix UNIQUE, key_hash bytea CHECK 32 bytes, created_at, revoked_at); `GRANT SELECT ... TO ledger_app` only. Test: TestAppRoleAPIKeysSelectOnly (SELECT ok; INSERT/UPDATE/DELETE/TRUNCATE denied with 42501; unique prefix, hash length, empty client constraints).
- [x] Step 2: `ledger apikey create --client <id> | revoke <prefix> | list`, all on ADMIN_DATABASE_URL, all refuse an empty or `changeme` API_KEY_PEPPER before connecting. Key format `plk_<16 hex>_<64 hex>`; prefix is stored, hash = HMAC-SHA256(pepper, secret). Tests: TestAPIKeyRefusesWeakPepper, TestAPIKeyUsageErrors, TestAPIKeyCreate (full key printed once; DB row has no secret; list never prints it), TestAPIKeyRevokeAndList (cmd/ledger); TestNewKeyRoundTrips, TestParseKeyRejectsMalformed, TestCreateStoresPrefixAndHashOnly, TestCreateRejectsBadClientID, TestRevokeAndList (internal/auth).
- [x] Step 3: `auth.Authenticator.Middleware` reads `X-API-Key`, looks up by prefix, `hmac.Equal` on the hash, puts client id in ctx (`auth.ClientID`). 401 `api_key_required` for missing, 401 `api_key_invalid` for malformed/unknown/wrong secret/revoked (one body for all four so prefixes cannot be probed), 500 `internal` on DB error. Tests: TestMiddlewareAcceptsValidKey, TestMiddlewareRejects (9 subcases incl. duplicate header), TestMiddlewareAsServiceRole (works under `SET ROLE ledger_app`), TestMiddlewareDatabaseErrorIs500, TestClientIDAbsent, TestNewAuthenticatorRejectsWeakPepper.
- [x] Step 4: `api.New(db, authn)` (panics on nil authn); the authenticator wraps the whole mux in `ServeHTTP`, so unknown paths need a key too. `anonymousClientID` removed; the idempotency layer uses `auth.ClientID`. Existing api tests authenticate through `newRouter`/`do(router, apiKey, ...)`. Tests: TestEveryRouteRequiresAPIKey (every route plus an unrouted path, none/malformed/revoked key, no rows written), TestClientsHaveSeparateIdempotencyKeySpaces (same Idempotency-Key from two clients: two entries, two rows, each replays its own response, a conflicting body is still 422 within one client), TestNewRequiresAuthenticator.
- [x] Step 5 (VERIFY-SKILL, done by hand since I cannot invoke slash commands): `vl up` now generates a per-run pepper and runs `ledger apikey create --client demo` before `serve`; new `vl apikey <name> create|list|revoke`; `vl post` sends `X-API-Key` (latest key of `--client`, default demo; `--api-key`, `--no-api-key`) and redacts the secret in evidence; readiness probe and doctor use the demo key and also check an unauthenticated request gets 401; `serve/main.go` builds the production `auth.NewAuthenticator`; new `features/api-keys.md`; SKILL.md, README.md, idempotency.md, post-journal-entry.md, migrate-up.md updated (version 7, `api_keys` SELECT grant, no more `anonymous`).

Commands: build `go build ./...` -> pass; test `go test ./...` -> pass (run with the owner DATABASE URL from the dev .env pointing at the local compose Postgres, `-count=1`, 0 skips); vet `go vet ./...` -> pass; lint golangci-lint v2.15.0 -> 0 issues.

Observable / verify-ledger run (Docker available; isolated run `20261120T090654Z-9fd99c`, evidence `.verify/evidence/20261120T090654Z-9fd99c/`, gitignored, run brought down afterward):
- `vl up` succeeded end to end: migrated to version 7, seeded, `ledger apikey create --client demo` (exit 0), serve ready (probe with demo key got 400 idempotency_key_required); `vl doctor` -> healthy (including: unauthenticated POST is 401 api_key_required).
- `go run ./cmd/ledger apikey create --client demo` printed `client`, `prefix`, `key` (once) and the notice; `go run ./cmd/ledger apikey list` showed `demo` with its prefix, created time and `-` for revoked, no secret.
- Drove every recipe in features/api-keys.md: list/create (hash length 32 read back, no key column); POST as alice 201; no key 401 api_key_required with 0 idempotency rows; malformed, unknown, wrong-secret and revoked keys 401 api_key_invalid; unrouted path `/nope` 401 api_key_required; revoke (second revoke keeps the timestamp; unknown prefix exits 1 with `no api key with prefix ...`); two clients with `Idempotency-Key shared-1` got ids 3 and 4, two rows (alice, demo), each replayed its own response, and the other client's body gave 422 idempotency_key_reused; `ledger_svc` INSERT into api_keys got `permission denied`; `API_KEY_PEPPER=changeme` and empty both exit 1 with `API_KEY_PEPPER must be set to a secret value`. No full key appeared in any evidence file.

Notes:
- Migration is 0007, not 0006 as the milestone text says (0006 is `function_search_path_pg_temp`). The spec's `ledger_app` role name matched the repo.
- Missing vs invalid: only a missing/empty header gets a distinct code (`api_key_required`); everything else is `api_key_invalid`. A request with two `X-API-Key` headers is invalid.
- `cmd/ledger` still has no serve command; `internal/api.New` is only mounted by the verification shim, which now needs `API_KEY_PEPPER`. A later job that adds the real server must use `auth.NewAuthenticator` (refuses empty/`changeme` pepper).
- `.mex/` not updated here (CLAUDE.md asks for the `using-mex-scaffolds` update after a job; that is left to the orchestrator): architecture.md "Auth" component, stack.md roles line (ledger_app now also SELECT on api_keys), conventions.md package list (`internal/auth`) and setup.md (`ledger apikey` commands, `API_KEY_PEPPER`) are the places that need it.
- The `.env.example` pepper line gained a comment; its value stays `changeme`, so developers must set a real pepper before `ledger apikey` works.

## Round 2
Commits: 0addcc4 Update mex scaffold and CLAUDE.md for API keys; drop separatorIdx alias
Changed: .mex/AGENTS.md, .mex/ROUTER.md, .mex/context/{architecture,conventions,setup,stack}.md, .mex/patterns/add-idempotent-write-endpoint.md, CLAUDE.md, internal/auth/key.go, internal/api/idempotency.go
Review items addressed:
- review-maintainability item 1 (stale .mex/ and CLAUDE.md) -> updated on the job branch like d5a66dd: ROUTER.md (new Current Project State bullet for 0007 / `internal/auth` / `ledger apikey` / `api.New(db, authn)`; not-built list narrowed to OAuth2 and serving from `cmd/ledger`; `ledger_app` line mentions the `api_keys` SELECT), stack.md (roles line), conventions.md (`internal/auth` in package list and layout, `api_keys` owner-only write rule), architecture.md (every request incl. unknown paths authenticated first, idempotency scoped to client id, Auth component with key format, prefix lookup, HMAC-SHA256 with pepper, `hmac.Equal`), setup.md (`ledger apikey` step and `API_KEY_PEPPER` must not be empty or `changeme`), add-idempotent-write-endpoint.md step 2 (points at `api.New(db, authn)` and `auth.ClientID`), AGENTS.md commands, CLAUDE.md Commands, Environment Variables and Architecture flow line. `last_updated` bumped on changed scaffold files.
- Nit: dropped the `separatorIdx` alias in internal/auth/key.go (uses `prefixLen`). Nit: rewrapped the `lookup` comment in internal/api/idempotency.go.
Commands: build -> pass; test (-count=1, owner DB, 0 skips) -> pass; vet -> pass; lint -> 0 issues.
Notes: no behavior change; no new tests needed (docs and a constant alias only).
