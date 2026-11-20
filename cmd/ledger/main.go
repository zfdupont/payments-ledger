// Command ledger is the payments-ledger service entry point.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/jackc/pgx/v5"

	"github.com/zfdupont/payments-ledger/internal/migrate"
)

const (
	usage = "usage: ledger [migrate up | apikey create|revoke|list]"

	// appRole is the NOLOGIN group role created by migration 0005; svcRole is
	// the LOGIN role the service connects as.
	appRole = "ledger_app"
	svcRole = "ledger_svc"
)

func run(w io.Writer) error {
	_, err := fmt.Fprintln(w, "payments-ledger")
	return err
}

// runCommand dispatches the command line (without the program name). With no
// arguments it runs the placeholder service.
func runCommand(w io.Writer, args []string, getenv func(string) string) error {
	if len(args) == 0 {
		return run(w)
	}
	if len(args) == 2 && args[0] == "migrate" && args[1] == "up" {
		return migrateUp(w, getenv("ADMIN_DATABASE_URL"), svcRole, getenv("LEDGER_SVC_PASSWORD"))
	}
	if len(args) > 0 && args[0] == "apikey" {
		return apikey(w, args[1:], getenv)
	}
	return errors.New(usage)
}

// migrateUp applies pending migrations as the owner role, prints the
// resulting schema version, then ensures the service login role exists with
// the given password and belongs to ledger_app.
func migrateUp(w io.Writer, adminURL, role, password string) error {
	if adminURL == "" {
		return errors.New("ADMIN_DATABASE_URL is not set")
	}
	if password == "" {
		return errors.New("LEDGER_SVC_PASSWORD is not set")
	}
	res, err := migrate.Up(adminURL)
	if err != nil {
		return err
	}
	msg := "no change, at version %d\n"
	if res.Changed {
		msg = "migrated to version %d\n"
	}
	if _, err := fmt.Fprintf(w, msg, res.Version); err != nil {
		return err
	}

	ctx := context.Background()
	conn, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return fmt.Errorf("connect to ensure role %s: %w", role, err)
	}
	defer conn.Close(ctx)
	if err := migrate.EnsureLoginRole(ctx, conn, role, password, appRole); err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "role %s ready\n", role)
	return err
}

func main() {
	if err := runCommand(os.Stdout, os.Args[1:], os.Getenv); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
