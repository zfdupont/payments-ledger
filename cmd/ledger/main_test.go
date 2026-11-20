package main

import (
	"bytes"
	"strings"
	"testing"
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
