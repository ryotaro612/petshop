// Package db opens the app's SQLite database and applies its schema
// migrations, which are embedded in the binary.
package db

import (
	"database/sql"
	"embed"
	"errors"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/sqlite" // also registers modernc.org/sqlite as "sqlite"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jmoiron/sqlx"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Open opens the SQLite file at path, creating the file if it does not
// exist, and applies the migrations it has not applied yet. The parent
// directory must exist.
func Open(path string) (*sqlx.DB, error) {
	// Every connection waits up to 5 s for another's write instead of failing
	// with SQLITE_BUSY, WAL lets reads go on while one writes, and foreign keys
	// are enforced, which SQLite does only when each connection asks.
	db, err := sqlx.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	if err := migrateDB(db.DB); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate %s: %w", path, err)
	}
	return db, nil
}

// migrateDB applies the embedded migrations. It does not close the migrator,
// because that would close db too.
func migrateDB(db *sql.DB) error {
	source, err := iofs.New(migrations, "migrations")
	if err != nil {
		return err
	}
	target, err := sqlite.WithInstance(db, &sqlite.Config{})
	if err != nil {
		return err
	}
	m, err := migrate.NewWithInstance("iofs", source, "sqlite", target)
	if err != nil {
		return err
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	return nil
}
