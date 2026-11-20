package ledger

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zfdupont/payments-ledger/internal/dbtest"
)

// TestAppRoleAPIKeysSelectOnly checks migration 0007: the service role can
// read api_keys to authenticate requests but cannot mint, alter, revoke or
// delete keys, and the table enforces the shape of a stored hash and prefix.
func TestAppRoleAPIKeysSelectOnly(t *testing.T) {
	conn := dbtest.Connect(t)
	ctx := context.Background()

	hash := strings.Repeat("a", 32)
	if _, err := conn.Exec(ctx,
		"INSERT INTO api_keys (client_id, prefix, key_hash) VALUES ('demo', 'plk_one', $1)", []byte(hash)); err != nil {
		t.Fatalf("insert api key as owner: %v", err)
	}

	// Constraints: unique prefix, 32-byte hash, non-empty client.
	for name, q := range map[string]struct {
		sql  string
		args []any
	}{
		"duplicate prefix": {"INSERT INTO api_keys (client_id, prefix, key_hash) VALUES ('other', 'plk_one', $1)", []any{[]byte(hash)}},
		"short hash":       {"INSERT INTO api_keys (client_id, prefix, key_hash) VALUES ('other', 'plk_two', $1)", []any{[]byte("short")}},
		"empty client":     {"INSERT INTO api_keys (client_id, prefix, key_hash) VALUES ('', 'plk_three', $1)", []any{[]byte(hash)}},
	} {
		_, err := conn.Exec(ctx, q.sql, q.args...)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code[:2] != "23" {
			t.Errorf("%s: err = %v, want a class 23 constraint violation", name, err)
		}
	}

	if _, err := conn.Exec(ctx, "SET ROLE ledger_app"); err != nil {
		t.Fatalf("SET ROLE ledger_app: %v", err)
	}
	var n int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM api_keys").Scan(&n); err != nil || n != 1 {
		t.Errorf("SELECT as ledger_app: n = %d, err = %v, want 1 row", n, err)
	}

	denied := []struct{ name, sql string }{
		{"INSERT", "INSERT INTO api_keys (client_id, prefix, key_hash) VALUES ('evil', 'plk_evil', decode(repeat('00', 32), 'hex'))"},
		{"UPDATE revoked_at", "UPDATE api_keys SET revoked_at = now()"},
		{"UPDATE key_hash", "UPDATE api_keys SET key_hash = decode(repeat('00', 32), 'hex')"},
		{"DELETE", "DELETE FROM api_keys"},
		{"TRUNCATE", "TRUNCATE api_keys"},
	}
	for _, tc := range denied {
		_, err := conn.Exec(ctx, tc.sql)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Errorf("%s as ledger_app: err = %v, want 42501 insufficient_privilege", tc.name, err)
		}
	}

	if _, err := conn.Exec(ctx, "RESET ROLE"); err != nil {
		t.Fatalf("RESET ROLE: %v", err)
	}
	var revoked int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM api_keys WHERE revoked_at IS NOT NULL").Scan(&revoked); err != nil || revoked != 0 {
		t.Errorf("revoked rows after denied statements = %d, err = %v, want 0", revoked, err)
	}
}
