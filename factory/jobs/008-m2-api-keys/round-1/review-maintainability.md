VERDICT: CHANGES

Commands file (HEAD a2d90e4, matches worktree HEAD): build, test, vet, lint all exit 0. Code structure is sound: api_keys is not a ledger table and is written only by `internal/auth` (not handlers); naming is snake_case; migration 0007 follows add-migration.md (new version, up and down, grants in the migration); `API_KEY_PEPPER` was already in `.env.example` and CLAUDE.md Environment Variables; no dead code or speculative abstraction found. One real defect:

1. `.mex/` scaffold and `CLAUDE.md` are not updated (no `.mex/` or `CLAUDE.md` file is in `git diff main...HEAD`), and the change alters documented behavior. build.md defers this to the orchestrator, but the previous milestone (007) committed its scaffold update on the job branch (d5a66dd) before merge, and the checklist requires it. Stale statements that are now false or missing:
   - `/Users/zfdupont/payments-ledger/.mex/ROUTER.md:40` says the router is "not served until auth lands", and `:44` lists "OAuth2 client credentials and API key auth" as not built. Add a Current Project State bullet for migration 0007 / `internal/auth` / `ledger apikey` / authenticated `api.New(db, authn)`, and narrow the not-built line to OAuth2 plus serving the API from `cmd/ledger`.
   - `.mex/context/stack.md:60` says `ledger_app` is "SELECT and INSERT only on ledger and idempotency tables"; it now also has SELECT only on `api_keys`.
   - `.mex/context/conventions.md:49` and `:55` package list omits `internal/auth` (keys, store, middleware) and the `api_keys` table's owner-only write rule.
   - `.mex/context/architecture.md:71` and `:77`: the HTTP API line should say every request, including unknown paths, goes through the `Authenticator` first and idempotency keys are scoped to the authenticated client id. The Auth component should describe the `plk_<16hex>_<64hex>` format, prefix lookup, HMAC-SHA256 with the pepper, and `hmac.Equal`.
   - `.mex/context/setup.md:56` and `:68`: add `ledger apikey create --client <id> | revoke <prefix> | list` (owner role, `ADMIN_DATABASE_URL`) and note `API_KEY_PEPPER` must not be empty or `changeme` for it.
   - `.mex/patterns/add-idempotent-write-endpoint.md:43` step 2 ("Authenticate ... and scope the key to the client") should point at `auth.ClientID` and the `api.New(db, authn)` wrapping.
   - `/Users/zfdupont/payments-ledger/CLAUDE.md` Commands (around line 34): add the `go run ./cmd/ledger apikey ...` commands. The `API_KEY_PEPPER` entry in Environment Variables can note it is used by `ledger apikey` and the authenticator.

Non-blocking notes (no action required): `internal/auth/key.go:27` `separatorIdx` is an alias for `prefixLen` and could be dropped; `internal/api/idempotency.go:176` comment on `lookup` runs long after the edit.
