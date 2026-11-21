package auth

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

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

// Authenticator authenticates requests by an Authorization: Bearer access
// token or an X-API-Key header. Both resolve to one client id namespace.
type Authenticator struct {
	db     Querier
	pepper []byte
	tokens *TokenValidator
}

// Option configures an Authenticator.
type Option func(*Authenticator)

// WithBearer makes the Authenticator accept OAuth2 access tokens validated by
// v. Without it, a request carrying an Authorization header is rejected.
func WithBearer(v *TokenValidator) Option {
	return func(a *Authenticator) { a.tokens = v }
}

// NewAuthenticator returns an Authenticator that looks keys up in db and
// checks them against pepper. It fails when the pepper is empty or a placeholder.
func NewAuthenticator(db Querier, pepper string, opts ...Option) (*Authenticator, error) {
	if err := CheckPepper(pepper); err != nil {
		return nil, err
	}
	a := &Authenticator{db: db, pepper: []byte(pepper)}
	for _, o := range opts {
		o(a)
	}
	return a, nil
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
	errToken    = errorBody{"token_invalid", "bearer token is invalid"}
	errConflict = errorBody{"credentials_conflict", "send either an Authorization: Bearer token or an X-API-Key header, not both"}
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

// Middleware rejects a request with 401 unless it carries exactly one valid
// credential: an Authorization: Bearer access token or an unrevoked X-API-Key.
// It otherwise calls next with the client id in the context. Sending both
// headers is 401 credentials_conflict, even when both are valid, so one
// request never has two identities. Every other failure is 401 in the API's
// JSON error shape: a missing credential is api_key_required, a bad key is
// api_key_invalid (malformed, unknown, revoked and wrong-secret are
// indistinguishable) and a bad token is token_invalid. An issuer that cannot
// be reached to fetch keys, or a database error, is 500.
func (a *Authenticator) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bearer := r.Header.Values("Authorization")
		keys := r.Header.Values("X-API-Key")
		var clientID string
		var fail *failure
		switch {
		case len(bearer) > 0 && len(keys) > 0:
			fail = &failure{http.StatusUnauthorized, errConflict}
		case len(bearer) > 0:
			clientID, fail = a.checkBearer(r.Context(), bearer)
		default:
			clientID, fail = a.checkAPIKey(r.Context(), keys)
		}
		if fail != nil {
			writeError(w, fail.status, fail.body)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), clientIDKey{}, clientID)))
	})
}

// failure is a rejected request: the HTTP status and JSON error body to send.
type failure struct {
	status int
	body   errorBody
}

var (
	failRequired = &failure{http.StatusUnauthorized, errRequired}
	failInvalid  = &failure{http.StatusUnauthorized, errInvalid}
	failToken    = &failure{http.StatusUnauthorized, errToken}
	failInternal = &failure{http.StatusInternalServerError, errInternal}
)

// checkBearer authenticates the Authorization header values. It returns the
// client id, or a non-nil failure.
func (a *Authenticator) checkBearer(ctx context.Context, vals []string) (string, *failure) {
	if len(vals) > 1 || a.tokens == nil {
		return "", failToken
	}
	scheme, token, ok := strings.Cut(vals[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" || strings.ContainsAny(token, " \t") {
		return "", failToken
	}
	id, err := a.tokens.Validate(ctx, token)
	switch {
	case errors.Is(err, ErrInvalidToken):
		return "", failToken
	case err != nil:
		return "", failInternal
	}
	return id, nil
}

// checkAPIKey authenticates the X-API-Key header values, with the same
// return convention as checkBearer.
func (a *Authenticator) checkAPIKey(ctx context.Context, vals []string) (string, *failure) {
	if len(vals) == 0 || vals[0] == "" {
		return "", failRequired
	}
	if len(vals) > 1 {
		return "", failInvalid
	}
	prefix, secret, ok := parseKey(vals[0])
	if !ok {
		return "", failInvalid
	}

	var clientID string
	var stored []byte
	var revoked bool
	err := a.db.QueryRow(ctx,
		"SELECT client_id, key_hash, revoked_at IS NOT NULL FROM api_keys WHERE prefix = $1",
		prefix).Scan(&clientID, &stored, &revoked)
	known := err == nil
	if errors.Is(err, pgx.ErrNoRows) {
		stored = zeroHash[:]
	} else if err != nil {
		return "", failInternal
	}
	match := hmac.Equal(hashSecret(a.pepper, secret), stored)
	if !known || !match || revoked {
		return "", failInvalid
	}
	return clientID, nil
}
