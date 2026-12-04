package database

import (
	"path/filepath"
	"testing"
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
