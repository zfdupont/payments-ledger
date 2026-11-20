package ledger

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zfdupont/payments-ledger/internal/dbtest"
)

// TestTriggerFunctionsPinSearchPath checks that both trigger functions carry
// a search_path of the current schema followed by pg_temp (migrations 0004 and
// 0006). pg_temp must be explicit and last, or Postgres searches it first.
func TestTriggerFunctionsPinSearchPath(t *testing.T) {
	conn := dbtest.Connect(t)
	var schema string
	if err := conn.QueryRow(context.Background(), "SELECT current_schema()").Scan(&schema); err != nil {
		t.Fatalf("current_schema: %v", err)
	}

	for _, fn := range []string{"check_journal_entry_balanced", "reject_ledger_mutation"} {
		var pinned string
		err := conn.QueryRow(context.Background(),
			`SELECT coalesce((SELECT c FROM unnest(p.proconfig) AS c WHERE c LIKE 'search_path=%'), '')
			   FROM pg_proc p
			  WHERE p.oid = to_regprocedure($1)`, fn+"()").Scan(&pinned)
		if err != nil {
			t.Fatalf("read proconfig of %s: %v", fn, err)
		}
		if want := "search_path=" + schema + ", pg_temp"; pinned != want {
			t.Errorf("%s config = %q, want %q", fn, pinned, want)
		}
	}
}

// TestHostileSearchPath inserts a balanced entry while search_path starts with
// a schema holding an empty look-alike journal_lines. The balance trigger must
// still read the real journal_lines; unpinned, it sees no lines and rejects
// the entry.
func TestHostileSearchPath(t *testing.T) {
	conn := dbtest.Connect(t)
	ctx := context.Background()

	var real string
	if err := conn.QueryRow(ctx, "SELECT current_schema()").Scan(&real); err != nil {
		t.Fatalf("current_schema: %v", err)
	}
	hostile := real + "_evil"
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+hostile); err != nil {
		t.Fatalf("create hostile schema: %v", err)
	}
	t.Cleanup(func() {
		if _, err := conn.Exec(context.Background(), "DROP SCHEMA IF EXISTS "+hostile+" CASCADE"); err != nil {
			t.Errorf("drop hostile schema: %v", err)
		}
	})
	if _, err := conn.Exec(ctx,
		`CREATE TABLE `+hostile+`.journal_lines (
		     entry_id bigint, account_id bigint, direction text, amount_minor bigint, currency text)`); err != nil {
		t.Fatalf("create look-alike table: %v", err)
	}
	if _, err := conn.Exec(ctx, "INSERT INTO "+real+".accounts (name) VALUES ('cash'), ('revenue')"); err != nil {
		t.Fatalf("seed accounts: %v", err)
	}
	if _, err := conn.Exec(ctx, "SET search_path TO "+hostile+", "+real); err != nil {
		t.Fatalf("set hostile search_path: %v", err)
	}

	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer tx.Rollback(ctx)
	var id int64
	if err := tx.QueryRow(ctx, "INSERT INTO "+real+".journal_entries DEFAULT VALUES RETURNING id").Scan(&id); err != nil {
		t.Fatalf("insert entry: %v", err)
	}
	for _, l := range []struct{ account, direction string }{{"cash", "debit"}, {"revenue", "credit"}} {
		if _, err := tx.Exec(ctx,
			`INSERT INTO `+real+`.journal_lines (entry_id, account_id, direction, amount_minor, currency)
			 VALUES ($1, (SELECT id FROM `+real+`.accounts WHERE name = $2), $3, 1000, 'USD')`,
			id, l.account, l.direction); err != nil {
			t.Fatalf("insert %s line: %v", l.direction, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit balanced entry under hostile search_path: %v", err)
	}

	var realLines, evilLines int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM "+real+".journal_lines").Scan(&realLines); err != nil {
		t.Fatalf("count real lines: %v", err)
	}
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM "+hostile+".journal_lines").Scan(&evilLines); err != nil {
		t.Fatalf("count look-alike lines: %v", err)
	}
	if realLines != 2 || evilLines != 0 {
		t.Errorf("lines: real = %d, look-alike = %d, want 2 and 0", realLines, evilLines)
	}
}

// TestTempTableShadow tries to commit an unbalanced entry as ledger_app by
// creating a temp journal_lines (Postgres searches pg_temp before every other
// schema unless it is listed explicitly) holding balancing rows. The balance
// trigger must read the real table and reject the commit.
func TestTempTableShadow(t *testing.T) {
	conn := connect(t)
	ctx := context.Background()

	var real string
	if err := conn.QueryRow(ctx, "SELECT current_schema()").Scan(&real); err != nil {
		t.Fatalf("current_schema: %v", err)
	}
	if _, err := conn.Exec(ctx, "SET ROLE ledger_app"); err != nil {
		t.Fatalf("SET ROLE ledger_app: %v", err)
	}

	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx,
		`CREATE TEMP TABLE journal_lines (
		     entry_id bigint, account_id bigint, direction text, amount_minor bigint, currency char(3))`); err != nil {
		t.Fatalf("create temp look-alike: %v", err)
	}
	var id int64
	if err := tx.QueryRow(ctx, "INSERT INTO "+real+".journal_entries DEFAULT VALUES RETURNING id").Scan(&id); err != nil {
		t.Fatalf("insert entry: %v", err)
	}
	// Balancing rows in the temp table; only one debit in the real table.
	if _, err := tx.Exec(ctx,
		`INSERT INTO pg_temp.journal_lines (entry_id, direction, amount_minor, currency)
		 VALUES ($1, 'debit', 1000, 'USD'), ($1, 'credit', 1000, 'USD')`, id); err != nil {
		t.Fatalf("insert temp rows: %v", err)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO `+real+`.journal_lines (entry_id, account_id, direction, amount_minor, currency)
		 VALUES ($1, (SELECT id FROM `+real+`.accounts WHERE name = 'cash'), 'debit', 1000, 'USD')`, id); err != nil {
		t.Fatalf("insert real debit: %v", err)
	}

	err = tx.Commit(ctx)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Fatalf("commit error = %v, want check_violation (23514)", err)
	}

	if _, err := conn.Exec(ctx, "RESET ROLE"); err != nil {
		t.Fatalf("RESET ROLE: %v", err)
	}
	var lines int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM "+real+".journal_lines").Scan(&lines); err != nil {
		t.Fatalf("count real lines: %v", err)
	}
	if lines != 0 {
		t.Errorf("real journal_lines has %d rows after the rejected commit, want 0", lines)
	}
}
