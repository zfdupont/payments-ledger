-- 0004_function_search_path down: remove the pinned search_path.

ALTER FUNCTION check_journal_entry_balanced() RESET search_path;
ALTER FUNCTION reject_ledger_mutation() RESET search_path;
