package auth

import (
	"bytes"
	"strings"
	"testing"
)

func TestNewKeyRoundTrips(t *testing.T) {
	pepper := []byte("test-pepper")
	full, prefix, hash, err := newKey(pepper)
	if err != nil {
		t.Fatalf("newKey: %v", err)
	}
	if !strings.HasPrefix(full, prefix+"_") {
		t.Errorf("key %q does not start with prefix %q", full, prefix)
	}
	p, secret, ok := parseKey(full)
	if !ok || p != prefix {
		t.Fatalf("parseKey(%q) = %q, %q, %v; want prefix %q", full, p, secret, ok, prefix)
	}
	if !bytes.Equal(hashSecret(pepper, secret), hash) {
		t.Error("hash of parsed secret differs from the issued hash")
	}
	if bytes.Equal(hashSecret([]byte("other-pepper"), secret), hash) {
		t.Error("a different pepper produced the same hash")
	}
	if len(hash) != 32 {
		t.Errorf("hash length = %d, want 32", len(hash))
	}
	if strings.Contains(string(hash), secret) {
		t.Error("hash contains the secret")
	}

	full2, prefix2, _, err := newKey(pepper)
	if err != nil {
		t.Fatalf("newKey: %v", err)
	}
	if full == full2 || prefix == prefix2 {
		t.Error("two keys share a prefix or value")
	}
}

func TestParseKeyRejectsMalformed(t *testing.T) {
	full, _, _, err := newKey([]byte("p"))
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"empty":         "",
		"wrong tag":     "xxx_" + full[len(keyTag):],
		"no separator":  full[:prefixLen] + "-" + full[prefixLen+1:],
		"short":         full[:len(full)-1],
		"long":          full + "0",
		"upper hex":     full[:len(full)-1] + "A",
		"non hex":       full[:len(full)-1] + "g",
		"bearer scheme": "Bearer " + full,
		"padded":        " " + full,
	}
	for name, k := range cases {
		if _, _, ok := parseKey(k); ok {
			t.Errorf("%s: parseKey(%q) accepted a malformed key", name, k)
		}
	}
}
