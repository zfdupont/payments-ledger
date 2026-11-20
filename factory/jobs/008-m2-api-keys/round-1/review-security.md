VERDICT: PASS

Reviewed HEAD a2d90e4 against main. Commands record (build, test, vet, lint) is all exit 0 at the same sha.

Checklist:
- Write endpoints authenticate: internal/api/router.go:46-60. `New` panics on a nil authenticator, and `ServeHTTP` wraps the whole mux, so every path (including unrouted ones) needs a key. `idempotent` (idempotency.go:64-69) also fails closed with 500 when no client id is in the context. `TestEveryRouteRequiresAPIKey` covers this.
- Tokens (OAuth2 issuer/audience/expiry/signature): not in scope for M2, which is API keys only. No OAuth code was added or touched. Not a defect for this job.
- API key storage and compare: migrations/0007_api_keys.up.sql stores only the prefix and a 32-byte HMAC-SHA256(pepper, secret). internal/auth/key.go:44-48 builds the hash. internal/auth/middleware.go:100 compares with `hmac.Equal`. An unknown prefix is compared against a zero hash, so the compute cost matches. Revocation is checked after the compare. Missing, malformed, unknown and revoked keys all get 401 with the existing JSON error shape. Unknown, wrong-secret and revoked keys share one body, so prefixes cannot be probed. A duplicate header is rejected. The pepper is rejected when empty or `changeme` in both the CLI (`cmd/ledger/apikey.go:21`) and `NewAuthenticator`.
- Privilege: `ledger_app` gets SELECT only on `api_keys`, and the test checks INSERT, UPDATE, DELETE and TRUNCATE are denied. Issuance and revocation run only on `ADMIN_DATABASE_URL`.
- Idempotency scoping: `anonymousClientID` is removed. Lookup and insert use the authenticated client id, and the primary key is (client_id, idempotency_key). `TestClientsHaveSeparateIdempotencyKeySpaces` covers two clients sharing one key.
- Secrets: the full key is printed once by `create` and never stored or logged. `list` and `Revoke` never read the hash. The middleware 500 path returns a fixed body with no detail. The `.env.example` value stays `changeme`. `.env` and `.verify/` are gitignored. No real key or secret appears in the diff. In the verify-ledger `vl` script the key file is written with umask 077 under the gitignored run dir, and the key is redacted in evidence and in the `post` output.
- SQL: every query in `internal/auth` and `internal/api` uses `$n` parameters. No string-built SQL from request input.

Non-blocking notes (no action required):
1. internal/auth/middleware.go:94-98: a DB error returns 500, not 401. This is correct fail-closed behavior and is tested.
2. `Create` accepts any client id up to 255 bytes without control characters. The id comes from an admin CLI, not from request input, so this is fine.
