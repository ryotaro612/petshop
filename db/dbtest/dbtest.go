// Package dbtest gives tests a migrated database in a temporary file. Only
// tests import it, so package db, which the app binary contains, stays free
// of the testing package.
package dbtest

import (
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/db"
)

// Open opens a database in a temporary file, migrated like the app's, and
// closes it when the test ends.
func Open(t testing.TB) *sqlx.DB {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}
