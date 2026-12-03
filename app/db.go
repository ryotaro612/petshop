package app

import (
	"database/sql"
	"fmt"

	_ "github.com/duckdb/duckdb-go/v2" // registers the "duckdb" driver
)

// schema creates the app's tables the first time a database is opened.
const schema = `
CREATE TABLE IF NOT EXISTS images (
	id           VARCHAR PRIMARY KEY,
	name         VARCHAR NOT NULL,
	content_type VARCHAR NOT NULL,
	data         BLOB NOT NULL,
	created_at   TIMESTAMP NOT NULL DEFAULT current_timestamp
);
`

// OpenDB opens the DuckDB file at path, creating the file if it does not
// exist. The parent directory must exist.
func OpenDB(path string) (*sql.DB, error) {
	db, err := sql.Open("duckdb", path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	// sql.Open is lazy; Ping makes DuckDB open (and if needed create) the file.
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("create tables in %s: %w", path, err)
	}
	return db, nil
}
