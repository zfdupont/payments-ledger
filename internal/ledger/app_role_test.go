package ledger

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// TestAppRole checks the least-privilege role the service runs as: it can
// append ledger rows but cannot change them or switch off the triggers that
// protect them.
func TestAppRole(t *testing.T) {
	conn := connect(t)
	ctx := context.Background()

	// Seed one committed entry as the owner, so UPDATE and DELETE have a row.
	if _, err := postNamed(ctx, conn, "seed", originalLines); err != nil {
		t.Fatalf("seed entry as owner: %v", err)
	}

	if _, err := conn.Exec(ctx, "SET ROLE ledger_app"); err != nil {
		t.Fatalf("SET ROLE ledger_app: %v", err)
	}

	if _, err := postNamed(ctx, conn, "as app role", originalLines); err != nil {
		t.Errorf("balanced INSERT as ledger_app: %v", err)
	}

	denied := []struct{ name, sql string }{
		{"UPDATE journal_lines", "UPDATE journal_lines SET amount_minor = amount_minor + 1"},
		{"UPDATE journal_entries", "UPDATE journal_entries SET description = 'x'"},
		{"UPDATE accounts", "UPDATE accounts SET name = name || 'x'"},
		{"UPDATE idempotency_keys", "UPDATE idempotency_keys SET response_status = 200"},
		{"DELETE journal_lines", "DELETE FROM journal_lines"},
		{"DELETE journal_entries", "DELETE FROM journal_entries"},
		{"DELETE accounts", "DELETE FROM accounts"},
		{"DELETE idempotency_keys", "DELETE FROM idempotency_keys"},
		{"TRUNCATE journal_lines", "TRUNCATE journal_lines"},
		{"DISABLE TRIGGER", "ALTER TABLE journal_lines DISABLE TRIGGER journal_lines_balanced"},
		{"DISABLE TRIGGER ALL", "ALTER TABLE journal_lines DISABLE TRIGGER ALL"},
		{"session_replication_role", "SET session_replication_role = replica"},
	}
	for _, tc := range denied {
		_, err := conn.Exec(ctx, tc.sql)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) {
			t.Errorf("%s as ledger_app: err = %v, want *pgconn.PgError", tc.name, err)
			continue
		}
		if pgErr.Code != "42501" {
			t.Errorf("%s as ledger_app: code = %s (%s), want 42501 insufficient_privilege", tc.name, pgErr.Code, pgErr.Message)
		}
	}

	// Nothing the role tried changed the data: the owner sees both entries.
	if _, err := conn.Exec(ctx, "RESET ROLE"); err != nil {
		t.Fatalf("RESET ROLE: %v", err)
	}
	var entries, lines int
	err := conn.QueryRow(ctx,
		`SELECT (SELECT count(*) FROM journal_entries), (SELECT count(*) FROM journal_lines)`).Scan(&entries, &lines)
	if err != nil {
		t.Fatalf("count rows: %v", err)
	}
	if entries != 2 || lines != 4 {
		t.Errorf("rows after denied statements: entries = %d, lines = %d, want 2 and 4", entries, lines)
	}
}
