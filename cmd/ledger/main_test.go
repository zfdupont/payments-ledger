package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/zfdupont/payments-ledger/internal/dbtest"
	"github.com/zfdupont/payments-ledger/internal/migrate"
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

	onlyURL := func(k string) string {
		if k == "ADMIN_DATABASE_URL" {
			return "postgres://invalid.invalid/db"
		}
		return ""
	}
	err = runCommand(&buf, []string{"migrate", "up"}, onlyURL)
	if err == nil || !strings.Contains(err.Error(), "LEDGER_SVC_PASSWORD") {
		t.Errorf("migrate up without LEDGER_SVC_PASSWORD: err = %v, want mention of LEDGER_SVC_PASSWORD", err)
	}
	if buf.Len() != 0 {
		t.Errorf("output before validation = %q, want none", buf.String())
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
	role := dbtest.Role(t, u)

	latest, err := migrate.Latest()
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}

	var first bytes.Buffer
	if err := migrateUp(&first, u, role, "test-password"); err != nil {
		t.Fatalf("first migrateUp: %v", err)
	}
	if got, want := first.String(), fmt.Sprintf("migrated to version %d\nrole %s ready\n", latest, role); got != want {
		t.Errorf("first output = %q, want %q", got, want)
	}

	var second bytes.Buffer
	if err := migrateUp(&second, u, role, "test-password"); err != nil {
		t.Fatalf("second migrateUp: %v", err)
	}
	if got, want := second.String(), fmt.Sprintf("no change, at version %d\nrole %s ready\n", latest, role); got != want {
		t.Errorf("second output = %q, want %q", got, want)
	}
}
