-- 0006_function_search_path_pg_temp down: back to the 0004 pinned path
-- (current schema only, with pg_temp implicitly searched first).

DO $$
BEGIN
    EXECUTE format('ALTER FUNCTION check_journal_entry_balanced() SET search_path = %I', current_schema());
    EXECUTE format('ALTER FUNCTION reject_ledger_mutation() SET search_path = %I', current_schema());
END;
$$;
