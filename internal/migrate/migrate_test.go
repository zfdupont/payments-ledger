package migrate_test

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

// latestVersion is the highest migration number in migrations/.
const latestVersion = 3

// freshSchema creates an empty throwaway schema and returns a URL whose
// search_path is that schema.
func freshSchema(t *testing.T) string {
	t.Helper()
	base := os.Getenv("DATABASE_URL")
	if base == "" {
		t.Skip("DATABASE_URL not set; skipping Postgres test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Skipf("Postgres unreachable at DATABASE_URL: %v", err)
	}
	suffix := make([]byte, 4)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatalf("random schema suffix: %v", err)
	}
	schema := "ledger_test_" + hex.EncodeToString(suffix)
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
			t.Errorf("drop schema: %v", err)
		}
		admin.Close(context.Background())
	})
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}

func TestUpTwice(t *testing.T) {
	u := freshSchema(t)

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
