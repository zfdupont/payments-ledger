package migrate_test

import (
	"context"
	"errors"
	"net/url"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zfdupont/payments-ledger/internal/dbtest"
	"github.com/zfdupont/payments-ledger/internal/migrate"
)

func TestLatest(t *testing.T) {
	got, err := migrate.Latest()
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	// The floor catches a scan that matches nothing or the wrong files; a new
	// migration only raises Latest.
	if got < 6 {
		t.Errorf("Latest = %d, want at least 6", got)
	}
}

func TestUpTwice(t *testing.T) {
	u := dbtest.Schema(t)
	latestVersion, err := migrate.Latest()
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}

	first, err := migrate.Up(u)
	if err != nil {
		t.Fatalf("first Up: %v", err)
	}
	if first.Version != latestVersion || !first.Changed {
		t.Errorf("first Up = %+v, want version %d changed", first, latestVersion)
	}

	second, err := migrate.Up(u)
	if err != nil {
		t.Fatalf("second Up: %v", err)
	}
	if second.Version != latestVersion || second.Changed {
		t.Errorf("second Up = %+v, want version %d unchanged", second, latestVersion)
	}
}

// asRole returns schemaURL with its credentials replaced.
func asRole(t *testing.T, schemaURL, role, password string) string {
	t.Helper()
	u, err := url.Parse(schemaURL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	u.User = url.UserPassword(role, password)
	return u.String()
}

func TestEnsureLoginRole(t *testing.T) {
	ctx := context.Background()
	u := dbtest.Schema(t)
	role := dbtest.Role(t, u)
	if _, err := migrate.Up(u); err != nil {
		t.Fatalf("Up: %v", err)
	}
	admin, err := pgx.Connect(ctx, u)
	if err != nil {
		t.Fatalf("connect as owner: %v", err)
	}
	defer admin.Close(ctx)

	if err := migrate.EnsureLoginRole(ctx, admin, role, "first-password", "ledger_app"); err != nil {
		t.Fatalf("first EnsureLoginRole: %v", err)
	}
	// A second run resets the password on the existing role.
	if err := migrate.EnsureLoginRole(ctx, admin, role, "second-password", "ledger_app"); err != nil {
		t.Fatalf("second EnsureLoginRole: %v", err)
	}

	var member bool
	err = admin.QueryRow(ctx, "SELECT pg_has_role($1, 'ledger_app', 'MEMBER')", role).Scan(&member)
	if err != nil || !member {
		t.Errorf("%s member of ledger_app = %v (err %v), want true", role, member, err)
	}

	if old, err := pgx.Connect(ctx, asRole(t, u, role, "first-password")); err == nil {
		old.Close(ctx)
		t.Error("login with the replaced password succeeded, want failure")
	}
	svc, err := pgx.Connect(ctx, asRole(t, u, role, "second-password"))
	if err != nil {
		t.Fatalf("login as %s: %v", role, err)
	}
	defer svc.Close(ctx)

	if _, err := svc.Exec(ctx, "INSERT INTO accounts (name) VALUES ('cash')"); err != nil {
		t.Errorf("service role INSERT: %v", err)
	}
	_, err = svc.Exec(ctx, "DELETE FROM journal_lines")
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Errorf("service role DELETE error = %v, want permission denied (42501)", err)
	}
}

func TestEnsureLoginRoleRejectsEmptyPassword(t *testing.T) {
	if err := migrate.EnsureLoginRole(context.Background(), nil, "ledger_svc", "", "ledger_app"); err == nil {
		t.Error("EnsureLoginRole with empty password = nil error, want error")
	}
}
