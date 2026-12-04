package server_test

import (
	"net/http"
	"strings"
	"testing"

	"keepcrumb/backend/internal/testenv"
	"keepcrumb/backend/utils"
)

type meResp struct {
	HasVault            bool `json:"has_vault"`
	VaultHasPIN         bool `json:"vault_has_pin"`
	VaultHasPassword    bool `json:"vault_has_password"`
	VaultNeedsMigration bool `json:"vault_needs_migration"`
}

func getMe(env *testenv.Env, s testenv.Session) meResp {
	resp := env.Do("GET", "/api/auth/me", nil, testenv.WithToken(s.AccessToken))
	env.ExpectStatus(resp, http.StatusOK)
	return testenv.Decode[meResp](env.T, resp)
}

func TestMeExposesVaultFlags(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	if me := getMe(env, s); me.HasVault || me.VaultHasPIN || me.VaultNeedsMigration {
		t.Fatalf("fresh user: %+v", me)
	}
}

type noteResp struct {
	ID       string  `json:"id"`
	Body     *string `json:"body"`
	IsLocked bool    `json:"is_locked"`
}

func setupVault(env *testenv.Env, s testenv.Session, typ, cred string) {
	resp := env.Do("POST", "/api/auth/vault", map[string]string{"type": typ, "credential": cred}, testenv.WithToken(s.AccessToken))
	env.ExpectStatus(resp, http.StatusOK)
}

func createSecret(env *testenv.Env, s testenv.Session, body, cred string) string {
	resp := env.Do("POST", "/api/notes", map[string]any{
		"title": "secret", "body": body, "is_secret": true, "credential": cred,
	}, testenv.WithToken(s.AccessToken))
	env.ExpectStatus(resp, http.StatusCreated)
	return testenv.Decode[noteResp](env.T, resp).ID
}

func unlock(env *testenv.Env, s testenv.Session, id, cred string) *http.Response {
	return env.Do("POST", "/api/notes/"+id+"/unlock", map[string]string{"credential": cred}, testenv.WithToken(s.AccessToken))
}

func TestSecretNoteLifecycle(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	setupVault(env, s, "pin", "1234")

	// Second setup must not wipe the vault.
	resp := env.Do("POST", "/api/auth/vault", map[string]string{"type": "password", "credential": "long-secret"}, testenv.WithToken(s.AccessToken))
	env.ExpectStatus(resp, http.StatusConflict)

	id := createSecret(env, s, "<p>top secret</p>", "1234")

	list := env.Do("GET", "/api/notes", nil, testenv.WithToken(s.AccessToken))
	notes := testenv.Decode[[]noteResp](t, list)
	if len(notes) != 1 || notes[0].Body != nil || !notes[0].IsLocked {
		t.Fatalf("list leaked body: %+v", notes)
	}

	ok := unlock(env, s, id, "1234")
	env.ExpectStatus(ok, http.StatusOK)
	if n := testenv.Decode[noteResp](t, ok); n.Body == nil || *n.Body != "<p>top secret</p>" {
		t.Fatalf("unlock body: %+v", n)
	}
	env.ExpectStatus(unlock(env, s, id, "0000"), http.StatusForbidden)

	// Add a password: it opens the same note.
	resp = env.Do("PATCH", "/api/auth/vault", map[string]string{
		"type": "password", "old_credential": "1234", "new_credential": "long-secret",
	}, testenv.WithToken(s.AccessToken))
	env.ExpectStatus(resp, http.StatusOK)
	env.ExpectStatus(unlock(env, s, id, "long-secret"), http.StatusOK)

	if me := getMe(env, s); !me.VaultHasPIN || !me.VaultHasPassword || me.VaultNeedsMigration {
		t.Fatalf("me: %+v", me)
	}
}

func TestVaultLockoutOverHTTP(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	setupVault(env, s, "pin", "1234")
	id := createSecret(env, s, "x", "1234")
	for i := 0; i < 4; i++ {
		env.ExpectStatus(unlock(env, s, id, "0000"), http.StatusForbidden)
	}
	resp := unlock(env, s, id, "0000")
	env.ExpectStatus(resp, http.StatusLocked)
	if resp.Header.Get("Retry-After") == "" {
		t.Fatal("missing Retry-After")
	}
	env.ExpectStatus(unlock(env, s, id, "1234"), http.StatusLocked)
}

func TestLegacyVaultMigrationOverHTTP(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()

	salt, _ := utils.NewSalt()
	pinHash, _ := utils.HashPassword("1234")
	if _, err := env.DB.Exec(`UPDATE users SET vault_salt=?, vault_pin_hash=? WHERE id=?`, salt, pinHash, s.UserID); err != nil {
		t.Fatal(err)
	}
	ct, nonce, _ := utils.EncryptBody("legacy body", "1234", salt)
	if _, err := env.DB.Exec(`INSERT INTO notes (id, user_id, title, body, body_nonce, is_secret) VALUES ('legacy1', ?, 't', ?, ?, 1)`, s.UserID, ct, nonce); err != nil {
		t.Fatal(err)
	}

	if me := getMe(env, s); !me.VaultNeedsMigration || !me.VaultHasPIN {
		t.Fatalf("me before: %+v", me)
	}
	env.ExpectStatus(unlock(env, s, "legacy1", "1234"), http.StatusConflict)

	resp := env.Do("POST", "/api/auth/vault/migrate", map[string]any{"pin": "1234"}, testenv.WithToken(s.AccessToken))
	env.ExpectStatus(resp, http.StatusOK)

	ok := unlock(env, s, "legacy1", "1234")
	env.ExpectStatus(ok, http.StatusOK)
	if n := testenv.Decode[noteResp](t, ok); n.Body == nil || !strings.Contains(*n.Body, "legacy body") {
		t.Fatalf("body: %+v", n)
	}
}

// Unsecreting a note while editing it must keep the edit, and an empty body
// (a client that never unlocked the note) must not wipe the content.
func TestUnsecretKeepsEditedBodyAndNeverWipes(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	setupVault(env, s, "pin", "1234")
	for _, tc := range []struct{ sent, want string }{{"<p>edited</p>", "<p>edited</p>"}, {"", "<p>orig</p>"}} {
		id := createSecret(env, s, "<p>orig</p>", "1234")
		resp := env.Do("PUT", "/api/notes/"+id, map[string]any{"is_secret": false, "body": tc.sent, "credential": "1234"}, testenv.WithToken(s.AccessToken))
		env.ExpectStatus(resp, http.StatusOK)
		if n := testenv.Decode[noteResp](t, resp); n.Body == nil || *n.Body != tc.want {
			t.Fatalf("sent %q: got %+v", tc.sent, n.Body)
		}
	}
}

// A metadata-only update must not rewrite the encrypted columns: it could
// otherwise undo a concurrent vault migration with the stale ciphertext.
func TestMetadataUpdateDoesNotRewriteCiphertext(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	setupVault(env, s, "pin", "1234")
	id := createSecret(env, s, "x", "1234")
	if _, err := env.DB.Exec(`CREATE TRIGGER no_body_write BEFORE UPDATE OF body, body_nonce, is_secret, enc_version ON notes
		BEGIN SELECT RAISE(ABORT, 'body columns written'); END`); err != nil {
		t.Fatal(err)
	}
	resp := env.Do("PUT", "/api/notes/"+id, map[string]any{"title": "renamed", "is_pinned": true}, testenv.WithToken(s.AccessToken))
	env.ExpectStatus(resp, http.StatusOK)
}
