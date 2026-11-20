// Package api is the HTTP layer. Every write route is registered through
// Router.addWrite, which always applies the idempotency layer.
package api

import (
	"context"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
)

// TxBeginner starts a transaction. Both *pgx.Conn and *pgxpool.Pool satisfy it.
type TxBeginner interface {
	Begin(context.Context) (pgx.Tx, error)
}

// Route is a registered HTTP method and path.
type Route struct {
	Method, Path string
}

// Authenticator wraps a handler so it only runs for authenticated requests,
// with the client id in the request context (see auth.ClientID). Unauthenticated
// requests are answered by the wrapper itself. *auth.Authenticator satisfies it.
type Authenticator interface {
	Middleware(http.Handler) http.Handler
}

// Router is the HTTP router. It lists its routes so tests can check that
// every write route is covered.
type Router struct {
	db      TxBeginner
	mux     *http.ServeMux
	handler http.Handler
	routes  []Route
}

// New returns a Router backed by db whose every request, whatever its path,
// goes through authn first. db may be nil when only Routes is used. It panics
// when authn is nil, so a router can never be built without authentication.
func New(db TxBeginner, authn Authenticator) *Router {
	if authn == nil {
		panic("api: New requires an Authenticator")
	}
	r := &Router{db: db, mux: http.NewServeMux()}
	r.handler = authn.Middleware(r.mux)
	r.addWrite(http.MethodPost, "/journal-entries", postJournalEntry)
	return r
}

// Routes returns a copy of the registered routes.
func (r *Router) Routes() []Route {
	return slices.Clone(r.routes)
}

// ServeHTTP authenticates the request, then delegates to the mux. Unknown
// paths need authentication too, so an unauthenticated caller learns nothing
// about which routes exist.
func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.handler.ServeHTTP(w, req)
}

// addWrite is the only way to register a write route. It always wraps h with
// the idempotency layer.
func (r *Router) addWrite(method, path string, h writeHandler) {
	r.routes = append(r.routes, Route{Method: method, Path: path})
	r.mux.Handle(method+" "+path, r.idempotent(h))
}
