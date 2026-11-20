// Package migrate applies the embedded schema migrations with golang-migrate.
package migrate

import (
	"errors"
	"fmt"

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
	defer m.Close()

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
