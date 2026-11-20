# Roadmap answers 2026-11-20

Scope: Phase 1 from CLAUDE.md.

## Chosen goals
1. Run the ledger as an authenticated service
2. Accounts, transfers and balances through the API
3. Ledger events on Redpanda via the transactional outbox
4. Ingest external payment events with retries and dedup
5. Reconcile the ledger against the external source
6. EXPLAIN write-up for one tuned slow query (the Phase 1 part of candidate 6 only; health, metrics, container image and Compose app service are not chosen)

## Answers

### 1. Run the ledger as an authenticated service
- Which OAuth2 issuer should local dev and tests use? Mock issuer in Compose (Recommended)
- How are API keys issued and revoked? CLI subcommand (Recommended)
- Should authorization be split by scope? Per-account permissions

### 2. Accounts, transfers and balances through the API
- What does an account carry? Currency + type (Recommended)
- What lifecycle does a transfer have? Both
- Should the ledger refuse transfers that overdraw an account? allow_negative flag (Recommended)

### 3. Ledger events on Redpanda via the transactional outbox
- What format should events use? Versioned JSON envelope (Recommended)
- What ordering should consumers be able to rely on? Key by entry id (Recommended)
- What happens to outbox rows after publish? published_at + prune (Recommended)

### 4. Ingest external payment events with retries and dedup
- Which external API is the source? In-repo fake provider (Recommended)
- Webhooks, polling, or both? Both (Recommended)
- Which external event types map to ledger entries? + payouts

### 5. Reconcile the ledger against the external source
- What is reconciled against what? Both
- What happens on a mismatch? Record + human reverses (Recommended)
- How is a run triggered? Daily schedule + API (Recommended)

### 6. EXPLAIN write-up
- Which query should the EXPLAIN write-up tune? Balance/statement (Recommended)

## Extras
- Keep $0, local only
