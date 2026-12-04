package server_test

import (
	"net/http"
	"testing"

	"keepcrumb/backend/internal/testenv"
)

func getMe(env *testenv.Env, s testenv.Session) map[string]any {
	resp := env.Do("GET", "/api/auth/me", nil, testenv.WithToken(s.AccessToken))
	env.ExpectStatus(resp, http.StatusOK)
	return testenv.Decode[map[string]any](env.T, resp)
}

func TestMeExposesOnlyHasVault(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	me := getMe(env, s)
	if me["has_vault"] != false {
		t.Fatalf("fresh user: %+v", me)
	}
	for _, gone := range []string{"vault_has_pin", "vault_has_password", "vault_needs_migration"} {
		if _, ok := me[gone]; ok {
			t.Fatalf("%s is still exposed", gone)
		}
	}
	setupVault(env, s, "right-secret")
	if me := getMe(env, s); me["has_vault"] != true {
		t.Fatalf("after setup: %+v", me)
	}
}

type noteResp struct {
	ID       string  `json:"id"`
	Body     *string `json:"body"`
	IsLocked bool    `json:"is_locked"`
}

func setupVault(env *testenv.Env, s testenv.Session, password string) {
	resp := env.Do("POST", "/api/auth/vault", map[string]string{"password": password}, testenv.WithToken(s.AccessToken))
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
	setupVault(env, s, "right-secret")

	// Second setup must not wipe the vault.
	resp := env.Do("POST", "/api/auth/vault", map[string]string{"password": "long-secret"}, testenv.WithToken(s.AccessToken))
	env.ExpectStatus(resp, http.StatusConflict)

	id := createSecret(env, s, "<p>top secret</p>", "right-secret")

	list := env.Do("GET", "/api/notes", nil, testenv.WithToken(s.AccessToken))
	notes := testenv.Decode[[]noteResp](t, list)
	if len(notes) != 1 || notes[0].Body != nil || !notes[0].IsLocked {
		t.Fatalf("list leaked body: %+v", notes)
	}

	ok := unlock(env, s, id, "right-secret")
	env.ExpectStatus(ok, http.StatusOK)
	if n := testenv.Decode[noteResp](t, ok); n.Body == nil || *n.Body != "<p>top secret</p>" {
		t.Fatalf("unlock body: %+v", n)
	}
	env.ExpectStatus(unlock(env, s, id, "wrong-secret"), http.StatusForbidden)

	// A new password opens the same note; the old one stops working.
	resp = env.Do("PATCH", "/api/auth/vault", map[string]string{
		"old_password": "right-secret", "new_password": "long-secret",
	}, testenv.WithToken(s.AccessToken))
	env.ExpectStatus(resp, http.StatusOK)
	env.ExpectStatus(unlock(env, s, id, "long-secret"), http.StatusOK)
	env.ExpectStatus(unlock(env, s, id, "right-secret"), http.StatusForbidden)
}

func TestShortVaultPasswordIsRejected(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	resp := env.Do("POST", "/api/auth/vault", map[string]string{"password": "12345"}, testenv.WithToken(s.AccessToken))
	env.ExpectStatus(resp, http.StatusUnprocessableEntity)
}

func TestVaultLockoutOverHTTP(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	setupVault(env, s, "right-secret")
	id := createSecret(env, s, "x", "right-secret")
	for i := 0; i < 4; i++ {
		env.ExpectStatus(unlock(env, s, id, "wrong-secret"), http.StatusForbidden)
	}
	resp := unlock(env, s, id, "wrong-secret")
	env.ExpectStatus(resp, http.StatusLocked)
	if resp.Header.Get("Retry-After") == "" {
		t.Fatal("missing Retry-After")
	}
	env.ExpectStatus(unlock(env, s, id, "right-secret"), http.StatusLocked)
}

// Secret notes left behind by a removed PIN or v1 vault cannot be opened, but
// they must not get in the way of a new vault, and they can be deleted.
func TestOrphanedSecretNoteStaysLockedAndDeletable(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	if _, err := env.DB.Exec(`INSERT INTO notes (id, user_id, title, body, body_nonce, is_secret, enc_version) VALUES ('old1', ?, 't', 'AAAA', 'AAAA', 1, 1)`, s.UserID); err != nil {
		t.Fatal(err)
	}
	setupVault(env, s, "right-secret")
	env.ExpectStatus(unlock(env, s, "old1", "right-secret"), http.StatusUnprocessableEntity)
	env.ExpectStatus(env.Do("DELETE", "/api/notes/old1", nil, testenv.WithToken(s.AccessToken)), http.StatusOK)
}

// Unsecreting a note while editing it must keep the edit, and an empty body
// (a client that never unlocked the note) must not wipe the content.
func TestUnsecretKeepsEditedBodyAndNeverWipes(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	setupVault(env, s, "right-secret")
	for _, tc := range []struct{ sent, want string }{{"<p>edited</p>", "<p>edited</p>"}, {"", "<p>orig</p>"}} {
		id := createSecret(env, s, "<p>orig</p>", "right-secret")
		resp := env.Do("PUT", "/api/notes/"+id, map[string]any{"is_secret": false, "body": tc.sent, "credential": "right-secret"}, testenv.WithToken(s.AccessToken))
		env.ExpectStatus(resp, http.StatusOK)
		if n := testenv.Decode[noteResp](t, resp); n.Body == nil || *n.Body != tc.want {
			t.Fatalf("sent %q: got %+v", tc.sent, n.Body)
		}
	}
}

// A metadata-only update must not rewrite the encrypted columns: it could
// otherwise undo a concurrent change of the note with the stale ciphertext.
func TestMetadataUpdateDoesNotRewriteCiphertext(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	setupVault(env, s, "right-secret")
	id := createSecret(env, s, "x", "right-secret")
	if _, err := env.DB.Exec(`CREATE TRIGGER no_body_write BEFORE UPDATE OF body, body_nonce, is_secret, enc_version ON notes
		BEGIN SELECT RAISE(ABORT, 'body columns written'); END`); err != nil {
		t.Fatal(err)
	}
	resp := env.Do("PUT", "/api/notes/"+id, map[string]any{"title": "renamed", "is_pinned": true}, testenv.WithToken(s.AccessToken))
	env.ExpectStatus(resp, http.StatusOK)
}
