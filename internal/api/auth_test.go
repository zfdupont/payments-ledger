package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/zfdupont/payments-ledger/internal/auth"
)

func TestNewRequiresAuthenticator(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("New(nil, nil) did not panic")
		}
	}()
	New(nil, nil)
}

// TestEveryRouteRequiresAPIKey sends each registered route, and a path that
// matches no route, with no key, a malformed key and a revoked key. Every one
// is a 401 that writes nothing.
func TestEveryRouteRequiresAPIKey(t *testing.T) {
	conn := connect(t)
	router, _ := newRouter(t, conn)
	revoked, err := auth.Create(context.Background(), conn, []byte(testPepper), "gone")
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.Revoke(context.Background(), conn, revoked.Prefix); err != nil {
		t.Fatal(err)
	}

	routes := append(router.Routes(), Route{http.MethodGet, "/no-such-route"})
	keys := map[string]struct{ apiKey, wantCode string }{
		"missing":   {"", "api_key_required"},
		"malformed": {"nope", "api_key_invalid"},
		"revoked":   {revoked.Full, "api_key_invalid"},
	}
	body := journalBody(t, conn, 1000)
	l0, i0 := ledgerRows(t, conn), idempotencyRows(t, conn)

	for _, route := range routes {
		for name, k := range keys {
			t.Run(route.Method+" "+route.Path+" "+name, func(t *testing.T) {
				// A valid Idempotency-Key must not matter: auth comes first.
				rec := do(router, k.apiKey, route.Method, route.Path, randomKey(t), body)
				if rec.Code != http.StatusUnauthorized {
					t.Fatalf("status %d, body %s", rec.Code, rec.Body.String())
				}
				var e errBody
				if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil || e.Error != k.wantCode {
					t.Errorf("body %q, want error %q", rec.Body.String(), k.wantCode)
				}
			})
		}
	}
	if ledgerRows(t, conn) != l0 || idempotencyRows(t, conn) != i0 {
		t.Error("rows changed after unauthenticated requests")
	}
}

// TestClientsHaveSeparateIdempotencyKeySpaces checks that the same
// Idempotency-Key used by two clients is two independent records.
func TestClientsHaveSeparateIdempotencyKeySpaces(t *testing.T) {
	conn := connect(t)
	router, _ := newRouter(t, conn)
	keyA, keyB := issueKey(t, conn, "client-a"), issueKey(t, conn, "client-b")
	idem := randomKey(t)
	bodyA, bodyB := journalBody(t, conn, 1000), journalBody(t, conn, 2000)
	idem0 := idempotencyRows(t, conn)

	idOf := func(raw string) int64 {
		t.Helper()
		var r struct {
			ID int64 `json:"id"`
		}
		if err := json.Unmarshal([]byte(raw), &r); err != nil || r.ID == 0 {
			t.Fatalf("response %q: %v", raw, err)
		}
		return r.ID
	}

	a := do(router, keyA, http.MethodPost, "/journal-entries", idem, bodyA)
	if a.Code != http.StatusCreated {
		t.Fatalf("client a: status %d, body %s", a.Code, a.Body.String())
	}
	// Client b reuses the key with a different body: for client a that would be
	// a 422, but b has its own key space, so it is a fresh write.
	b := do(router, keyB, http.MethodPost, "/journal-entries", idem, bodyB)
	if b.Code != http.StatusCreated {
		t.Fatalf("client b: status %d, body %s", b.Code, b.Body.String())
	}
	if idOf(a.Body.String()) == idOf(b.Body.String()) {
		t.Errorf("both clients got entry %d; want separate entries", idOf(a.Body.String()))
	}
	if got := idempotencyRows(t, conn); got != idem0+2 {
		t.Errorf("idempotency rows = %d, want %d", got, idem0+2)
	}
	rows, err := conn.Query(context.Background(),
		"SELECT client_id FROM idempotency_keys WHERE idempotency_key = $1 ORDER BY client_id", idem)
	if err != nil {
		t.Fatal(err)
	}
	var clients []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			t.Fatal(err)
		}
		clients = append(clients, c)
	}
	rows.Close()
	if strings.Join(clients, ",") != "client-a,client-b" {
		t.Errorf("stored clients = %v, want client-a and client-b", clients)
	}

	// Each client replays its own response, and a different body is still a
	// conflict within one client.
	l1 := ledgerRows(t, conn)
	if r := do(router, keyA, http.MethodPost, "/journal-entries", idem, bodyA); r.Code != a.Code || r.Body.String() != a.Body.String() {
		t.Errorf("client a replay = %d %s, want %d %s", r.Code, r.Body.String(), a.Code, a.Body.String())
	}
	if r := do(router, keyB, http.MethodPost, "/journal-entries", idem, bodyB); r.Code != b.Code || r.Body.String() != b.Body.String() {
		t.Errorf("client b replay = %d %s, want %d %s", r.Code, r.Body.String(), b.Code, b.Body.String())
	}
	if r := do(router, keyA, http.MethodPost, "/journal-entries", idem, bodyB); r.Code != http.StatusUnprocessableEntity || r.Body.String() != keyReusedJSON {
		t.Errorf("client a with b's body = %d %s, want 422 key reused", r.Code, r.Body.String())
	}
	if ledgerRows(t, conn) != l1 {
		t.Error("replays wrote ledger rows")
	}
}
