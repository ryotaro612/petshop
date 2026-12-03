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
		sut, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer sut.Close()
		if _, err := os.Stat(path); err != nil {
			t.Errorf("Open(%q) did not create the file: %v", path, err)
		}
	})

	t.Run("keeps the data of an existing file", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "existing.sqlite")
		sut, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := sut.Exec("CREATE TABLE t (n INTEGER); INSERT INTO t VALUES (42)"); err != nil {
			t.Fatal(err)
		}
		sut.Close()

		sut, err = Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer sut.Close()
		var n int
		if err := sut.QueryRow("SELECT n FROM t").Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 42 {
			t.Errorf("Open(%q) on an existing file: n = %d, want 42", path, n)
		}
	})

	t.Run("fails when the directory does not exist", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "missing", "x.sqlite")
		if sut, err := Open(path); err == nil {
			sut.Close()
			t.Errorf("Open(%q) succeeded, want an error", path)
		}
	})
}
