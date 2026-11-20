VERDICT: PASS

No contract defects found. Commands at HEAD a2d90e4 all pass (build, test, vet, lint).

Checked:
- Idempotency semantics are unchanged apart from scoping. Missing key is 400 `idempotency_key_required`. Replay returns the stored response. A different body is 422 `idempotency_key_reused`. The concurrent-commit path (`replayCommitted`) also takes `clientID`. All three queries in `internal/api/idempotency.go` (lookup, insert, replay) use the authenticated client id, and `anonymousClientID` is gone. `TestClientsHaveSeparateIdempotencyKeySpaces` covers the same key from two clients, a replay for each, and a 422 within one client.
- Auth runs before the idempotency layer, so an unauthenticated request gets 401 before any key validation and writes no rows. `TestEveryRouteRequiresAPIKey` covers every registered route plus an unrouted path with missing, malformed and revoked keys, and checks that no rows are written.
- The 401 and 500 bodies from `internal/auth/middleware.go` use the same `{"error","message"}` shape and `application/json` content type as `apiError`. The 500 is the same `internal` code and message. Missing is `api_key_required`. Malformed, unknown, revoked, wrong-secret and duplicate-header keys all give one `api_key_invalid` body, so a caller cannot probe which prefixes exist.
- No amount fields are touched in this job.
- The breaking changes are stated and intended. Every route, including unknown paths, now needs `X-API-Key`. `api.New(db, authn)` now takes an authenticator and panics on nil. The milestone text and build.md notes both say this. The build notes also record the migration number change from 0006 to 0007.
- Tests exercise the contract through `Router.ServeHTTP` with request recorders against a real Postgres. Per-case middleware tests are in `internal/auth/middleware_test.go`.

Non-blocking notes (not defects):
- 401 responses have no `WWW-Authenticate` header. A custom `X-API-Key` header has no standard challenge scheme, so I left this alone.
- A later job that adds the real server must mount `auth.NewAuthenticator`, as build.md already notes.
