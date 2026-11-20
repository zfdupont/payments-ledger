-- 0005_app_role: least-privilege role for the running service.
--
-- Creates the NOLOGIN group role ledger_app if it does not exist and grants
-- it only SELECT and INSERT on the ledger and idempotency tables, plus USAGE
-- on the current schema so it can reach them. It gets no UPDATE, DELETE,
-- TRUNCATE or TRIGGER privilege and owns nothing, so it cannot rewrite
-- history, disable the append-only and balance triggers, or set
-- session_replication_role. The service logs in as ledger_svc, a LOGIN member
-- of ledger_app that `ledger migrate up` creates; its password is never in a
-- migration file.
--
-- Roles are cluster-wide, so the CREATE ROLE tolerates losing a race with
-- another migration run (for example, parallel test schemas).
--
-- No BEGIN/COMMIT and no schema qualification: the caller owns the
-- transaction and the search_path.

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'ledger_app') THEN
        CREATE ROLE ledger_app NOLOGIN;
    END IF;
EXCEPTION
    WHEN duplicate_object OR unique_violation THEN
        NULL;
END;
$$;

DO $$
BEGIN
    EXECUTE format('GRANT USAGE ON SCHEMA %I TO ledger_app', current_schema());
END;
$$;

GRANT SELECT, INSERT ON accounts, journal_entries, journal_lines, idempotency_keys TO ledger_app;
