package vault

import (
	"errors"
	"testing"

	"github.com/jmoiron/sqlx"

	"keepcrumb/backend/utils"
)

// seedLegacy reproduces the v1 data layout: bcrypt hashes of PIN and password,
// one shared salt, and notes encrypted with keys derived from either credential.
func seedLegacy(t *testing.T, db *sqlx.DB) {
	t.Helper()
	salt, _ := utils.NewSalt()
	pinHash, _ := utils.HashPassword("1234")
	passHash, _ := utils.HashPassword("long-secret")
	mustExec(t, db, `UPDATE users SET vault_salt=?, vault_pin_hash=?, vault_pass_hash=? WHERE id='u1'`, salt, pinHash, passHash)

	insertLegacyNote(t, db, "n-pin", "body via pin", "1234", salt)
	insertLegacyNote(t, db, "n-pass", "body via password", "long-secret", salt)
	mustExec(t, db, `INSERT INTO notes (id, user_id, title, is_secret) VALUES ('n-empty','u1','empty',1)`)
}

func insertLegacyNote(t *testing.T, db *sqlx.DB, id, plain, cred, salt string) {
	t.Helper()
	ct, nonce, err := utils.EncryptBody(plain, cred, salt)
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO notes (id, user_id, title, body, body_nonce, is_secret) VALUES (?, 'u1', ?, ?, ?, 1)`, id, id, ct, nonce)
}

func mustExec(t *testing.T, db *sqlx.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func decryptNote(t *testing.T, db *sqlx.DB, id string, dek []byte) string {
	t.Helper()
	var n struct {
		Body       string  `db:"body"`
		Nonce      *string `db:"body_nonce"`
		EncVersion int     `db:"enc_version"`
	}
	if err := db.Get(&n, `SELECT body, body_nonce, enc_version FROM notes WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	if n.Nonce == nil {
		return ""
	}
	if n.EncVersion != 2 {
		t.Fatalf("note %s enc_version=%d, want 2", id, n.EncVersion)
	}
	p, err := utils.DecryptBodyWithKey(n.Body, *n.Nonce, dek)
	if err != nil {
		t.Fatalf("decrypt %s: %v", id, err)
	}
	return p
}

func TestMigrateLegacyVault(t *testing.T) {
	s, db := newTestService(t)
	seedLegacy(t, db)

	if _, err := s.Unlock(ctx, "u1", "1234"); !errors.Is(err, ErrNeedsMigration) {
		t.Fatalf("unlock before migration: %v", err)
	}
	if _, err := s.Migrate(ctx, "u1", "1234", "", false); !errors.Is(err, ErrInvalidCredential) {
		t.Fatalf("missing password must be refused: %v", err)
	}
	skipped, err := s.Migrate(ctx, "u1", "1234", "long-secret", false)
	if err != nil || skipped != 0 {
		t.Fatalf("migrate: skipped=%d err=%v", skipped, err)
	}

	dek, err := s.Unlock(ctx, "u1", "1234")
	if err != nil {
		t.Fatal(err)
	}
	if got := decryptNote(t, db, "n-pin", dek); got != "body via pin" {
		t.Fatalf("n-pin=%q", got)
	}
	if got := decryptNote(t, db, "n-pass", dek); got != "body via password" {
		t.Fatalf("n-pass=%q", got)
	}
	if _, err := s.Unlock(ctx, "u1", "long-secret"); err != nil {
		t.Fatalf("password after migration: %v", err)
	}

	var legacyLeft int
	db.Get(&legacyLeft, `SELECT COUNT(*) FROM users WHERE id='u1' AND (vault_salt IS NOT NULL OR vault_pin_hash IS NOT NULL OR vault_pass_hash IS NOT NULL)`)
	if legacyLeft != 0 {
		t.Fatal("legacy columns not cleared")
	}
	if _, err := s.Migrate(ctx, "u1", "1234", "long-secret", false); !errors.Is(err, ErrNotLegacy) {
		t.Fatalf("second migrate: %v", err)
	}
}

func TestMigrateWithUndecryptableNote(t *testing.T) {
	s, db := newTestService(t)
	seedLegacy(t, db)
	otherSalt, _ := utils.NewSalt()
	insertLegacyNote(t, db, "n-lost", "lost", "0000", otherSalt) // e.g. orphaned by the old SetupVault bug

	n, err := s.Migrate(ctx, "u1", "1234", "long-secret", false)
	if !errors.Is(err, ErrUndecryptable) || n != 1 {
		t.Fatalf("without force: n=%d err=%v", n, err)
	}
	var stillLegacy int
	db.Get(&stillLegacy, `SELECT COUNT(*) FROM users WHERE id='u1' AND vault_salt IS NOT NULL`)
	if stillLegacy != 1 {
		t.Fatal("nothing must change when migration is refused")
	}

	n, err = s.Migrate(ctx, "u1", "1234", "long-secret", true)
	if err != nil || n != 1 {
		t.Fatalf("with force: n=%d err=%v", n, err)
	}
	var v int
	db.Get(&v, `SELECT enc_version FROM notes WHERE id='n-lost'`)
	if v != 1 {
		t.Fatalf("unreadable note must keep enc_version=1, got %d", v)
	}
}

func TestMigrateCountsFailedAttempts(t *testing.T) {
	s, db := newTestService(t)
	seedLegacy(t, db)
	for i := 0; i < 4; i++ {
		s.Migrate(ctx, "u1", "0000", "wrong-pass", false)
	}
	var locked *LockedError
	if _, err := s.Migrate(ctx, "u1", "0000", "wrong-pass", false); !errors.As(err, &locked) {
		t.Fatalf("5th failure: %v", err)
	}
}
