package db

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpen(t *testing.T) {
	t.Parallel()

	t.Run("creates the file when it does not exist", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "new.sqlite")
		db, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := os.Stat(path); err != nil {
			t.Errorf("file was not created: %v", err)
		}
	})

	t.Run("keeps the data of an existing file", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "existing.sqlite")
		db, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("CREATE TABLE t (n INTEGER); INSERT INTO t VALUES (42)"); err != nil {
			t.Fatal(err)
		}
		db.Close()

		db, err = Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var n int
		if err := db.QueryRow("SELECT n FROM t").Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 42 {
			t.Errorf("n = %d, want 42", n)
		}
	})

	t.Run("fails when the directory does not exist", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "missing", "x.sqlite")
		if db, err := Open(path); err == nil {
			db.Close()
			t.Error("Open succeeded, want an error")
		}
	})
}
