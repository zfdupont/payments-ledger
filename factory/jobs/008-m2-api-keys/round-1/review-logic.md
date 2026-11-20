VERDICT: PASS

Reviewed HEAD a2d90e4 (matches commands.md: build, test -count=1, vet and lint all exit 0).

No blocking defects. Checks against the checklist:

1. Idempotency: the primary key on (client_id, idempotency_key) and `ON CONFLICT DO NOTHING` still settle concurrent requests. `internal/api/idempotency.go` now passes the authenticated client id through `lookup`, the insert and `replayCommitted`. A conflicting hash still returns 422 within one client, and `TestClientsHaveSeparateIdempotencyKeySpaces` covers it.
2. Auth: `internal/auth/middleware.go` reads the key and parses it strictly. It looks the key up by prefix, uses `hmac.Equal` against a zero hash for unknown prefixes, and rejects revoked keys. Missing keys get 401 `api_key_required`. Malformed, unknown, wrong-secret, revoked and duplicate-header keys get 401 `api_key_invalid`. A DB error returns 500, not a pass-through. The error body shape matches the API's `{error,message}`.
3. Coverage: `api.New` panics on a nil authenticator. The authenticator wraps the whole mux, so unrouted paths also need a key. `TestEveryRouteRequiresAPIKey` checks that no rows are written on a 401.
4. Migration 0007: `ledger_app` gets SELECT only. `key_hash` is CHECKed to 32 bytes and `prefix` is unique. The grants test covers the denied statements.
5. CLI: all three subcommands run on `ADMIN_DATABASE_URL`. They refuse an empty or `changeme` pepper before connecting. `Create` stores only the prefix and hash and retries on a prefix collision (23505). `Revoke` keeps the original `revoked_at`. `List` never reads `key_hash`.
6. Not applicable here: the outbox relay, Temporal and ingestion are not touched by this job.

Non-blocking notes (no action required):
- Migration number is 0007, not the milestone's 0006, because 0006 was taken. build.md records this.
- `.mex/` is not updated, as build.md says. The orchestrator owns that step (architecture "Auth", conventions package list, setup commands and `API_KEY_PEPPER`).
- `internal/api/idempotency.go`, the comment above `lookup`, is over-long for one line. This is cosmetic.
