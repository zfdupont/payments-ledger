package main

import (
	"bytes"
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/zfdupont/payments-ledger/internal/dbtest"
	"github.com/zfdupont/payments-ledger/internal/migrate"
)

const cliPepper = "cli-test-pepper"

// apikeyEnv returns a getenv for an owner URL and pepper.
func apikeyEnv(adminURL, pepper string) func(string) string {
	return func(k string) string {
		switch k {
		case "ADMIN_DATABASE_URL":
			return adminURL
		case "API_KEY_PEPPER":
			return pepper
		}
		return ""
	}
}

// migratedURL returns an owner URL for a throwaway schema with every
// migration applied.
func migratedURL(t *testing.T) string {
	t.Helper()
	u := dbtest.Schema(t)
	if _, err := migrate.Up(u); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}
	return u
}

func TestAPIKeyRefusesWeakPepper(t *testing.T) {
	for _, pepper := range []string{"", "changeme"} {
		for _, args := range [][]string{
			{"apikey", "create", "--client", "demo"},
			{"apikey", "revoke", "plk_0000000000000000"},
			{"apikey", "list"},
		} {
			var buf bytes.Buffer
			// The URL is unreachable: the refusal must come before any connection.
			err := runCommand(&buf, args, apikeyEnv("postgres://invalid.invalid/db", pepper))
			if err == nil || !strings.Contains(err.Error(), "API_KEY_PEPPER") {
				t.Errorf("%v with pepper %q: err = %v, want mention of API_KEY_PEPPER", args, pepper, err)
			}
			if buf.Len() != 0 {
				t.Errorf("%v with pepper %q printed %q", args, pepper, buf.String())
			}
		}
	}
}

func TestAPIKeyUsageErrors(t *testing.T) {
	env := apikeyEnv("postgres://invalid.invalid/db", cliPepper)
	for _, args := range [][]string{
		{"apikey"},
		{"apikey", "bogus"},
		{"apikey", "create"},
		{"apikey", "create", "--client", ""},
		{"apikey", "create", "--client", "a", "extra"},
		{"apikey", "revoke"},
		{"apikey", "revoke", "a", "b"},
		{"apikey", "list", "extra"},
	} {
		var buf bytes.Buffer
		err := runCommand(&buf, args, env)
		if err == nil || !strings.Contains(err.Error(), "usage") {
			t.Errorf("%v: err = %v, want a usage error", args, err)
		}
	}

	var buf bytes.Buffer
	err := runCommand(&buf, []string{"apikey", "list"}, apikeyEnv("", cliPepper))
	if err == nil || !strings.Contains(err.Error(), "ADMIN_DATABASE_URL") {
		t.Errorf("list without ADMIN_DATABASE_URL: err = %v", err)
	}
}

var (
	keyLine    = regexp.MustCompile(`(?m)^key: (plk_[0-9a-f]{16}_[0-9a-f]{64})$`)
	prefixLine = regexp.MustCompile(`(?m)^prefix: (plk_[0-9a-f]{16})$`)
)

func TestAPIKeyCreate(t *testing.T) {
	u := migratedURL(t)
	env := apikeyEnv(u, cliPepper)

	var out bytes.Buffer
	if err := runCommand(&out, []string{"apikey", "create", "--client", "demo"}, env); err != nil {
		t.Fatalf("create: %v", err)
	}
	km, pm := keyLine.FindStringSubmatch(out.String()), prefixLine.FindStringSubmatch(out.String())
	if km == nil || pm == nil {
		t.Fatalf("create output = %q, want prefix and key lines", out.String())
	}
	if !strings.HasPrefix(km[1], pm[1]+"_") {
		t.Errorf("key %q does not start with prefix %q", km[1], pm[1])
	}
	secret := strings.TrimPrefix(km[1], pm[1]+"_")

	// The database holds the prefix and a hash, never the secret.
	conn, err := pgx.Connect(context.Background(), u)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer conn.Close(context.Background())
	var rows int
	var leaked bool
	err = conn.QueryRow(context.Background(),
		"SELECT count(*), coalesce(bool_or(api_keys::text LIKE '%' || $1 || '%'), false) FROM api_keys WHERE prefix = $2",
		secret, pm[1]).Scan(&rows, &leaked)
	if err != nil || rows != 1 || leaked {
		t.Errorf("stored rows = %d, secret stored = %v, err = %v; want 1 row without the secret", rows, leaked, err)
	}

	var listed bytes.Buffer
	if err := runCommand(&listed, []string{"apikey", "list"}, env); err != nil {
		t.Fatalf("list: %v", err)
	}
	if !strings.Contains(listed.String(), pm[1]) || !strings.Contains(listed.String(), "demo") {
		t.Errorf("list = %q, want prefix and client", listed.String())
	}
	if strings.Contains(listed.String(), secret) || strings.Contains(listed.String(), km[1]) {
		t.Errorf("list output contains the secret: %q", listed.String())
	}
}

func TestAPIKeyRevokeAndList(t *testing.T) {
	u := migratedURL(t)
	env := apikeyEnv(u, cliPepper)

	var empty bytes.Buffer
	if err := runCommand(&empty, []string{"apikey", "list"}, env); err != nil {
		t.Fatalf("list empty: %v", err)
	}
	if got := strings.Count(empty.String(), "\n"); got != 1 || !strings.HasPrefix(empty.String(), "PREFIX") {
		t.Errorf("empty list = %q, want header only", empty.String())
	}

	prefixes := map[string]string{}
	for _, client := range []string{"alpha", "beta"} {
		var out bytes.Buffer
		if err := runCommand(&out, []string{"apikey", "create", "--client", client}, env); err != nil {
			t.Fatalf("create %s: %v", client, err)
		}
		prefixes[client] = prefixLine.FindStringSubmatch(out.String())[1]
	}

	var rev bytes.Buffer
	if err := runCommand(&rev, []string{"apikey", "revoke", prefixes["alpha"]}, env); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if got, want := rev.String(), "revoked "+prefixes["alpha"]+"\n"; got != want {
		t.Errorf("revoke output = %q, want %q", got, want)
	}

	var listed bytes.Buffer
	if err := runCommand(&listed, []string{"apikey", "list"}, env); err != nil {
		t.Fatalf("list: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(listed.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("list = %q, want header plus two keys", listed.String())
	}
	alpha, beta := strings.Fields(lines[1]), strings.Fields(lines[2])
	if alpha[0] != prefixes["alpha"] || alpha[1] != "alpha" || alpha[3] == "-" {
		t.Errorf("alpha row = %v, want revoked", alpha)
	}
	if beta[0] != prefixes["beta"] || beta[1] != "beta" || beta[3] != "-" {
		t.Errorf("beta row = %v, want not revoked", beta)
	}

	var none bytes.Buffer
	err := runCommand(&none, []string{"apikey", "revoke", "plk_0000000000000000"}, env)
	if err == nil || !strings.Contains(err.Error(), "no api key") {
		t.Errorf("revoke unknown: err = %v", err)
	}
	if none.Len() != 0 {
		t.Errorf("revoke unknown printed %q", none.String())
	}
}
