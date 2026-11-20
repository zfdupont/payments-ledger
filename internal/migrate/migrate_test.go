package migrate_test

import (
	"testing"

	"github.com/zfdupont/payments-ledger/internal/dbtest"
	"github.com/zfdupont/payments-ledger/internal/migrate"
)

// latestVersion is the highest migration number in migrations/.
const latestVersion = 4

func TestUpTwice(t *testing.T) {
	u := dbtest.Schema(t)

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
