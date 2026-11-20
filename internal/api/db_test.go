package api

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/zfdupont/payments-ledger/internal/dbtest"
)

// connect returns a connection whose search_path is a throwaway schema with
// every migration applied and accounts cash and revenue seeded. It skips when
// Postgres is not available.
func connect(t *testing.T) *pgx.Conn {
	t.Helper()
	conn := dbtest.Connect(t)
	if _, err := conn.Exec(context.Background(), "INSERT INTO accounts (name) VALUES ('cash'), ('revenue')"); err != nil {
		t.Fatalf("seed accounts: %v", err)
	}
	return conn
}

// ledgerRows is the total row count across the ledger tables.
func ledgerRows(t *testing.T, conn *pgx.Conn) int {
	t.Helper()
	var n int
	err := conn.QueryRow(context.Background(),
		`SELECT (SELECT count(*) FROM accounts)
		      + (SELECT count(*) FROM journal_entries)
		      + (SELECT count(*) FROM journal_lines)`).Scan(&n)
	if err != nil {
		t.Fatalf("count ledger rows: %v", err)
	}
	return n
}

// idempotencyRows is the row count of idempotency_keys.
func idempotencyRows(t *testing.T, conn *pgx.Conn) int {
	t.Helper()
	var n int
	if err := conn.QueryRow(context.Background(), "SELECT count(*) FROM idempotency_keys").Scan(&n); err != nil {
		t.Fatalf("count idempotency rows: %v", err)
	}
	return n
}
