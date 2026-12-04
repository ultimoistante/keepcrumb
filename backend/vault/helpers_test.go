package vault

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"golang.org/x/crypto/bcrypt"

	"keepcrumb/backend/database"
	"keepcrumb/backend/utils"
)

// testKeyring uses cheap Argon2 parameters so tests run fast.
// Production always goes through NewKeyring (64 MiB, t=2).
func testKeyring(pepper string) *Keyring {
	k := NewKeyring([]byte(pepper), 2)
	k.time, k.memKiB, k.threads = 1, 1024, 1
	return k
}

// newTestService returns a service on a fresh DB containing user "u1".
func newTestService(t *testing.T) (*Service, *sqlx.DB) {
	t.Helper()
	utils.BcryptCost = bcrypt.MinCost
	db, err := database.New(filepath.Join(t.TempDir(), "vault.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`INSERT INTO users (id, username, email, password_hash) VALUES ('u1','u1','u1@x.io','h')`); err != nil {
		t.Fatal(err)
	}
	return NewService(db, testKeyring(strings.Repeat("p", 32))), db
}
