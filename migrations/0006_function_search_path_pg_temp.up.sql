-- 0006_function_search_path_pg_temp: put pg_temp last in the pinned search_path.
--
-- Postgres searches pg_temp first for relations unless it is listed in
-- search_path explicitly. The path 0004 pinned (SET search_path FROM CURRENT)
-- does not list it, so any role with TEMP on the database (PUBLIC by default,
-- so ledger_app and ledger_svc too) could create a temp table named
-- journal_lines holding balancing rows and make check_journal_entry_balanced()
-- read it instead of the real table, committing an unbalanced entry.
--
-- This re-pins both functions to the current schema followed by pg_temp, which
-- searches the temp schema last. FROM CURRENT cannot express that, so the
-- value is built with format(). It works for per-test schemas and for the real
-- schema alike. 0004 was already applied in dev databases, so it is not edited.
--
-- No BEGIN/COMMIT and no schema qualification: the caller owns the
-- transaction and the search_path.

DO $$
BEGIN
    EXECUTE format('ALTER FUNCTION check_journal_entry_balanced() SET search_path = %I, pg_temp', current_schema());
    EXECUTE format('ALTER FUNCTION reject_ledger_mutation() SET search_path = %I, pg_temp', current_schema());
END;
$$;
