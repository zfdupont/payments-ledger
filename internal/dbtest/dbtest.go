// Package dbtest gives Postgres tests a throwaway schema with every embedded
// migration applied through the same runner the service uses.
package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zfdupont/payments-ledger/internal/migrate"
)

// adminURL returns the owner connection string tests use: ADMIN_DATABASE_URL
// when set, else DATABASE_URL (CI points that at the owner role).
func adminURL() string {
	if u := os.Getenv("ADMIN_DATABASE_URL"); u != "" {
		return u
	}
	return os.Getenv("DATABASE_URL")
}

// Schema creates an empty throwaway schema and returns a connection string
// whose search_path is that schema. The schema is dropped at test cleanup.
// It skips the test when Postgres is not configured or reachable.
func Schema(t *testing.T) string {
	t.Helper()

	base := adminURL()
	if base == "" {
		t.Skip("ADMIN_DATABASE_URL and DATABASE_URL not set; skipping Postgres test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	admin, err := pgx.Connect(ctx, base)
	if err == nil {
		err = admin.Ping(ctx)
		if err != nil {
			admin.Close(context.Background())
		}
	}
	if err != nil {
		t.Skipf("Postgres unreachable at ADMIN_DATABASE_URL/DATABASE_URL: %v", err)
	}

	suffix := make([]byte, 4)
	if _, err := rand.Read(suffix); err != nil {
		admin.Close(context.Background())
		t.Fatalf("random schema suffix: %v", err)
	}
	schema := "ledger_test_" + hex.EncodeToString(suffix)

	t.Cleanup(func() {
		bg := context.Background()
		if _, err := admin.Exec(bg, "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
			t.Errorf("drop schema %s: %v", schema, err)
		}
		admin.Close(bg)
	})
	if _, err := admin.Exec(context.Background(), "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}

	u, err := url.Parse(base)
	if err != nil {
		t.Fatalf("parse database url: %v", err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}

// Connect returns a connection whose search_path is a throwaway schema with
// every up migration applied by the migration runner. It skips when Postgres
// is not available.
func Connect(t *testing.T) *pgx.Conn {
	t.Helper()

	u := Schema(t)
	if _, err := migrate.Up(u); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}
	conn, err := pgx.Connect(context.Background(), u)
	if err != nil {
		t.Fatalf("connect to schema: %v", err)
	}
	t.Cleanup(func() { conn.Close(context.Background()) })
	return conn
}

// Role returns a unique throwaway role name and drops the role at test
// cleanup. It does not create the role. Roles are cluster-wide, so tests that
// create login roles must use this instead of the real ledger_svc name.
func Role(t *testing.T, schemaURL string) string {
	t.Helper()

	suffix := make([]byte, 4)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatalf("random role suffix: %v", err)
	}
	name := "ledger_svc_test_" + hex.EncodeToString(suffix)
	t.Cleanup(func() {
		ctx := context.Background()
		conn, err := pgx.Connect(ctx, schemaURL)
		if err != nil {
			t.Errorf("connect to drop role %s: %v", name, err)
			return
		}
		defer conn.Close(ctx)
		if _, err := conn.Exec(ctx, "DROP ROLE IF EXISTS "+name); err != nil {
			t.Errorf("drop role %s: %v", name, err)
		}
	})
	return name
}
