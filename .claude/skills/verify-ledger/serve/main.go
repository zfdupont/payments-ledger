// Command serve is VERIFICATION SCAFFOLDING, not part of the service.
//
// cmd/ledger has no HTTP server yet, so this mounts the production router
// (internal/api.New) unchanged on a real TCP listener, backed by a pgxpool
// that logs in as the least-privilege service role. It adds no routes and no
// behavior. Delete it, and point the verify-ledger skill at the real serve
// command, once cmd/ledger serves HTTP.
//
// It lives under .claude/, so `go build ./...`, `go vet ./...` and
// golangci-lint never see it. Build it explicitly:
//
//	go build -o <bin> ./.claude/skills/verify-ledger/serve
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zfdupont/payments-ledger/internal/api"
	"github.com/zfdupont/payments-ledger/internal/auth"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "serve:", err)
		os.Exit(1)
	}
}

func run() error {
	dbURL, addr, pepper := os.Getenv("DATABASE_URL"), os.Getenv("HTTP_ADDR"), os.Getenv("API_KEY_PEPPER")
	if dbURL == "" || addr == "" {
		return errors.New("DATABASE_URL and HTTP_ADDR must be set")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("open pool: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	authn, err := auth.NewAuthenticator(pool, pepper)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	srv := &http.Server{Handler: api.New(pool, authn), ReadHeaderTimeout: 5 * time.Second}
	fmt.Printf("verify-ledger serve: listening on %s\n", ln.Addr())

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
