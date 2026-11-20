-- 0005_app_role down: revoke the grants in this schema.
--
-- The role itself is cluster-wide and may serve other schemas, so it is not
-- dropped.

REVOKE SELECT, INSERT ON accounts, journal_entries, journal_lines, idempotency_keys FROM ledger_app;

DO $$
BEGIN
    EXECUTE format('REVOKE USAGE ON SCHEMA %I FROM ledger_app', current_schema());
END;
$$;
