package database

import (
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
)

func TestMigrateSetsUserVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.db")
	db, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	var v int
	if err := db.Get(&v, `PRAGMA user_version`); err != nil {
		t.Fatal(err)
	}
	if v != len(migrations) {
		t.Fatalf("user_version=%d, want %d", v, len(migrations))
	}
	db.Close()

	// Reopening must be a no-op.
	db, err = New(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer db.Close()
	var n int
	if err := db.Get(&n, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='notes'`); err != nil || n != 1 {
		t.Fatalf("notes table missing: n=%d err=%v", n, err)
	}
}

func TestMigrateLegacyDatabaseWithoutVersion(t *testing.T) {
	// A DB created by the old code has the v1 tables but user_version=0.
	path := filepath.Join(t.TempDir(), "legacy.db")
	raw, err := sqlx.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(schemaV1); err != nil {
		t.Fatal(err)
	}
	raw.Close()

	db, err := New(path)
	if err != nil {
		t.Fatalf("migrating legacy db: %v", err)
	}
	defer db.Close()
	var v int
	db.Get(&v, `PRAGMA user_version`)
	if v != len(migrations) {
		t.Fatalf("user_version=%d, want %d", v, len(migrations))
	}
}
