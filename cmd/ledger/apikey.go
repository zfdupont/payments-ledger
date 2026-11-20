package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zfdupont/payments-ledger/internal/auth"
)

const apikeyUsage = "usage: ledger apikey create --client <id> | revoke <prefix> | list"

// placeholderPepper is the value .env.example ships. A deployment that still
// uses it has a pepper anyone can read, so key hashes would be unprotected.
const placeholderPepper = "changeme"

// apikey runs `ledger apikey ...` as the owner role. args excludes "apikey".
func apikey(w io.Writer, args []string, getenv func(string) string) error {
	if len(args) == 0 {
		return errors.New(apikeyUsage)
	}
	pepper := getenv("API_KEY_PEPPER")
	if pepper == "" || pepper == placeholderPepper {
		return errors.New("API_KEY_PEPPER must be set to a secret value (not empty or " + placeholderPepper + ")")
	}
	adminURL := getenv("ADMIN_DATABASE_URL")
	if adminURL == "" {
		return errors.New("ADMIN_DATABASE_URL is not set")
	}

	// Validate the arguments before touching the database.
	var run func(context.Context, *pgx.Conn) error
	switch args[0] {
	case "create":
		fs := flag.NewFlagSet("apikey create", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		client := fs.String("client", "", "client id the key authenticates as")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 || *client == "" {
			return errors.New("usage: ledger apikey create --client <id>")
		}
		run = func(ctx context.Context, conn *pgx.Conn) error {
			return apikeyCreate(ctx, w, conn, []byte(pepper), *client)
		}
	case "revoke":
		if len(args) != 2 {
			return errors.New("usage: ledger apikey revoke <prefix>")
		}
		run = func(ctx context.Context, conn *pgx.Conn) error { return apikeyRevoke(ctx, w, conn, args[1]) }
	case "list":
		if len(args) != 1 {
			return errors.New("usage: ledger apikey list")
		}
		run = func(ctx context.Context, conn *pgx.Conn) error { return apikeyList(ctx, w, conn) }
	default:
		return errors.New(apikeyUsage)
	}

	ctx := context.Background()
	conn, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer conn.Close(ctx)
	return run(ctx, conn)
}

func apikeyCreate(ctx context.Context, w io.Writer, db auth.Admin, pepper []byte, client string) error {
	k, err := auth.Create(ctx, db, pepper, client)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "client: %s\nprefix: %s\nkey: %s\nStore this key now. It is shown once and cannot be recovered.\n",
		k.ClientID, k.Prefix, k.Full)
	return err
}

func apikeyRevoke(ctx context.Context, w io.Writer, db auth.Admin, prefix string) error {
	if err := auth.Revoke(ctx, db, prefix); err != nil {
		if errors.Is(err, auth.ErrKeyNotFound) {
			return fmt.Errorf("no api key with prefix %s", prefix)
		}
		return err
	}
	_, err := fmt.Fprintf(w, "revoked %s\n", prefix)
	return err
}

func apikeyList(ctx context.Context, w io.Writer, db auth.Admin) error {
	keys, err := auth.List(ctx, db)
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	// tabwriter errors are sticky and surface from Flush.
	_, _ = fmt.Fprintln(tw, "PREFIX\tCLIENT\tCREATED\tREVOKED")
	for _, k := range keys {
		revoked := "-"
		if k.RevokedAt != nil {
			revoked = k.RevokedAt.UTC().Format(time.RFC3339)
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", k.Prefix, k.ClientID, k.CreatedAt.UTC().Format(time.RFC3339), revoked)
	}
	return tw.Flush()
}
