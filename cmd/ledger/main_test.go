package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/zfdupont/payments-ledger/internal/dbtest"
)

func TestRun(t *testing.T) {
	var buf bytes.Buffer
	if err := run(&buf); err != nil {
		t.Fatalf("run returned error: %v", err)
	}
	if got, want := buf.String(), "payments-ledger\n"; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}

func TestRunCommandErrors(t *testing.T) {
	noEnv := func(string) string { return "" }
	for _, args := range [][]string{{"migrate"}, {"migrate", "down"}, {"bogus"}} {
		var buf bytes.Buffer
		if err := runCommand(&buf, args, noEnv); err == nil {
			t.Errorf("runCommand(%v) = nil error, want usage error", args)
		}
	}

	var buf bytes.Buffer
	err := runCommand(&buf, []string{"migrate", "up"}, noEnv)
	if err == nil || !strings.Contains(err.Error(), "ADMIN_DATABASE_URL") {
		t.Errorf("migrate up without ADMIN_DATABASE_URL: err = %v, want mention of ADMIN_DATABASE_URL", err)
	}
}

func TestRunCommandNoArgs(t *testing.T) {
	var buf bytes.Buffer
	if err := runCommand(&buf, nil, func(string) string { return "" }); err != nil {
		t.Fatalf("runCommand: %v", err)
	}
	if got, want := buf.String(), "payments-ledger\n"; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}

func TestMigrateUpPrintsVersion(t *testing.T) {
	u := dbtest.Schema(t)

	var first bytes.Buffer
	if err := migrateUp(&first, u); err != nil {
		t.Fatalf("first migrateUp: %v", err)
	}
	if got, want := first.String(), "migrated to version 4\n"; got != want {
		t.Errorf("first output = %q, want %q", got, want)
	}

	var second bytes.Buffer
	if err := migrateUp(&second, u); err != nil {
		t.Fatalf("second migrateUp: %v", err)
	}
	if got, want := second.String(), "no change, at version 4\n"; got != want {
		t.Errorf("second output = %q, want %q", got, want)
	}
}
