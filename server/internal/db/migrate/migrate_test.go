package migrate

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewRunnerSortsAndValidatesMigrations(t *testing.T) {
	runner, err := NewRunner(
		Migration{Version: 2, Name: "second", SQL: "SELECT 2"},
		Migration{Version: 1, Name: "first", SQL: "SELECT 1"},
	)
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}
	if got := runner.migrations[0].Version; got != 1 {
		t.Fatalf("expected sorted migrations, got %d", got)
	}

	if _, err := NewRunner(Migration{Version: 1, Name: "", SQL: "SELECT 1"}); err == nil {
		t.Fatal("expected empty migration name to fail")
	}
	if _, err := NewRunner(Migration{Version: 1, Name: "first", SQL: "SELECT 1"}, Migration{Version: 1, Name: "duplicate", SQL: "SELECT 1"}); err == nil {
		t.Fatal("expected duplicate version to fail")
	}
}

func TestLoadDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "0002_second.sql"), []byte("SELECT 2"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "0001_first.sql"), []byte("SELECT 1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("ignored"), 0o600); err != nil {
		t.Fatal(err)
	}

	migrations, err := LoadDir(dir)
	if err != nil {
		t.Fatalf("load migrations: %v", err)
	}
	if len(migrations) != 2 || migrations[0].Version != 1 || migrations[1].Version != 2 {
		t.Fatalf("unexpected migrations: %+v", migrations)
	}
}

func TestLoadDirRejectsInvalidSQLFilename(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bad.sql"), []byte("SELECT 1"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := LoadDir(dir); err == nil {
		t.Fatal("expected invalid filename to fail")
	}
}
