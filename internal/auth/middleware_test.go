package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/zfdupont/payments-ledger/internal/dbtest"
)

const (
	requiredJSON = `{"error":"api_key_required","message":"X-API-Key header is required"}`
	invalidJSON  = `{"error":"api_key_invalid","message":"API key is invalid"}`

	tokenInvalidJSON = `{"error":"token_invalid","message":"bearer token is invalid"}`
	conflictJSON     = `{"error":"credentials_conflict","message":"send either an Authorization: Bearer token or an X-API-Key header, not both"}`
)

// newTestAuth returns a migrated connection and an Authenticator over it.
func newTestAuth(t *testing.T) (*pgx.Conn, *Authenticator) {
	t.Helper()
	conn := dbtest.Connect(t)
	a, err := NewAuthenticator(conn, string(testPepper))
	if err != nil {
		t.Fatalf("NewAuthenticator: %v", err)
	}
	return conn, a
}

// serve sends one request through the middleware. headers are set verbatim
// (a nil value list means the header is absent). It returns the recorder and
// the client id the wrapped handler saw ("" and called == false when it did
// not run).
func serve(a *Authenticator, headers map[string][]string) (rec *httptest.ResponseRecorder, client string, called bool) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		client, _ = ClientID(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})
	req := httptest.NewRequest(http.MethodPost, "/x", nil)
	for k, v := range headers {
		req.Header[k] = v
	}
	rec = httptest.NewRecorder()
	a.Middleware(next).ServeHTTP(rec, req)
	return rec, client, called
}

func keyHeader(v ...string) map[string][]string { return map[string][]string{"X-Api-Key": v} }

func TestMiddlewareAcceptsValidKey(t *testing.T) {
	conn, a := newTestAuth(t)
	k, err := Create(context.Background(), conn, testPepper, "demo")
	if err != nil {
		t.Fatal(err)
	}
	rec, client, called := serve(a, keyHeader(k.Full))
	if !called || rec.Code != http.StatusNoContent || client != "demo" {
		t.Errorf("valid key: called=%v status=%d client=%q, want true 204 demo", called, rec.Code, client)
	}
}

func TestMiddlewareRejects(t *testing.T) {
	conn, a := newTestAuth(t)
	ctx := context.Background()

	valid, err := Create(ctx, conn, testPepper, "demo")
	if err != nil {
		t.Fatal(err)
	}
	revoked, err := Create(ctx, conn, testPepper, "gone")
	if err != nil {
		t.Fatal(err)
	}
	if err := Revoke(ctx, conn, revoked.Prefix); err != nil {
		t.Fatal(err)
	}
	// Right prefix, wrong secret: flip the last hex digit.
	last := valid.Full[len(valid.Full)-1]
	flip := byte('0')
	if last == '0' {
		flip = '1'
	}
	wrongSecret := valid.Full[:len(valid.Full)-1] + string(flip)
	// Well formed but never issued.
	unknown := keyTag + strings.Repeat("0", prefixBytes*2) + "_" + strings.Repeat("0", secretLen)

	cases := []struct {
		name    string
		headers map[string][]string
		want    string
	}{
		{"missing", nil, requiredJSON},
		{"empty", keyHeader(""), requiredJSON},
		{"malformed", keyHeader("not-a-key"), invalidJSON},
		{"malformed truncated", keyHeader(valid.Full[:len(valid.Full)-2]), invalidJSON},
		{"unknown prefix", keyHeader(unknown), invalidJSON},
		{"wrong secret", keyHeader(wrongSecret), invalidJSON},
		{"revoked", keyHeader(revoked.Full), invalidJSON},
		{"duplicate header", keyHeader(valid.Full, valid.Full), invalidJSON},
		{"key in the Authorization header", map[string][]string{"Authorization": {valid.Full}}, tokenInvalidJSON},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec, _, called := serve(a, tc.headers)
			if called {
				t.Error("wrapped handler ran for a rejected request")
			}
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("status = %d, want 401", rec.Code)
			}
			if got := rec.Body.String(); got != tc.want {
				t.Errorf("body = %s, want %s", got, tc.want)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type = %q", ct)
			}
		})
	}

	// The valid key still works after all that, and a revoked key cannot be
	// told apart from an unknown one by the response.
	if _, _, called := serve(a, keyHeader(valid.Full)); !called {
		t.Error("valid key rejected")
	}
}

// TestMiddlewareAsServiceRole checks that the service role's SELECT-only
// grant is enough to authenticate.
func TestMiddlewareAsServiceRole(t *testing.T) {
	conn, a := newTestAuth(t)
	ctx := context.Background()
	k, err := Create(ctx, conn, testPepper, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, "SET ROLE ledger_app"); err != nil {
		t.Fatalf("SET ROLE: %v", err)
	}
	if _, client, called := serve(a, keyHeader(k.Full)); !called || client != "demo" {
		t.Errorf("as ledger_app: called=%v client=%q", called, client)
	}
}

func TestMiddlewareDatabaseErrorIs500(t *testing.T) {
	conn, a := newTestAuth(t)
	k, err := Create(context.Background(), conn, testPepper, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec, _, called := serve(a, keyHeader(k.Full))
	if called || rec.Code != http.StatusInternalServerError {
		t.Errorf("closed db: called=%v status=%d, want false 500", called, rec.Code)
	}
	if got, want := rec.Body.String(), `{"error":"internal","message":"internal error"}`; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestClientIDAbsent(t *testing.T) {
	if id, ok := ClientID(context.Background()); ok || id != "" {
		t.Errorf("ClientID on empty context = %q, %v", id, ok)
	}
}

func TestNewAuthenticatorRejectsWeakPepper(t *testing.T) {
	for _, p := range []string{"", "changeme"} {
		if _, err := NewAuthenticator(nil, p); err == nil {
			t.Errorf("NewAuthenticator accepted pepper %q", p)
		}
	}
}
