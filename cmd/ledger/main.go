// Command ledger is the payments-ledger service entry point.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/zfdupont/payments-ledger/internal/migrate"
)

const usage = "usage: ledger [migrate up]"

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
		return migrateUp(w, getenv("ADMIN_DATABASE_URL"))
	}
	return errors.New(usage)
}

// migrateUp applies pending migrations as the owner role and prints the
// resulting schema version.
func migrateUp(w io.Writer, adminURL string) error {
	if adminURL == "" {
		return errors.New("ADMIN_DATABASE_URL is not set")
	}
	res, err := migrate.Up(adminURL)
	if err != nil {
		return err
	}
	if res.Changed {
		_, err = fmt.Fprintf(w, "migrated to version %d\n", res.Version)
	} else {
		_, err = fmt.Fprintf(w, "no change, at version %d\n", res.Version)
	}
	return err
}

func main() {
	if err := runCommand(os.Stdout, os.Args[1:], os.Getenv); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
