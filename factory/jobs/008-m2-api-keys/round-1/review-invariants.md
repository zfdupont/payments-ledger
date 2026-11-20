VERDICT: PASS

Reviewed at HEAD a2d90e41600b7d4f473895700952755b2a1ab79f (matches commands.md). Build, test, vet and lint all exit 0 there.

No defects against the ledger invariants. Checklist results:

1. Balanced entries: no change to journal_entries, journal_lines or the balance triggers. The only API diff is client id sourcing and the auth wrapper, so database-enforced balance is unaffected.
2. Append-only: migrations 0001 to 0006 are untouched (the diff shows only added migration files). `api_keys` is not a ledger table. Its only UPDATE is `revoked_at = coalesce(revoked_at, now())` in `internal/auth/store.go` `Revoke`, run by the owner through the CLI. It has no DELETE, and the rows are kept. `ledger_app` gets `GRANT SELECT ON api_keys` only (`migrations/0007_api_keys.up.sql:25`), and `api_keys_grants_test.go` checks INSERT, UPDATE, DELETE and TRUNCATE are denied.
3. Idempotency: `internal/api/router.go` `New` rejects a nil authenticator and wraps the whole mux. `internal/api/idempotency.go` scopes the `(client_id, idempotency_key)` primary key to the authenticated client id and removes `anonymousClientID`. If no client id is in the context it returns 500, so it never falls back to a shared key space. The key check, the insert and the ledger write still share one transaction, and replay and conflict handling are unchanged. `TestClientsHaveSeparateIdempotencyKeySpaces` covers two clients sharing a key. `ledger apikey create/revoke/list` are owner CLI operations, not HTTP write endpoints. `revoke` is idempotent and keeps the original timestamp.
4. Outbox: this job adds no events and no Kafka publishing.
5. Money: nothing in this job touches money. There are no floats.
6. Migrations: `0007_api_keys.{up,down}.sql` is new and versioned. It has constraints on `key_hash` length (32 bytes), `client_id` and `prefix`, and a UNIQUE `prefix`. 0007 follows 0006, which was already taken, as build.md notes.

Non-blocking observations (no change needed):
- `internal/auth/middleware.go` runs HMAC against a zero hash for unknown prefixes, uses `hmac.Equal`, and returns one 401 body for malformed, unknown, wrong-secret and revoked keys.
- The pepper placeholder check is shared through `auth.CheckPepper` by both the CLI and `NewAuthenticator`.
