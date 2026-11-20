package auth

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
)

// placeholderPepper is the value .env.example ships. A deployment still using
// it has a pepper anyone can read, so stored key hashes would be unprotected.
const placeholderPepper = "changeme"

// CheckPepper returns an error when pepper is empty or the shipped placeholder.
func CheckPepper(pepper string) error {
	if pepper == "" || pepper == placeholderPepper {
		return errors.New("API_KEY_PEPPER must be set to a secret value (not empty or " + placeholderPepper + ")")
	}
	return nil
}

// Querier reads api_keys. *pgx.Conn and *pgxpool.Pool satisfy it. The service
// role (ledger_svc, via ledger_app) can read the table, which is all this needs.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Authenticator authenticates requests by their X-API-Key header.
type Authenticator struct {
	db     Querier
	pepper []byte
}

// NewAuthenticator returns an Authenticator that looks keys up in db and
// checks them against pepper. It fails when the pepper is empty or a placeholder.
func NewAuthenticator(db Querier, pepper string) (*Authenticator, error) {
	if err := CheckPepper(pepper); err != nil {
		return nil, err
	}
	return &Authenticator{db: db, pepper: []byte(pepper)}, nil
}

type clientIDKey struct{}

// ClientID returns the authenticated client id the middleware put in ctx.
func ClientID(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(clientIDKey{}).(string)
	return id, ok
}

type errorBody struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

var (
	errRequired = errorBody{"api_key_required", "X-API-Key header is required"}
	errInvalid  = errorBody{"api_key_invalid", "API key is invalid"}
	errInternal = errorBody{"internal", "internal error"}
)

func writeError(w http.ResponseWriter, status int, e errorBody) {
	// A fixed struct of strings always marshals.
	b, _ := json.Marshal(e)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

// zeroHash stands in for the stored hash of an unknown prefix, so an unknown
// key costs the same comparison as a known one.
var zeroHash [32]byte

// Middleware rejects a request with 401 unless it carries a valid, unrevoked
// X-API-Key, and otherwise calls next with the client id in the context.
// Missing, malformed, unknown and revoked keys are all 401 in the API's JSON
// error shape; only a missing header is distinguished from an invalid key.
func (a *Authenticator) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		vals := r.Header.Values("X-API-Key")
		if len(vals) == 0 || vals[0] == "" {
			writeError(w, http.StatusUnauthorized, errRequired)
			return
		}
		if len(vals) > 1 {
			writeError(w, http.StatusUnauthorized, errInvalid)
			return
		}
		prefix, secret, ok := parseKey(vals[0])
		if !ok {
			writeError(w, http.StatusUnauthorized, errInvalid)
			return
		}

		var clientID string
		var stored []byte
		var revoked bool
		err := a.db.QueryRow(r.Context(),
			"SELECT client_id, key_hash, revoked_at IS NOT NULL FROM api_keys WHERE prefix = $1",
			prefix).Scan(&clientID, &stored, &revoked)
		known := err == nil
		if errors.Is(err, pgx.ErrNoRows) {
			stored = zeroHash[:]
		} else if err != nil {
			writeError(w, http.StatusInternalServerError, errInternal)
			return
		}
		match := hmac.Equal(hashSecret(a.pepper, secret), stored)
		if !known || !match || revoked {
			writeError(w, http.StatusUnauthorized, errInvalid)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), clientIDKey{}, clientID)))
	})
}
