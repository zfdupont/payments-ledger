// Package auth issues, stores and checks API keys, validates OAuth2 bearer
// tokens, and authenticates HTTP requests with either (see Authenticator).
// Both resolve to one client id namespace: the api_keys client id or the
// token's sub claim.
//
// A key looks like plk_<16 hex>_<64 hex>. The part before the last
// underscore (plk_<16 hex>) is the prefix: public, unique, and the lookup
// handle. The last part is the secret: 32 random bytes, hex encoded. Only
// the prefix and HMAC-SHA256(pepper, secret) are stored; the full key is
// shown once at issuance.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

const (
	keyTag      = "plk_"
	prefixBytes = 8
	secretBytes = 32
	prefixLen   = len(keyTag) + prefixBytes*2
	secretLen   = secretBytes * 2
	fullKeyLen  = prefixLen + 1 + secretLen
)

// newKey returns a fresh random key: the full key to show the owner once, its
// lookup prefix, and the peppered hash to store.
func newKey(pepper []byte) (full, prefix string, hash []byte, err error) {
	p, s := make([]byte, prefixBytes), make([]byte, secretBytes)
	if _, err := rand.Read(p); err != nil {
		return "", "", nil, fmt.Errorf("generate api key: %w", err)
	}
	if _, err := rand.Read(s); err != nil {
		return "", "", nil, fmt.Errorf("generate api key: %w", err)
	}
	prefix = keyTag + hex.EncodeToString(p)
	secret := hex.EncodeToString(s)
	return prefix + "_" + secret, prefix, hashSecret(pepper, secret), nil
}

// parseKey splits a presented key into prefix and secret. ok is false for
// anything that is not exactly the format newKey produces.
func parseKey(key string) (prefix, secret string, ok bool) {
	if len(key) != fullKeyLen || !strings.HasPrefix(key, keyTag) || key[prefixLen] != '_' {
		return "", "", false
	}
	prefix, secret = key[:prefixLen], key[prefixLen+1:]
	if !isLowerHex(prefix[len(keyTag):]) || !isLowerHex(secret) {
		return "", "", false
	}
	return prefix, secret, true
}

func isLowerHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// hashSecret is HMAC-SHA256 of the secret keyed with the pepper.
func hashSecret(pepper []byte, secret string) []byte {
	m := hmac.New(sha256.New, pepper)
	m.Write([]byte(secret))
	return m.Sum(nil)
}
