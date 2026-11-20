# Milestone job: build every step in order, one commit per step, no separate spec.

## Conventions
- One commit per step.
- Run the factory `commands` (build, test, vet, lint) after the last step.
- A step marked `[ESCALATE: why]` stops the milestone for the owner before merge.
- `[VERIFY-SKILL: before merge]` means the milestone breaks the `verify-ledger` skill (`.claude/skills/verify-ledger/`), so run `/maintain-verification-skill` as the last step. `[VERIFY-SKILL: after merge]` means it adds user-facing behavior the feature map does not cover yet, so run it after the merge. Either way, finish by driving the milestone's **Observable** with `verify-ledger`. Milestones without a marker (M1, M19) need no skill changes.


## M2. API keys: CLI issuance and authentication

**Goal:** Run the ledger as an authenticated service
**Steps:**
1. Add migration 0006 creating `api_keys` (`id`, `client_id`, `prefix` unique, `key_hash` bytea = HMAC-SHA256 of the secret with `API_KEY_PEPPER`, `created_at`, `revoked_at`), with `ledger_app` granted SELECT only.
2. Add `ledger apikey create --client <id>` (prints the full key once, stores only the prefix and peppered hash), `ledger apikey revoke <prefix>` and `ledger apikey list` (never prints secrets), all using `ADMIN_DATABASE_URL`; refuse to run when `API_KEY_PEPPER` is empty or `changeme`; tests for each subcommand.
3. Add `internal/auth` with middleware that reads `X-API-Key`, looks the key up by prefix, compares the hash with `hmac.Equal`, rejects missing, malformed, unknown and revoked keys with 401 in the existing JSON error shape, and puts the client id in the request context; tests for every case.
4. Make `api.New` take an authenticator and wrap every route with it; replace `anonymousClientID` in `internal/api/idempotency.go` with the authenticated client id, update the existing `internal/api` tests to authenticate, and add a test that two clients can use the same `Idempotency-Key` independently.
**Observable:** `go run ./cmd/ledger apikey create --client demo` prints a key once; `go run ./cmd/ledger apikey list` shows `demo` with its prefix and no secret; `go test ./internal/auth/... ./internal/api/...` passes.
**[VERIFY-SKILL: before merge]** Run `/maintain-verification-skill`. Step 4 puts auth on every route, so the `vl serve` readiness probe (expects 400 `idempotency_key_required`) and every `vl post` get 401. Add API key issuance to `vl up` (`ledger apikey create`), send `X-API-Key` from `vl post`, and add an `api-keys` feature file (create, list, revoke, 401 cases, two clients sharing one Idempotency-Key).

