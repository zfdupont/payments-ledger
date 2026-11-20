package auth

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zfdupont/payments-ledger/internal/dbtest"
)

var testPepper = []byte("test-pepper")

func TestCreateStoresPrefixAndHashOnly(t *testing.T) {
	conn := dbtest.Connect(t)
	ctx := context.Background()

	k, err := Create(ctx, conn, testPepper, "demo")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	prefix, secret, ok := parseKey(k.Full)
	if !ok || prefix != k.Prefix || k.ClientID != "demo" {
		t.Fatalf("issued key = %+v, parse ok = %v prefix = %q", k, ok, prefix)
	}

	var client, storedPrefix string
	var hash []byte
	var revoked *string
	err = conn.QueryRow(ctx, "SELECT client_id, prefix, key_hash, revoked_at::text FROM api_keys").Scan(&client, &storedPrefix, &hash, &revoked)
	if err != nil {
		t.Fatalf("read api_keys: %v", err)
	}
	if client != "demo" || storedPrefix != k.Prefix || revoked != nil {
		t.Errorf("row = %q %q revoked=%v", client, storedPrefix, revoked)
	}
	if !bytes.Equal(hash, hashSecret(testPepper, secret)) {
		t.Error("stored hash is not HMAC-SHA256(pepper, secret)")
	}

	// The secret must not appear anywhere in the row, in any column.
	var leaked bool
	err = conn.QueryRow(ctx, "SELECT api_keys::text LIKE '%' || $1 || '%' FROM api_keys", secret).Scan(&leaked)
	if err != nil || leaked {
		t.Errorf("row text contains the secret: leaked=%v err=%v", leaked, err)
	}
}

func TestCreateRejectsBadClientID(t *testing.T) {
	conn := dbtest.Connect(t)
	for name, id := range map[string]string{
		"empty":   "",
		"long":    strings.Repeat("c", 256),
		"newline": "a\nb",
	} {
		if _, err := Create(context.Background(), conn, testPepper, id); err == nil {
			t.Errorf("%s: Create succeeded, want error", name)
		}
	}
	var n int
	if err := conn.QueryRow(context.Background(), "SELECT count(*) FROM api_keys").Scan(&n); err != nil || n != 0 {
		t.Errorf("rows = %d err = %v, want 0", n, err)
	}
}

func TestRevokeAndList(t *testing.T) {
	conn := dbtest.Connect(t)
	ctx := context.Background()

	a, err := Create(ctx, conn, testPepper, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Create(ctx, conn, testPepper, "beta")
	if err != nil {
		t.Fatal(err)
	}

	if err := Revoke(ctx, conn, a.Prefix); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	var first string
	if err := conn.QueryRow(ctx, "SELECT revoked_at::text FROM api_keys WHERE prefix = $1", a.Prefix).Scan(&first); err != nil {
		t.Fatalf("read revoked_at: %v", err)
	}
	// Revoking again keeps the original timestamp.
	if err := Revoke(ctx, conn, a.Prefix); err != nil {
		t.Fatalf("second Revoke: %v", err)
	}
	var second string
	if err := conn.QueryRow(ctx, "SELECT revoked_at::text FROM api_keys WHERE prefix = $1", a.Prefix).Scan(&second); err != nil || first != second {
		t.Errorf("revoked_at changed on re-revoke: %q -> %q (err %v)", first, second, err)
	}
	if err := Revoke(ctx, conn, "plk_0000000000000000"); !errors.Is(err, ErrKeyNotFound) {
		t.Errorf("Revoke unknown: err = %v, want ErrKeyNotFound", err)
	}

	keys, err := List(ctx, conn)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(keys) != 2 || keys[0].Prefix != a.Prefix || keys[1].Prefix != b.Prefix {
		t.Fatalf("List = %+v, want alpha then beta", keys)
	}
	if keys[0].RevokedAt == nil || keys[1].RevokedAt != nil {
		t.Errorf("revoked flags = %v, %v; want set, nil", keys[0].RevokedAt, keys[1].RevokedAt)
	}
	if keys[0].ClientID != "alpha" || keys[1].ClientID != "beta" {
		t.Errorf("clients = %q, %q", keys[0].ClientID, keys[1].ClientID)
	}
}
