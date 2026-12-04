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

func columns(t *testing.T, db *sqlx.DB, table string) map[string]bool {
	t.Helper()
	var names []string
	if err := db.Select(&names, `SELECT name FROM pragma_table_info(?)`, table); err != nil {
		t.Fatal(err)
	}
	set := map[string]bool{}
	for _, n := range names {
		set[n] = true
	}
	return set
}

func TestSchemaHasOnlyThePasswordVault(t *testing.T) {
	db, err := New(filepath.Join(t.TempDir(), "latest.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	users := columns(t, db, "users")
	for _, want := range []string{"vault_pass_salt", "vault_pass_dek", "vault_failed_attempts", "vault_locked_until"} {
		if !users[want] {
			t.Errorf("missing column %s", want)
		}
	}
	for _, gone := range []string{"vault_pin_salt", "vault_pin_dek", "vault_pin_hash", "vault_pass_hash", "vault_salt"} {
		if users[gone] {
			t.Errorf("column %s should be dropped", gone)
		}
	}
	if !columns(t, db, "notes")["enc_version"] {
		t.Error("missing notes.enc_version")
	}
}

func TestMigrationV4KeepsPasswordVaultsAndNotes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v3.db")
	raw, err := sqlx.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		schemaV1, schemaV2, schemaV3, `PRAGMA user_version = 3`,
		`INSERT INTO users (id, username, email, password_hash, vault_pass_salt, vault_pass_dek, vault_pin_salt, vault_pin_dek, vault_failed_attempts)
		 VALUES ('both','both','both@x','h','ps','pd','is','id',2)`,
		`INSERT INTO users (id, username, email, password_hash, vault_pin_salt, vault_pin_dek, vault_failed_attempts, vault_locked_until)
		 VALUES ('pin','pin','pin@x','h','is','id',7,'2099-01-01T00:00:00Z')`,
		`INSERT INTO notes (id, user_id, title, body, body_nonce, is_secret, enc_version) VALUES ('n','pin','t','AAAA','AAAA',1,2)`,
		`INSERT INTO notes (id, user_id, title, body, body_nonce, is_secret, enc_version) VALUES ('kept','both','t','AAAA','AAAA',1,2)`,
		`INSERT INTO notes (id, user_id, title, body, enc_version) VALUES ('plain','pin','t','text',2)`,
	} {
		if _, err := raw.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	raw.Close()

	db, err := New(path)
	if err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	defer db.Close()

	var both struct {
		Salt     string `db:"vault_pass_salt"`
		DEK      string `db:"vault_pass_dek"`
		Attempts int    `db:"vault_failed_attempts"`
	}
	if err := db.Get(&both, `SELECT vault_pass_salt, vault_pass_dek, vault_failed_attempts FROM users WHERE id='both'`); err != nil {
		t.Fatal(err)
	}
	if both.Salt != "ps" || both.DEK != "pd" || both.Attempts != 2 {
		t.Fatalf("password vault changed: %+v", both)
	}
	var cleared int
	db.Get(&cleared, `SELECT COUNT(*) FROM users WHERE id='pin' AND vault_failed_attempts=0 AND vault_locked_until IS NULL AND vault_pass_dek IS NULL`)
	if cleared != 1 {
		t.Fatal("lockout of the PIN-only user was not cleared")
	}
	var notes int
	db.Get(&notes, `SELECT COUNT(*) FROM notes WHERE id='n' AND body='AAAA'`)
	if notes != 1 {
		t.Fatal("secret note was removed or altered")
	}
	// Marked as orphaned, so opening it later explains why instead of failing.
	for id, want := range map[string]int{"n": 1, "kept": 2, "plain": 2} {
		var v int
		if err := db.Get(&v, `SELECT enc_version FROM notes WHERE id=?`, id); err != nil || v != want {
			t.Errorf("note %s: enc_version=%d err=%v, want %d", id, v, err, want)
		}
	}
}
