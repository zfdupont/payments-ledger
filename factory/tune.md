# Tune 2026-11-20
8 jobs reviewed (001-008), all 8 finished (merged); record is sufficient. All 6 `## Foundations` backlog items are checked.

1. Answer to tune-request.md: `tests: thin` is no longer accurate. Set `tests: ok`, and make the real safety check a merge gate that fails when DB tests skip.
   Kind: drift  Impact: high
   Change: in factory/factory.yaml:
     tests: ok
     merge_gate: [test]
     commands:
       test: bash -c 'set -a; . "$(git rev-parse --path-format=absolute --git-common-dir)/../.env"; set +a; out=$(go test -count=1 -v ./... 2>&1); rc=$?; printf "%s\n" "$out" | grep -E "^(ok|FAIL|--- FAIL|--- SKIP)"; [ $rc -eq 0 ] && ! printf "%s\n" "$out" | grep -q -- "--- SKIP"'
   Keep `escalate: [deletes tests]` as is (also see item 4). Optional later step: do the job-003 backlog item "strict mode for DB tests (LEDGER_REQUIRE_DB=1)" so dbtest fails instead of skipping. The test command can then be `LEDGER_REQUIRE_DB=1 go test -count=1 ./...` plus the `.env` sourcing.
   Evidence:
   - The thin-tests rule (factory_config.py THIN_TESTS_PATHS = ["src/", "scripts/"], glob `**/scripts`) cannot match any Go path here. The code lives in cmd/, internal/ and migrations/, and the repo has no src/. Across 8 jobs the only file it matched was `.claude/skills/verify-ledger/scripts/vl` (job 008), which is verification tooling outside `go build ./...`. So it never guarded ledger code. It only stopped a clean job.
   - The suite is not thin: 15 `_test.go` files with 1961 lines, against 1198 lines of non-test Go. Every code package (cmd/ledger, internal/api, auth, ledger, migrate) has tests. CI (.github/workflows/ci.yml) fails on any `--- SKIP`.
   - The real gap is that the gate checks nothing. `merge_gate: []` means auto-approve reran no command for 002-007 (decision.md "merge_gate green" holds vacuously). Plain `go test ./...` exits 0 with 28 skipped DB tests when no DB env is set (run in the scratch checkout). The DB tests are what prove balance, append-only, idempotency, the role grants and auth. The command above found `.env` through the git common dir and ran in 3.2s with 0 skips in the scratch checkout. The job-001 backlog item "Set merge_gate: [test]" is still open.
   - Recurrence: M4 and M8 in milestones.md are `[VERIFY-SKILL: before merge]` and will edit `scripts/vl` again, so they would stop the same way.
   - The plugin SKILL.md `## milestone` step 6 says `[ESCALATE` "is the only reason a milestone job stops for a human", but its next bullet stops on any escalate-hit `hit`. That is how 008 stopped.

2. Have the builder commit the `.mex/` and CLAUDE.md update on the job branch, so it stops costing a rework round.
   Kind: repeated-finding  Impact: high
   Change: add a line to `## Conventions` in factory/milestones.md, and to the spec-writer's definition of done for full-lane specs: "Last step: run `using-mex-scaffolds` and update `.mex/` and `CLAUDE.md` (Commands, Environment Variables, Architecture) on the job branch, in the same job. Do not defer it to the orchestrator." In .claude/agents/factory-review-maintainability.md, change the checklist line to "`.mex/` and `CLAUDE.md` are updated on the job branch when the change alters documented behavior; deferring to the orchestrator is a CHANGES". In factory-review-logic.md, add "Docs and scaffold freshness belong to the maintainability reviewer; do not rule on them".
   Evidence: stale docs were flagged in 4 of 8 jobs. 001: approver decision.md and the maintainability note. 002 round-1 review-maintainability (CLAUDE.md env vars) was the only CHANGES in that job. 007 round-1 review-maintainability item 1. 008 round-1 review-maintainability item 1 was the only CHANGES and the sole reason for round 2. In 008, build.md says ".mex/ not updated here ... left to the orchestrator", and round-1 review-logic says "The orchestrator owns that step", which contradicts maintainability in the same round. Stale-doc fixes also landed after merge: d1d9c36 "mex: fix stale internal/api reference" and 7f54fca "mex: fix PostEntry reference".

3. Scope the contract-api reviewer to the HTTP surface.
   Kind: cut-reviewer  Impact: medium
   Change: in factory/factory.yaml under reviewers, `- name: contract-api` add `paths: ["internal/api/**", "internal/auth/**", "cmd/ledger/**"]`.
   Evidence: 0 CHANGES in 11 rounds across 8 jobs (board.json history). In 6 jobs (001, 002, 003, 004, 006, 007) its review says the HTTP contract is not applicable or not touched (round-1/review-contract-api.md). It only had real material in 005 and 008, both of which touch internal/api or internal/auth and stay covered by these paths. invariants, logic, maintainability and security still run every round.

4. The mechanical `deletes tests` check does not see Go test deletions inside a file. Add the Go case to a reviewer checklist.
   Kind: reviewer-gap  Impact: medium
   Change: in .claude/agents/factory-review-logic.md Check list, add "No `func Test...` or `t.Run` case is removed or weakened (assertion dropped, `t.Skip` added) unless the spec says so; otherwise CHANGES."
   Evidence: plugin run/SKILL.md (Approval section) checks `deletes tests` only through deleted test files and removed `expect(`/`it(` lines. No Go test here uses those forms. A milestone job never spawns the approver (SKILL.md `## milestone` step 6). With item 1 removing the thin-tests stop, a removed Go test function would merge unseen. The suite now carries the DB-invariant proof (internal/ledger/balance_test.go, append_only_test.go, app_role_test.go, search_path_test.go).

5. Give QA the verify-ledger driver instead of relying on the builder's own Observable run.
   Kind: drift  Impact: medium
   Change: add .claude/agents/factory-qa.md. It runs `vl up`, drives the feature files under `.claude/skills/verify-ledger/features/` that the diff affects plus the milestone's Observable, writes evidence paths to round-N/review-qa.md, and runs `vl down`. In factory/factory.yaml set `qa: {agent: factory-qa, paths: ["internal/**", "cmd/ledger/**", "migrations/**", ".claude/skills/verify-ledger/**"]}`.
   Evidence: the skill landed in 3bbd592 (2026-11-20), after `qa: null` was set (f829e72). In 008, build.md step 5 shows the builder ran the Observable itself ("done by hand since I cannot invoke slash commands"), and no reviewer re-drove it. Only round-1 review-security mentions `vl`, and only its key handling. `vl up` takes about 15s according to `.claude/skills/verify-ledger/SKILL.md`.

6. Sharpen the conventions Verify Checklist so "tests pass" means DB tests ran.
   Kind: drift  Impact: low
   Change: in .mex/context/conventions.md Verify Checklist, change "`go test ./...` and `go vet ./...` pass" to "`go test -count=1 ./...` passes with `ADMIN_DATABASE_URL` set and 0 skipped tests, and `go vet ./...` passes".
   Evidence: the maintainability reviewer reads this checklist. A bare `go test ./...` passes with 28 skips (scratch checkout). Builders in 004 and 006 recorded a separate "no DATABASE_URL" run that also exited 0 (round-1/commands.md). CLAUDE.md already says "CI fails on skips".
