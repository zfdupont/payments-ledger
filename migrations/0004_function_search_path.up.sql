-- 0004_function_search_path: pin search_path on the trigger functions.
--
-- check_journal_entry_balanced() reads journal_lines without schema
-- qualification, so a caller with a hostile search_path could make it read a
-- look-alike table and wave an unbalanced entry through. SET search_path FROM
-- CURRENT pins each function to the search_path in effect when this migration
-- runs: the per-test schema in tests, the real schema otherwise.
--
-- No BEGIN/COMMIT and no schema qualification: the caller owns the
-- transaction and the search_path.

ALTER FUNCTION check_journal_entry_balanced() SET search_path FROM CURRENT;
ALTER FUNCTION reject_ledger_mutation() SET search_path FROM CURRENT;
