package auth

import (
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// testNow is the fake clock every token test runs on.
var testNow = time.Unix(1_800_000_000, 0)

var (
	keysOnce        sync.Once
	signingKey      *rsa.PrivateKey
	otherKey        *rsa.PrivateKey
	rotatedKey      *rsa.PrivateKey
	keysGenerateErr error
)

// testKeys returns three distinct RSA keys, generated once per test binary.
func testKeys(t *testing.T) (signing, other, rotated *rsa.PrivateKey) {
	t.Helper()
	keysOnce.Do(func() {
		for _, k := range []**rsa.PrivateKey{&signingKey, &otherKey, &rotatedKey} {
			var err error
			if *k, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
				keysGenerateErr = err
				return
			}
		}
	})
	if keysGenerateErr != nil {
		t.Fatal(keysGenerateErr)
	}
	return signingKey, otherKey, rotatedKey
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func jsonB64(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b64(b)
}

// signRS256 returns a compact JWT with the given header and claims, signed by key.
func signRS256(t *testing.T, key *rsa.PrivateKey, header, claims map[string]any) string {
	t.Helper()
	input := jsonB64(t, header) + "." + jsonB64(t, claims)
	digest := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + b64(sig)
}

// testIssuer is an in-process OIDC issuer: discovery plus a JWKS. It counts
// requests so tests can see what the validator cached.
type testIssuer struct {
	srv        *httptest.Server
	URL        string // the issuer identifier, with a path to exercise path-bearing issuers
	discovery  atomic.Int32
	jwksHits   atomic.Int32
	mu         sync.Mutex
	jwks       []map[string]any
	jwksStatus int
	docIssuer  string // issuer value in the discovery document; defaults to URL
}

func rsaJWK(kid string, pub *rsa.PublicKey) map[string]any {
	return map[string]any{
		"kty": "RSA", "kid": kid, "use": "sig", "alg": "RS256",
		"n": b64(pub.N.Bytes()), "e": b64([]byte{1, 0, 1}),
	}
}

func newTestIssuer(t *testing.T, keys ...map[string]any) *testIssuer {
	t.Helper()
	ti := &testIssuer{jwks: keys, jwksStatus: http.StatusOK}
	mux := http.NewServeMux()
	mux.HandleFunc("/tenant/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		ti.discovery.Add(1)
		ti.mu.Lock()
		iss := ti.docIssuer
		ti.mu.Unlock()
		if iss == "" {
			iss = ti.URL
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"issuer": iss, "jwks_uri": ti.srv.URL + "/tenant/jwks"})
	})
	mux.HandleFunc("/tenant/jwks", func(w http.ResponseWriter, _ *http.Request) {
		ti.jwksHits.Add(1)
		ti.mu.Lock()
		keys, status := ti.jwks, ti.jwksStatus
		ti.mu.Unlock()
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": keys})
	})
	ti.srv = httptest.NewServer(mux)
	t.Cleanup(ti.srv.Close)
	ti.URL = ti.srv.URL + "/tenant"
	return ti
}

func (ti *testIssuer) setJWKS(keys ...map[string]any) {
	ti.mu.Lock()
	defer ti.mu.Unlock()
	ti.jwks = keys
}

func (ti *testIssuer) setJWKSStatus(status int) {
	ti.mu.Lock()
	defer ti.mu.Unlock()
	ti.jwksStatus = status
}

func (ti *testIssuer) setDocIssuer(iss string) {
	ti.mu.Lock()
	defer ti.mu.Unlock()
	ti.docIssuer = iss
}

const testAudience = "payments-ledger"

// newTestValidator returns an issuer serving kid "k1" (the signing key) and a
// validator on the fake clock pointed at it.
func newTestValidator(t *testing.T) (*testIssuer, *TokenValidator, *time.Time) {
	t.Helper()
	signing, _, _ := testKeys(t)
	ti := newTestIssuer(t, rsaJWK("k1", &signing.PublicKey))
	v, err := NewTokenValidator(ti.URL, testAudience)
	if err != nil {
		t.Fatal(err)
	}
	now := testNow
	v.now = func() time.Time { return now }
	return ti, v, &now
}

func validClaims(issuer string) map[string]any {
	return map[string]any{
		"iss": issuer, "sub": "demo", "aud": testAudience,
		"iat": testNow.Unix(), "nbf": testNow.Unix(), "exp": testNow.Add(time.Hour).Unix(),
	}
}

func rs256Header(kid string) map[string]any {
	return map[string]any{"alg": "RS256", "typ": "JWT", "kid": kid}
}

// with returns a copy of m with k set to val (deleted when val is nil).
func with(m map[string]any, k string, val any) map[string]any {
	out := make(map[string]any, len(m))
	for kk, vv := range m {
		out[kk] = vv
	}
	if val == nil {
		delete(out, k)
	} else {
		out[k] = val
	}
	return out
}

func TestValidateAcceptsValidToken(t *testing.T) {
	ti, v, _ := newTestValidator(t)
	signing, _, _ := testKeys(t)
	tok := signRS256(t, signing, rs256Header("k1"), validClaims(ti.URL))
	got, err := v.Validate(context.Background(), tok)
	if err != nil || got != "demo" {
		t.Errorf("Validate = %q, %v; want demo, nil", got, err)
	}
}

func TestValidateAudienceArray(t *testing.T) {
	ti, v, _ := newTestValidator(t)
	signing, _, _ := testKeys(t)
	ok := signRS256(t, signing, rs256Header("k1"), with(validClaims(ti.URL), "aud", []string{"other", testAudience}))
	if _, err := v.Validate(context.Background(), ok); err != nil {
		t.Errorf("aud array containing the audience: %v", err)
	}
	bad := signRS256(t, signing, rs256Header("k1"), with(validClaims(ti.URL), "aud", []string{"other", "another"}))
	if _, err := v.Validate(context.Background(), bad); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("aud array without the audience: %v, want ErrInvalidToken", err)
	}
}

func TestValidateRejects(t *testing.T) {
	ti, v, _ := newTestValidator(t)
	signing, other, _ := testKeys(t)
	valid := validClaims(ti.URL)
	hdr := rs256Header("k1")

	// A token whose signature is valid but whose payload was swapped after signing.
	good := signRS256(t, signing, hdr, valid)
	forgedPayload := jsonB64(t, with(valid, "sub", "admin"))
	tampered := splitFirst(good) + "." + forgedPayload + "." + splitLast(good)

	// HS256 keyed with the public modulus: the classic algorithm confusion.
	hsInput := jsonB64(t, map[string]any{"alg": "HS256", "typ": "JWT", "kid": "k1"}) + "." + jsonB64(t, valid)
	mac := hmac.New(sha256.New, signing.N.Bytes())
	mac.Write([]byte(hsInput))
	hs256 := hsInput + "." + b64(mac.Sum(nil))

	noneHdr := jsonB64(t, map[string]any{"alg": "none", "typ": "JWT", "kid": "k1"})
	algNone := noneHdr + "." + jsonB64(t, valid) + "."

	cases := map[string]string{
		"expired":             signRS256(t, signing, hdr, with(valid, "exp", testNow.Add(-time.Hour).Unix())),
		"exp equals now":      signRS256(t, signing, hdr, with(valid, "exp", testNow.Unix())),
		"missing exp":         signRS256(t, signing, hdr, with(valid, "exp", nil)),
		"wrong audience":      signRS256(t, signing, hdr, with(valid, "aud", "someone-else")),
		"missing audience":    signRS256(t, signing, hdr, with(valid, "aud", nil)),
		"wrong issuer":        signRS256(t, signing, hdr, with(valid, "iss", "https://evil.example/tenant")),
		"missing issuer":      signRS256(t, signing, hdr, with(valid, "iss", nil)),
		"issuer prefix only":  signRS256(t, signing, hdr, with(valid, "iss", ti.URL+"/")),
		"not yet valid":       signRS256(t, signing, hdr, with(valid, "nbf", testNow.Add(time.Hour).Unix())),
		"bad signature":       signRS256(t, other, hdr, valid),
		"tampered payload":    tampered,
		"alg none":            algNone,
		"alg HS256":           hs256,
		"alg RS384":           signRS256(t, signing, with(hdr, "alg", "RS384"), valid),
		"crit header":         signRS256(t, signing, with(hdr, "crit", []string{"exp"}), valid),
		"missing kid":         signRS256(t, signing, with(hdr, "kid", nil), valid),
		"unknown kid":         signRS256(t, signing, rs256Header("nope"), valid),
		"missing sub":         signRS256(t, signing, hdr, with(valid, "sub", nil)),
		"empty sub":           signRS256(t, signing, hdr, with(valid, "sub", "")),
		"control char in sub": signRS256(t, signing, hdr, with(valid, "sub", "a\nb")),
		"sub too long":        signRS256(t, signing, hdr, with(valid, "sub", strings.Repeat("a", 256))),
		"sub not a string":    signRS256(t, signing, hdr, with(valid, "sub", 7)),
		"empty":               "",
		"two parts":           "a.b",
		"four parts":          "a.b.c.d",
		"header not base64":   "!!!." + jsonB64(t, valid) + ".AAAA",
		"header not JSON":     b64([]byte("nope")) + "." + jsonB64(t, valid) + ".AAAA",
		"signature not b64":   splitFirst(good) + "." + jsonB64(t, valid) + ".***",
		"empty signature":     splitFirst(good) + "." + jsonB64(t, valid) + ".",
	}
	for name, tok := range cases {
		t.Run(name, func(t *testing.T) {
			id, err := v.Validate(context.Background(), tok)
			if !errors.Is(err, ErrInvalidToken) || id != "" {
				t.Errorf("Validate = %q, %v; want empty, ErrInvalidToken", id, err)
			}
		})
	}
	if _, err := v.Validate(context.Background(), good); err != nil {
		t.Errorf("valid token rejected after the bad ones: %v", err)
	}
}

func splitFirst(jwt string) string {
	for i := range jwt {
		if jwt[i] == '.' {
			return jwt[:i]
		}
	}
	return jwt
}

func splitLast(jwt string) string {
	for i := len(jwt) - 1; i >= 0; i-- {
		if jwt[i] == '.' {
			return jwt[i+1:]
		}
	}
	return jwt
}

func TestNotBeforeAllowsSmallSkew(t *testing.T) {
	ti, v, _ := newTestValidator(t)
	signing, _, _ := testKeys(t)
	tok := signRS256(t, signing, rs256Header("k1"), with(validClaims(ti.URL), "nbf", testNow.Add(10*time.Second).Unix()))
	if _, err := v.Validate(context.Background(), tok); err != nil {
		t.Errorf("nbf 10s ahead: %v", err)
	}
}

func TestJWKSIsCached(t *testing.T) {
	ti, v, now := newTestValidator(t)
	signing, _, _ := testKeys(t)
	tok := signRS256(t, signing, rs256Header("k1"), validClaims(ti.URL))
	for range 3 {
		if _, err := v.Validate(context.Background(), tok); err != nil {
			t.Fatal(err)
		}
	}
	if d, j := ti.discovery.Load(), ti.jwksHits.Load(); d != 1 || j != 1 {
		t.Errorf("after 3 validations: discovery=%d jwks=%d, want 1 and 1", d, j)
	}
	// Past the TTL the keys are refetched, but discovery is not repeated.
	*now = now.Add(jwksTTL + time.Second)
	tok = signRS256(t, signing, rs256Header("k1"), with(validClaims(ti.URL), "exp", now.Add(time.Hour).Unix()))
	if _, err := v.Validate(context.Background(), tok); err != nil {
		t.Fatal(err)
	}
	if d, j := ti.discovery.Load(), ti.jwksHits.Load(); d != 1 || j != 2 {
		t.Errorf("after TTL: discovery=%d jwks=%d, want 1 and 2", d, j)
	}
}

func TestKeyRotation(t *testing.T) {
	ti, v, now := newTestValidator(t)
	signing, _, rotated := testKeys(t)
	ctx := context.Background()
	if _, err := v.Validate(ctx, signRS256(t, signing, rs256Header("k1"), validClaims(ti.URL))); err != nil {
		t.Fatal(err)
	}

	// The issuer rotates. A token under the new kid inside the refetch
	// window is refused without hitting the issuer again.
	ti.setJWKS(rsaJWK("k1", &signing.PublicKey), rsaJWK("k2", &rotated.PublicKey))
	newTok := signRS256(t, rotated, rs256Header("k2"), validClaims(ti.URL))
	if _, err := v.Validate(ctx, newTok); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("new kid inside refetch window: %v, want ErrInvalidToken", err)
	}
	if j := ti.jwksHits.Load(); j != 1 {
		t.Errorf("jwks fetched %d times inside the refetch window, want 1", j)
	}

	// Once the window has passed, the unknown kid triggers one refetch and succeeds.
	*now = now.Add(jwksMinRefetch + time.Second)
	newTok = signRS256(t, rotated, rs256Header("k2"), with(validClaims(ti.URL), "exp", now.Add(time.Hour).Unix()))
	if id, err := v.Validate(ctx, newTok); err != nil || id != "demo" {
		t.Errorf("after refetch window: %q, %v", id, err)
	}
	if j := ti.jwksHits.Load(); j != 2 {
		t.Errorf("jwks fetched %d times, want 2", j)
	}
}

func TestIssuerFailuresAreNotInvalidToken(t *testing.T) {
	signing, _, _ := testKeys(t)

	t.Run("jwks error", func(t *testing.T) {
		ti, v, _ := newTestValidator(t)
		ti.setJWKSStatus(http.StatusInternalServerError)
		_, err := v.Validate(context.Background(), signRS256(t, signing, rs256Header("k1"), validClaims(ti.URL)))
		if err == nil || errors.Is(err, ErrInvalidToken) {
			t.Errorf("err = %v, want a non-ErrInvalidToken error", err)
		}
	})
	t.Run("discovery issuer mismatch", func(t *testing.T) {
		ti, v, _ := newTestValidator(t)
		ti.setDocIssuer("https://other.example/tenant")
		_, err := v.Validate(context.Background(), signRS256(t, signing, rs256Header("k1"), validClaims(ti.URL)))
		if err == nil || errors.Is(err, ErrInvalidToken) {
			t.Errorf("err = %v, want a non-ErrInvalidToken error", err)
		}
		if ti.jwksHits.Load() != 0 {
			t.Error("jwks fetched from a discovery document for the wrong issuer")
		}
	})
	t.Run("issuer unreachable", func(t *testing.T) {
		ti, v, _ := newTestValidator(t)
		tok := signRS256(t, signing, rs256Header("k1"), validClaims(ti.URL))
		ti.srv.Close()
		if _, err := v.Validate(context.Background(), tok); err == nil || errors.Is(err, ErrInvalidToken) {
			t.Errorf("err = %v, want a non-ErrInvalidToken error", err)
		}
	})
	t.Run("recovers once the issuer is back", func(t *testing.T) {
		ti, v, now := newTestValidator(t)
		ti.setJWKSStatus(http.StatusInternalServerError)
		tok := signRS256(t, signing, rs256Header("k1"), validClaims(ti.URL))
		if _, err := v.Validate(context.Background(), tok); err == nil {
			t.Fatal("expected an error while the issuer is down")
		}
		ti.setJWKSStatus(http.StatusOK)
		*now = now.Add(jwksMinRefetch + time.Second)
		tok = signRS256(t, signing, rs256Header("k1"), with(validClaims(ti.URL), "exp", now.Add(time.Hour).Unix()))
		if _, err := v.Validate(context.Background(), tok); err != nil {
			t.Errorf("after recovery: %v", err)
		}
	})
}

func TestJWKSSkipsUnusableKeys(t *testing.T) {
	signing, _, _ := testKeys(t)
	weak, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	encKey := rsaJWK("enc", &signing.PublicKey)
	encKey["use"] = "enc"
	rs512 := rsaJWK("rs512", &signing.PublicKey)
	rs512["alg"] = "RS512"
	ti := newTestIssuer(t,
		rsaJWK("weak", &weak.PublicKey),
		encKey,
		rs512,
		map[string]any{"kty": "EC", "kid": "ec", "crv": "P-256", "x": "AA", "y": "AA"},
		rsaJWK("k1", &signing.PublicKey),
	)
	v, err := NewTokenValidator(ti.URL, testAudience)
	if err != nil {
		t.Fatal(err)
	}
	v.now = func() time.Time { return testNow }
	claims := validClaims(ti.URL)
	if _, err := v.Validate(context.Background(), signRS256(t, signing, rs256Header("k1"), claims)); err != nil {
		t.Errorf("usable key rejected: %v", err)
	}
	for _, kid := range []string{"enc", "rs512"} {
		if _, err := v.Validate(context.Background(), signRS256(t, signing, rs256Header(kid), claims)); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("kid %q: %v, want ErrInvalidToken", kid, err)
		}
	}
	weakTok := signRS256(t, weak, rs256Header("weak"), claims)
	if _, err := v.Validate(context.Background(), weakTok); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("1024-bit key accepted: %v", err)
	}
}

func TestNewTokenValidatorRejectsEmptyConfig(t *testing.T) {
	for _, c := range [][2]string{{"", "aud"}, {"http://issuer", ""}} {
		if _, err := NewTokenValidator(c[0], c[1]); err == nil {
			t.Errorf("NewTokenValidator(%q, %q) succeeded", c[0], c[1])
		}
	}
}
