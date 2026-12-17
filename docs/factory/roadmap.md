# Roadmap

## Run the ledger as an authenticated service
`go run ./cmd/ledger` applies migrations, serves on `HTTP_ADDR` as a least-privilege DB role, and accepts only requests carrying a valid OAuth2 client-credentials token (mock issuer in Compose) or a CLI-issued peppered API key, authorized per account, with idempotency keys scoped to the authenticated client.

- [x] M1 Migration runner and least-privilege app role
- [x] M2 API keys: CLI issuance and authentication
- [x] M3 OAuth2 client credentials with a mock issuer
- [ ] M4 Per-account permissions and serving from cmd/ledger

## Accounts, transfers and balances through the API
a client can create currency-and-type accounts with an `allow_negative` flag, post immediate transfers and two-phase holds (authorize, capture, void), reverse an entry by id, and read balances and statements, with every rejection mapped to a stable typed error.

- [ ] M5 Typed accounts and the account API
- [ ] M6 Transfers with overdraft protection and reversals
- [ ] M7 Two-phase holds: authorize, capture, void
- [ ] M8 Balances, statements and stable error codes

## Ledger events on Redpanda via the transactional outbox
every committed ledger change writes a versioned JSON envelope to the outbox in the same transaction, and a relay publishes it at least once to `OUTBOX_TOPIC` keyed by entry id, marks it `published_at`, and prunes old published rows.

- [ ] M9 Outbox rows in the ledger transaction
- [ ] M10 Outbox relay to Redpanda
- [ ] M11 Event contract and a deduplicating consumer

## Ingest external payment events with retries and dedup
charges, refunds and payouts from an in-repo rate-limited fake provider, received by webhook and backfilled by polling, are posted exactly once through the ledger write path by Temporal workflows.

- [ ] M12 In-repo fake payment provider
- [ ] M13 Temporal worker and exactly-once posting of external events
- [ ] M14 Polling ingestion with backfill
- [ ] M15 Webhook receiver

## Reconcile the ledger against the external source
a daily Temporal schedule and an on-demand API run internal consistency checks and a per-day comparison against the provider's transaction list, record every mismatch as a discrepancy with an event, and let an operator resolve each one, by reversing entry where money is wrong.

- [ ] M16 Discrepancy store and internal consistency checks
- [ ] M17 External reconciliation, daily and on demand
- [ ] M18 Discrepancy review and resolution

## EXPLAIN write-up
the repo documents tuning the account balance and statement query on a seeded large dataset, with before and after plans.

- [ ] M19 EXPLAIN write-up for the balance and statement query
