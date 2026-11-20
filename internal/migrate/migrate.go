// Package migrate applies the embedded schema migrations with golang-migrate.
package migrate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"

	gomigrate "github.com/golang-migrate/migrate/v4"
	postgres "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/zfdupont/payments-ledger/migrations"
)

// Result describes the outcome of Up.
type Result struct {
	// Version is the schema version after Up returns.
	Version uint
	// Changed is false when the schema was already at the latest version.
	Changed bool
}

// Latest returns the highest migration version embedded in the binary. It is
// the single source for "the schema is current" checks.
func Latest() (uint, error) {
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		return 0, fmt.Errorf("read embedded migrations: %w", err)
	}
	var latest uint
	for _, e := range entries {
		m := upFile.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		v, err := strconv.ParseUint(m[1], 10, 32)
		if err != nil {
			return 0, fmt.Errorf("parse version of %s: %w", e.Name(), err)
		}
		latest = max(latest, uint(v))
	}
	if latest == 0 {
		return 0, errors.New("no embedded up migrations")
	}
	return latest, nil
}

var upFile = regexp.MustCompile(`^(\d+)_.+\.up\.sql$`)

// Up applies every pending embedded up migration to the database at url and
// reports the resulting version. The migrations run with the connection's
// search_path, and the schema_migrations table lives in the current schema.
// Up is a no-op when the schema is already current.
func Up(url string) (Result, error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return Result{}, fmt.Errorf("parse database url: %w", err)
	}
	db := stdlib.OpenDB(*cfg)

	drv, err := postgres.WithInstance(db, &postgres.Config{})
	if err != nil {
		_ = db.Close()
		return Result{}, fmt.Errorf("open migration driver: %w", err)
	}
	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		_ = drv.Close()
		return Result{}, fmt.Errorf("open migration source: %w", err)
	}
	m, err := gomigrate.NewWithInstance("iofs", src, "pgx5", drv)
	if err != nil {
		_ = src.Close()
		_ = drv.Close()
		return Result{}, fmt.Errorf("create migrator: %w", err)
	}
	defer func() { _, _ = m.Close() }()

	changed := true
	if err := m.Up(); err != nil {
		if !errors.Is(err, gomigrate.ErrNoChange) {
			return Result{}, fmt.Errorf("apply migrations: %w", err)
		}
		changed = false
	}
	version, dirty, err := m.Version()
	if err != nil {
		return Result{}, fmt.Errorf("read schema version: %w", err)
	}
	if dirty {
		return Result{}, fmt.Errorf("schema version %d is dirty", version)
	}
	return Result{Version: version, Changed: changed}, nil
}

// EnsureLoginRole makes sure a LOGIN role named name exists with the given
// password and is a member of the app role. It is safe to run repeatedly: an
// existing role only has its password reset. The password never appears in a
// migration file; it is quoted server-side with format(%L). The statement
// carries the plaintext password, so the server must not log DDL statements
// (log_statement=ddl or all) if its log is less trusted than the database.
func EnsureLoginRole(ctx context.Context, conn *pgx.Conn, name, password, appRole string) error {
	if password == "" {
		return errors.New("empty password for login role " + name)
	}
	var stmt string
	err := conn.QueryRow(ctx, `
		SELECT CASE WHEN EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)
		            THEN format('ALTER ROLE %I LOGIN PASSWORD %L', $1::text, $2::text)
		            ELSE format('CREATE ROLE %I LOGIN PASSWORD %L', $1::text, $2::text)
		       END`, name, password).Scan(&stmt)
	if err != nil {
		return fmt.Errorf("build role statement: %w", err)
	}
	if _, err := conn.Exec(ctx, stmt); err != nil {
		return fmt.Errorf("ensure role %s: %w", name, err)
	}
	if _, err := conn.Exec(ctx, "GRANT "+pgx.Identifier{appRole}.Sanitize()+" TO "+pgx.Identifier{name}.Sanitize()); err != nil {
		return fmt.Errorf("grant %s to %s: %w", appRole, name, err)
	}
	return nil
}
