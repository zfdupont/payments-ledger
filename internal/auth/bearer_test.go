package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// newBearerAuth returns an Authenticator that accepts tokens from a fresh
// in-process issuer. It has no database, so only paths that never look up an
// API key can run on it.
func newBearerAuth(t *testing.T) (*testIssuer, *Authenticator) {
	t.Helper()
	ti, v, _ := newTestValidator(t)
	a, err := NewAuthenticator(nil, string(testPepper), WithBearer(v))
	if err != nil {
		t.Fatal(err)
	}
	return ti, a
}

func bearerHeader(tok string) map[string][]string {
	return map[string][]string{"Authorization": {"Bearer " + tok}}
}

func assertRejected(t *testing.T, rec *httptest.ResponseRecorder, called bool, status int, body string) {
	t.Helper()
	if called {
		t.Error("wrapped handler ran for a rejected request")
	}
	if rec.Code != status {
		t.Errorf("status = %d, want %d", rec.Code, status)
	}
	if got := rec.Body.String(); got != body {
		t.Errorf("body = %s, want %s", got, body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q", ct)
	}
}

func TestMiddlewareAcceptsValidBearer(t *testing.T) {
	ti, a := newBearerAuth(t)
	signing, _, _ := testKeys(t)
	tok := signRS256(t, signing, rs256Header("k1"), validClaims(ti.URL))
	rec, client, called := serve(a, bearerHeader(tok))
	if !called || rec.Code != http.StatusNoContent || client != "demo" {
		t.Errorf("valid token: called=%v status=%d client=%q, want true 204 demo", called, rec.Code, client)
	}

	// The scheme is case-insensitive (RFC 9110).
	rec, client, called = serve(a, map[string][]string{"Authorization": {"bearer " + tok}})
	if !called || rec.Code != http.StatusNoContent || client != "demo" {
		t.Errorf("lowercase scheme: called=%v status=%d client=%q", called, rec.Code, client)
	}
}

func TestMiddlewareRejectsBadBearer(t *testing.T) {
	ti, a := newBearerAuth(t)
	signing, other, _ := testKeys(t)
	hdr := rs256Header("k1")
	valid := validClaims(ti.URL)
	good := signRS256(t, signing, hdr, valid)

	cases := map[string]map[string][]string{
		"expired":           bearerHeader(signRS256(t, signing, hdr, with(valid, "exp", testNow.Add(-time.Hour).Unix()))),
		"wrong audience":    bearerHeader(signRS256(t, signing, hdr, with(valid, "aud", "other"))),
		"wrong issuer":      bearerHeader(signRS256(t, signing, hdr, with(valid, "iss", "https://evil.example"))),
		"bad signature":     bearerHeader(signRS256(t, other, hdr, valid)),
		"alg none":          bearerHeader(jsonB64(t, map[string]any{"alg": "none", "kid": "k1"}) + "." + jsonB64(t, valid) + "."),
		"garbage":           bearerHeader("not-a-jwt"),
		"empty token":       {"Authorization": {"Bearer "}},
		"no token":          {"Authorization": {"Bearer"}},
		"basic scheme":      {"Authorization": {"Basic dXNlcjpwYXNz"}},
		"bare token":        {"Authorization": {good}},
		"extra token":       {"Authorization": {"Bearer " + good + " x"}},
		"duplicate":         {"Authorization": {"Bearer " + good, "Bearer " + good}},
		"empty header":      {"Authorization": {""}},
		"api key as bearer": {"Authorization": {"Bearer plk_0000000000000000_" + good}},
	}
	for name, headers := range cases {
		t.Run(name, func(t *testing.T) {
			rec, _, called := serve(a, headers)
			assertRejected(t, rec, called, http.StatusUnauthorized, tokenInvalidJSON)
		})
	}
	if _, _, called := serve(a, bearerHeader(good)); !called {
		t.Error("valid token rejected after the bad ones")
	}
}

func TestMiddlewareBearerNotConfigured(t *testing.T) {
	a, err := NewAuthenticator(nil, string(testPepper))
	if err != nil {
		t.Fatal(err)
	}
	rec, _, called := serve(a, bearerHeader("anything"))
	assertRejected(t, rec, called, http.StatusUnauthorized, tokenInvalidJSON)
}

// TestMiddlewareBothCredentialsRejected needs no database: the conflict is
// decided from the headers alone, before any lookup.
func TestMiddlewareBothCredentialsRejected(t *testing.T) {
	ti, a := newBearerAuth(t)
	signing, _, _ := testKeys(t)
	tok := signRS256(t, signing, rs256Header("k1"), validClaims(ti.URL))
	for name, key := range map[string][]string{
		"key present":    {"plk_0000000000000000_x"},
		"key empty":      {""},
		"two key values": {"a", "b"},
	} {
		t.Run(name, func(t *testing.T) {
			rec, _, called := serve(a, map[string][]string{
				"Authorization": {"Bearer " + tok},
				"X-Api-Key":     key,
			})
			assertRejected(t, rec, called, http.StatusUnauthorized, conflictJSON)
		})
	}
}

func TestMiddlewareIssuerDownIs500(t *testing.T) {
	ti, a := newBearerAuth(t)
	signing, _, _ := testKeys(t)
	tok := signRS256(t, signing, rs256Header("k1"), validClaims(ti.URL))
	ti.srv.Close()
	rec, _, called := serve(a, bearerHeader(tok))
	assertRejected(t, rec, called, http.StatusInternalServerError, `{"error":"internal","message":"internal error"}`)
}

// TestMiddlewareEitherCredential runs a real API key and a real token for the
// same client through one Authenticator: each alone is accepted as that
// client, and both together are refused even though each is valid.
func TestMiddlewareEitherCredential(t *testing.T) {
	conn, _ := newTestAuth(t)
	ti, v, _ := newTestValidator(t)
	a, err := NewAuthenticator(conn, string(testPepper), WithBearer(v))
	if err != nil {
		t.Fatal(err)
	}
	k, err := Create(context.Background(), conn, testPepper, "demo")
	if err != nil {
		t.Fatal(err)
	}
	signing, _, _ := testKeys(t)
	tok := signRS256(t, signing, rs256Header("k1"), validClaims(ti.URL))

	if rec, client, called := serve(a, keyHeader(k.Full)); !called || client != "demo" || rec.Code != http.StatusNoContent {
		t.Errorf("api key: called=%v status=%d client=%q", called, rec.Code, client)
	}
	if rec, client, called := serve(a, bearerHeader(tok)); !called || client != "demo" || rec.Code != http.StatusNoContent {
		t.Errorf("bearer: called=%v status=%d client=%q", called, rec.Code, client)
	}
	both := bearerHeader(tok)
	both["X-Api-Key"] = []string{k.Full}
	rec, _, called := serve(a, both)
	assertRejected(t, rec, called, http.StatusUnauthorized, conflictJSON)

	// A bad API key still gets the API key error, not a token one.
	rec, _, called = serve(a, keyHeader("not-a-key"))
	assertRejected(t, rec, called, http.StatusUnauthorized, invalidJSON)
}
