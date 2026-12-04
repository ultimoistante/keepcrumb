package database

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPurgeExpiredRefreshTokens(t *testing.T) {
	db, err := New(filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(`INSERT INTO users (id, username, email, password_hash) VALUES ('u1','u1','u1@x.io','h')`)
	mustExec(`INSERT INTO refresh_tokens (id, user_id, token_hash, expires_at) VALUES ('a','u1','h1','2000-01-01T00:00:00Z')`)
	mustExec(`INSERT INTO refresh_tokens (id, user_id, token_hash, expires_at) VALUES ('b','u1','h2','2999-01-01T00:00:00Z')`)

	n, err := PurgeExpiredRefreshTokens(db)
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v, want 1 nil", n, err)
	}
	var left int
	db.Get(&left, `SELECT COUNT(*) FROM refresh_tokens`)
	if left != 1 {
		t.Fatalf("left=%d, want 1", left)
	}
}

func TestSweepOrphanAttachments(t *testing.T) {
	db, err := New(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	dir := t.TempDir()

	known := strings.Repeat("K", 43)
	orphan := strings.Repeat("O", 43) + ".png" // legacy names had an extension
	for _, q := range []string{
		`INSERT INTO users (id, username, email, password_hash) VALUES ('u1','u1','u1@x.io','h')`,
		`INSERT INTO notes (id, user_id) VALUES ('n1','u1')`,
		`INSERT INTO attachments (id, note_id, user_id, stored_name, original_name) VALUES ('a1','n1','u1','` + known + `','k')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	write := func(name string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write(known)
	write(orphan)
	write("README.txt") // not ours: must never be touched
	oldTmp := write(".upload-123")
	write(".upload-456") // recent: an upload may be in progress
	past := time.Now().Add(-2 * time.Hour)
	os.Chtimes(oldTmp, past, past)

	n, err := SweepOrphanAttachments(db, dir)
	if err != nil || n != 2 {
		t.Fatalf("removed=%d err=%v, want 2", n, err)
	}
	for _, keep := range []string{known, "README.txt", ".upload-456"} {
		if _, err := os.Stat(filepath.Join(dir, keep)); err != nil {
			t.Errorf("%s was removed", keep)
		}
	}
}
