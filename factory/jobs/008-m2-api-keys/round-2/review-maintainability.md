VERDICT: PASS

Commands file HEAD 0addcc4 matches the worktree HEAD. Build, test, vet and lint all exit 0.

Round 1 item 1 (stale `.mex/` and `CLAUDE.md`) is fixed. Each place I named now matches the code:
- `.mex/ROUTER.md:36` has the new Current Project State bullet. `:42` and `:46` narrow the not-built list to OAuth2 and serving from `cmd/ledger`. The `ledger_app` line mentions the `api_keys` SELECT.
- `.mex/context/stack.md` roles line, `conventions.md` (`internal/auth` in the package list and layout, plus the `api_keys` owner-only write rule), `architecture.md` (every request authenticated first, idempotency scoped to the client id, Auth component), `setup.md` (`ledger apikey` step, pepper rule) and `AGENTS.md` commands are all updated.
- `.mex/patterns/add-idempotent-write-endpoint.md` step 2 now points at `api.New(db, authn)` and `auth.ClientID`.
- `CLAUDE.md` has the `apikey` commands, the pepper note in Environment Variables and the Architecture flow line.
- `last_updated` is bumped on the changed scaffold files.

Nits from round 1 are also resolved. `separatorIdx` is gone, and `lookup` has a shorter comment.

Checklist:
- `api_keys` is not a ledger table and is written only by `internal/auth` (owner CLI). No handler writes it. The ledger service rule is unaffected.
- Naming is snake_case. No money fields were added.
- Migration 0007 follows `add-migration.md` (new version, up and down, grants in the migration). The idempotent write pattern is followed, and its doc is updated.
- No dead code or speculative abstraction. The nil-authenticator panic and the `!ok` guard in `idempotent` are small, tested defences.
- `API_KEY_PEPPER` was already in `.env.example` and CLAUDE.md Environment Variables, and both are updated to describe it.
