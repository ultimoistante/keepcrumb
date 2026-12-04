# Fase 2 — Sessioni e autenticazione

> **Per chi esegue con agenti:** SUB-SKILL RICHIESTA: usare superpowers:subagent-driven-development (consigliato) o superpowers:executing-plans. Step con checkbox (`- [ ]`).

**Obiettivo:** chiudere i problemi del ciclo di vita delle sessioni e del bootstrap:
- enumerazione degli utenti via timing del login;
- refresh token riusabili in parallelo;
- logout mobile che non revoca il token;
- sessioni che sopravvivono al cambio password;
- token scaduti mai cancellati;
- setup iniziale aperto a chiunque;
- possibilità di togliere il ruolo all'ultimo admin.

**Architettura:** modifiche localizzate in `handlers/auth.go`, `handlers/setup.go`, `handlers/admin.go`, più un file di manutenzione DB. Il refresh usa `DELETE … RETURNING` (SQLite ≥ 3.35, incluso in go-sqlite3 1.14.34) per consumare il token in modo atomico.

**Prerequisito:** Fase 1 completata (harness `testenv`, router in `server/`).

**Comando di test (`TEST`):**

```bash
cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./... 2>&1 | grep -v -E 'sqlite3-binding|warning:|^\s*[0-9]+ \||\^~'
```

---

## Mappa dei file

| File | Azione | Responsabilità |
|------|--------|----------------|
| `backend/handlers/auth.go` | Modify | Login a tempo costante, refresh atomico, logout, validazioni condivise |
| `backend/handlers/setup.go` | Modify | Token di setup |
| `backend/handlers/admin.go` | Modify | Revoca delle sessioni, ultimo admin, validazioni |
| `backend/database/maintenance.go` | Create | Pulizia dei refresh token scaduti |
| `backend/database/maintenance_test.go` | Create | Test della pulizia |
| `backend/main.go` | Modify | Goroutine di pulizia periodica |
| `backend/config/config.go` | Modify | `SETUP_TOKEN` |
| `backend/server/router.go` | Modify | Logout spostato tra le rotte pubbliche |
| `backend/internal/testenv/testenv.go` | Modify | Il token di setup nei test |
| `backend/server/sessions_test.go` | Create | Test di sessioni, logout, setup, admin |
| `frontend/src/lib/api/client.ts`, `frontend/src/routes/setup/+page.svelte` | Modify | Campo del token di setup |
| `mobile/src/lib/api/client.ts`, `mobile/src/routes/SetupRoute.svelte` | Modify | Token di setup; logout che invia il refresh token |
| `reset.sh`, `run.sh` | Modify | Mostrano il token di setup dal log |

---

### Task 2.1: Login a tempo costante e gestione corretta degli errori DB

Oggi, se l'utente non esiste, bcrypt non gira e la risposta arriva in pochi ms. Se esiste, servono ~250 ms. In più un errore DB viene restituito come 401.

**Files:**
- Modify: `backend/handlers/auth.go` (funzione `Login`)
- Test: `backend/server/sessions_test.go`

- [ ] **Step 1: Scrivere il test**

Creare `backend/server/sessions_test.go`:

```go
package server_test

import (
	"io"
	"net/http"
	"testing"

	"keepcrumb/backend/internal/testenv"
)

func TestLoginUnknownUserAndWrongPasswordLookIdentical(t *testing.T) {
	env := testenv.New(t)
	env.SetupAdmin()

	unknown := env.Do("POST", "/api/auth/login", map[string]string{"username_or_email": "ghost", "password": "whatever1"})
	wrong := env.Do("POST", "/api/auth/login", map[string]string{"username_or_email": "admin", "password": "whatever1"})

	if unknown.StatusCode != http.StatusUnauthorized || wrong.StatusCode != http.StatusUnauthorized {
		t.Fatalf("statuses: unknown=%d wrong=%d", unknown.StatusCode, wrong.StatusCode)
	}
	ub, _ := io.ReadAll(unknown.Body)
	wb, _ := io.ReadAll(wrong.Body)
	if string(ub) != string(wb) {
		t.Fatalf("bodies differ: %q vs %q", ub, wb)
	}
}
```

- [ ] **Step 2: Eseguire il test**

Run: `TEST`
Expected: PASS anche prima della modifica. Il test protegge il comportamento; il timing si verifica allo Step 5.

- [ ] **Step 3: Implementare**

In `backend/handlers/auth.go` aggiungere `"sync"` agli import e, sopra `Login`:

```go
// dummyHash equalises login timing for unknown users, so response time does
// not reveal whether an account exists. Computed lazily (tests lower the cost first).
var dummyHash = sync.OnceValue(func() string {
	h, _ := utils.HashPassword("keepcrumb-timing-equalizer")
	return h
})
```

In `Login` sostituire il blocco che va da `var user models.User` fino al secondo `if err != nil { ... "database error" ... }` compreso con:

```go
	var user models.User
	err := h.db.Get(&user,
		`SELECT * FROM users WHERE username=? OR email=? LIMIT 1`,
		req.UsernameOrEmail, strings.ToLower(req.UsernameOrEmail),
	)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		utils.CheckPassword(req.Password, dummyHash())
		jsonError(w, http.StatusUnauthorized, "invalid credentials")
		return
	case err != nil:
		jsonError(w, http.StatusInternalServerError, "database error")
		return
	case !utils.CheckPassword(req.Password, user.PasswordHash):
		jsonError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
```

- [ ] **Step 4: Eseguire i test**

Run: `TEST`
Expected: tutti `ok`.

- [ ] **Step 5: Verifica manuale del timing** (backend di sviluppo avviato con `./restart.sh`)

```bash
for u in ghost admin; do
  curl -s -o /dev/null -w "$u %{time_total}\n" -H 'Content-Type: application/json' \
    -d "{\"username_or_email\":\"$u\",\"password\":\"wrongpass1\"}" http://localhost:8080/api/auth/login
done
```

Expected: tempi dello stesso ordine di grandezza per i due utenti (entrambi ~0,2–0,4 s).

- [ ] **Step 6: Commit**

```bash
git add backend/handlers/auth.go backend/server/sessions_test.go
git commit -m "fix(auth): constant-time login for unknown users; report DB errors as 500"
```

---

### Task 2.2: Rotazione atomica del refresh token

Oggi il token viene letto, poi cancellato senza controllare il risultato. Due refresh in parallelo con lo stesso token vanno a buon fine entrambi.

**Files:**
- Modify: `backend/handlers/auth.go` (funzione `Refresh`, nuovo helper `readRefreshToken`)
- Test: `backend/server/sessions_test.go`

- [ ] **Step 1: Scrivere i test che falliscono**

Aggiungere a `backend/server/sessions_test.go`:

```go
func TestRefreshTokenIsSingleUse(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()

	first := env.Do("POST", "/api/auth/refresh", nil, testenv.WithCookie(s.RefreshCookie))
	env.ExpectStatus(first, http.StatusOK)

	reuse := env.Do("POST", "/api/auth/refresh", nil, testenv.WithCookie(s.RefreshCookie))
	env.ExpectStatus(reuse, http.StatusUnauthorized)
}

func TestRefreshConcurrentReuseOnlyOneWins(t *testing.T) {
	env := testenv.New(t)
	env.SetupAdmin()
	s := env.Login("admin", testenv.DefaultPassword, testenv.WithHeader("X-Client-Type", "capacitor"))

	const n = 8
	results := make(chan int, n)
	for i := 0; i < n; i++ {
		go func() {
			req, _ := http.NewRequest("POST", env.Server.URL+"/api/auth/refresh",
				strings.NewReader(`{"refresh_token":"`+s.RefreshToken+`"}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Client-Type", "capacitor")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				results <- -1
				return
			}
			resp.Body.Close()
			results <- resp.StatusCode
		}()
	}
	ok := 0
	for i := 0; i < n; i++ {
		if <-results == http.StatusOK {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("%d concurrent refreshes succeeded, want exactly 1", ok)
	}
}

func TestExpiredRefreshTokenRejected(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	if _, err := env.DB.Exec(`UPDATE refresh_tokens SET expires_at='2000-01-01T00:00:00Z'`); err != nil {
		t.Fatal(err)
	}
	resp := env.Do("POST", "/api/auth/refresh", nil, testenv.WithCookie(s.RefreshCookie))
	env.ExpectStatus(resp, http.StatusUnauthorized)
}
```

Aggiungere `"strings"` agli import del file di test.

- [ ] **Step 2: Eseguire per vederli fallire**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./server/ -run 'Refresh' -count=5 2>&1 | grep -E '^(---|ok|FAIL)'`
Expected: `TestRefreshConcurrentReuseOnlyOneWins` fallisce in almeno uno dei 5 giri (`N concurrent refreshes succeeded`). Gli altri possono passare.

- [ ] **Step 3: Implementare**

In `backend/handlers/auth.go` sostituire l'intera funzione `Refresh` con:

```go
func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	rawToken := readRefreshToken(r)
	if rawToken == "" {
		// No token by any means: not an error, just no active session.
		w.WriteHeader(http.StatusNoContent)
		return
	}

	// Consume the token atomically: of several concurrent requests carrying
	// the same token, exactly one gets the row back.
	var row struct {
		UserID string `db:"user_id"`
		Valid  bool   `db:"valid"`
	}
	err := h.db.Get(&row,
		`DELETE FROM refresh_tokens WHERE token_hash=?
		 RETURNING user_id, (expires_at > strftime('%Y-%m-%dT%H:%M:%SZ','now')) AS valid`,
		hashToken(rawToken),
	)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !row.Valid) {
		h.clearRefreshCookie(w)
		jsonError(w, http.StatusUnauthorized, "invalid or expired refresh token")
		return
	}
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "database error")
		return
	}

	var user models.User
	if err := h.db.Get(&user, `SELECT * FROM users WHERE id=?`, row.UserID); err != nil {
		jsonError(w, http.StatusUnauthorized, "user not found")
		return
	}

	accessToken, err := utils.GenerateAccessToken(user.ID, user.Username, h.cfg.JWTSecret, h.cfg.AccessTokenTTL)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to generate token")
		return
	}
	newRaw, err := h.issueRefreshTokenRaw(w, user.ID)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to issue refresh token")
		return
	}

	resp := map[string]string{"access_token": accessToken}
	if r.Header.Get("X-Client-Type") == "capacitor" {
		resp["refresh_token"] = newRaw
	}
	jsonResponse(w, http.StatusOK, resp)
}

// readRefreshToken returns the refresh token from the httpOnly cookie (web)
// or from the JSON body {"refresh_token": "..."} (Capacitor).
func readRefreshToken(r *http.Request) string {
	if c, err := r.Cookie(refreshCookieName); err == nil && c.Value != "" {
		return c.Value
	}
	var body struct {
		RefreshToken string `json:"refresh_token"`
	}
	_ = decodeJSON(r, &body) // empty body is fine
	return body.RefreshToken
}
```

`issueRefreshTokenRaw` scrive `expires_at` con `expiresAt.UTC().Format(time.RFC3339)`, cioè `YYYY-MM-DDTHH:MM:SSZ`: lo stesso formato di `strftime` nella query, quindi il confronto tra stringhe è corretto.

- [ ] **Step 4: Eseguire i test**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./server/ -run 'Refresh' -count=10 -race 2>&1 | grep -E '^(---|ok|FAIL)'`
Expected: `ok`.

Run: `TEST`
Expected: tutti `ok`.

- [ ] **Step 5: Commit**

```bash
git add backend/handlers/auth.go backend/server/sessions_test.go
git commit -m "fix(auth): consume refresh tokens atomically with DELETE ... RETURNING"
```

---

### Task 2.3: Il logout revoca anche il token mobile

Oggi `Logout` legge solo il cookie, quindi il token mobile resta valido per 7 giorni. In più la rotta richiede un access token valido: se è scaduto, il logout fallisce.

**Files:**
- Modify: `backend/handlers/auth.go` (`Logout`)
- Modify: `backend/server/router.go`
- Modify: `mobile/src/lib/api/client.ts` (`auth.logout`)
- Test: `backend/server/sessions_test.go`

- [ ] **Step 1: Scrivere i test che falliscono**

```go
func TestLogoutRevokesCapacitorToken(t *testing.T) {
	env := testenv.New(t)
	env.SetupAdmin()
	s := env.Login("admin", testenv.DefaultPassword, testenv.WithHeader("X-Client-Type", "capacitor"))

	// No access token: logout must work even after the access token expired.
	resp := env.Do("POST", "/api/auth/logout", map[string]string{"refresh_token": s.RefreshToken})
	env.ExpectStatus(resp, http.StatusOK)

	resp = env.Do("POST", "/api/auth/refresh", map[string]string{"refresh_token": s.RefreshToken},
		testenv.WithHeader("X-Client-Type", "capacitor"))
	env.ExpectStatus(resp, http.StatusUnauthorized)
}

func TestLogoutRevokesWebCookie(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	resp := env.Do("POST", "/api/auth/logout", nil, testenv.WithCookie(s.RefreshCookie))
	env.ExpectStatus(resp, http.StatusOK)
	resp = env.Do("POST", "/api/auth/refresh", nil, testenv.WithCookie(s.RefreshCookie))
	env.ExpectStatus(resp, http.StatusUnauthorized)
}
```

- [ ] **Step 2: Eseguire per vederli fallire**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./server/ -run Logout 2>&1 | grep -E '^(---|ok|FAIL)|want'`
Expected: `TestLogoutRevokesCapacitorToken` FAIL con `status 401, want 200`, perché manca l'access token.

- [ ] **Step 3: Implementare il backend**

Sostituire `Logout` in `backend/handlers/auth.go`:

```go
// Logout revokes the presented refresh token (cookie or JSON body) and clears
// the cookie. It is a public route: possession of the refresh token is the
// only proof needed to revoke it, and it must work after the access token expired.
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if raw := readRefreshToken(r); raw != "" {
		if _, err := h.db.Exec(`DELETE FROM refresh_tokens WHERE token_hash=?`, hashToken(raw)); err != nil {
			jsonError(w, http.StatusInternalServerError, "failed to revoke session")
			return
		}
	}
	h.clearRefreshCookie(w)
	jsonResponse(w, http.StatusOK, map[string]string{"message": "logged out"})
}
```

In `backend/server/router.go`:
- togliere `r.Post("/api/auth/logout", authHandler.Logout)` dal gruppo protetto;
- aggiungerlo al gruppo pubblico, subito dopo `r.Post("/api/auth/refresh", authHandler.Refresh)`.

- [ ] **Step 4: Eseguire i test**

Run: `TEST`
Expected: tutti `ok`.

- [ ] **Step 5: Il client mobile invia il token**

In `mobile/src/lib/api/client.ts`, nell'oggetto `auth`, sostituire:

```ts
    logout: () => request<{ message: string }>('POST', '/auth/logout'),
```

con:

```ts
    logout: async () => {
        const refresh_token = (await getStoredRefreshToken()) ?? '';
        return request<{ message: string }>('POST', '/auth/logout', { refresh_token });
    },
```

`mobile/src/lib/stores/auth.ts:75-81` chiama già `authApi.logout()` **prima** di `clearStoredRefreshToken()`: l'ordine è corretto e non va cambiato.

- [ ] **Step 6: Verificare la build mobile**

Run: `cd mobile && npm run build 2>&1 | tail -3`
Expected: build completata senza errori TypeScript.

- [ ] **Step 7: Commit**

```bash
git add backend/handlers/auth.go backend/server mobile/src/lib/api/client.ts
git commit -m "fix(auth): logout revokes body-supplied refresh tokens and no longer needs a valid access token"
```

---

### Task 2.4: Revocare le sessioni quando l'admin cambia la password

**Files:**
- Modify: `backend/handlers/admin.go` (`UpdateUser`)
- Test: `backend/server/sessions_test.go`

- [ ] **Step 1: Scrivere il test che fallisce**

```go
func TestAdminPasswordChangeRevokesSessions(t *testing.T) {
	env := testenv.New(t)
	admin := env.SetupAdmin()
	bob := env.CreateUser(admin, "bob")

	resp := env.Do("PUT", "/api/admin/users/"+bob.UserID,
		map[string]string{"password": "newpassword1"}, testenv.WithToken(admin.AccessToken))
	env.ExpectStatus(resp, http.StatusOK)

	resp = env.Do("POST", "/api/auth/refresh", nil, testenv.WithCookie(bob.RefreshCookie))
	env.ExpectStatus(resp, http.StatusUnauthorized)
}
```

- [ ] **Step 2: Eseguire per vederlo fallire**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./server/ -run AdminPasswordChange 2>&1 | grep -E 'want|ok|FAIL'`
Expected: FAIL `status 200, want 401`.

- [ ] **Step 3: Implementare**

In `backend/handlers/admin.go`, funzione `UpdateUser`, sostituire tutto il codice da `var newHash string` fino alla fine della funzione con:

```go
	passwordChanged := req.Password != nil && *req.Password != ""
	newHash := target.PasswordHash
	if passwordChanged {
		if len(*req.Password) < 8 {
			jsonError(w, http.StatusUnprocessableEntity, "password must be at least 8 characters")
			return
		}
		hash, err := utils.HashPassword(*req.Password)
		if err != nil {
			jsonError(w, http.StatusInternalServerError, "failed to hash password")
			return
		}
		newHash = hash
	}

	tx, err := h.db.Beginx()
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback() //nolint:errcheck

	_, err = tx.Exec(
		`UPDATE users SET username=?, email=?, password_hash=?, is_admin=?,
		        updated_at=strftime('%Y-%m-%dT%H:%M:%SZ','now')
		 WHERE id=?`,
		target.Username, target.Email, newHash, target.IsAdmin, targetID,
	)
	if err != nil {
		if isUniqueConstraintError(err) {
			jsonError(w, http.StatusConflict, "username or email already taken")
			return
		}
		jsonError(w, http.StatusInternalServerError, "failed to update user")
		return
	}
	if passwordChanged {
		// Existing access tokens stay valid until they expire (ACCESS_TOKEN_TTL_MINUTES).
		if _, err := tx.Exec(`DELETE FROM refresh_tokens WHERE user_id=?`, targetID); err != nil {
			jsonError(w, http.StatusInternalServerError, "failed to revoke sessions")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to update user")
		return
	}

	var updated models.User
	if err := h.db.Get(&updated, `SELECT * FROM users WHERE id=?`, targetID); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to fetch updated user")
		return
	}
	jsonResponse(w, http.StatusOK, updated.Public())
}
```

Questo task corregge anche `updated_at`: prima era scritto con `time.Now()` in un formato diverso dalle altre tabelle. Se `"time"` non è più usato in `admin.go`, toglierlo dagli import.

- [ ] **Step 4: Eseguire i test**

Run: `TEST`
Expected: tutti `ok`.

- [ ] **Step 5: Commit**

```bash
git add backend/handlers/admin.go backend/server/sessions_test.go
git commit -m "fix(admin): revoke refresh tokens when an admin resets a password"
```

---

### Task 2.5: Pulizia periodica dei refresh token scaduti

**Files:**
- Create: `backend/database/maintenance.go`
- Test: `backend/database/maintenance_test.go`
- Modify: `backend/main.go`

- [ ] **Step 1: Scrivere il test che fallisce** `backend/database/maintenance_test.go`

```go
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
```

- [ ] **Step 2: Eseguire per vederlo fallire**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./database/ 2>&1 | grep -E 'undefined|ok|FAIL'`
Expected: `undefined: PurgeExpiredRefreshTokens`.

- [ ] **Step 3: Implementare** `backend/database/maintenance.go`

```go
package database

import "github.com/jmoiron/sqlx"

// PurgeExpiredRefreshTokens deletes refresh tokens past their expiry and
// returns how many were removed.
func PurgeExpiredRefreshTokens(db *sqlx.DB) (int64, error) {
	res, err := db.Exec(`DELETE FROM refresh_tokens WHERE expires_at <= strftime('%Y-%m-%dT%H:%M:%SZ','now')`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
```

- [ ] **Step 4: Avviare la pulizia da `main.go`**

In `backend/main.go`, subito dopo `defer stop()`, aggiungere:

```go
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			if n, err := database.PurgeExpiredRefreshTokens(db); err != nil {
				log.Printf("purge refresh tokens: %v", err)
			} else if n > 0 {
				log.Printf("purged %d expired refresh tokens", n)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
```

- [ ] **Step 5: Test e build**

Run: `TEST`
Expected: tutti `ok`.

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go build -o keepcrumb-backend . && echo BUILD_OK`
Expected: `BUILD_OK`.

- [ ] **Step 6: Commit**

```bash
git add backend/database backend/main.go
git commit -m "feat(db): hourly purge of expired refresh tokens"
```

---

### Task 2.6: Token di setup per il primo avvio

Oggi chi raggiunge il server prima del proprietario può chiamare `POST /api/setup` e diventare admin.

**Files:**
- Modify: `backend/config/config.go`
- Modify: `backend/handlers/setup.go`
- Modify: `backend/internal/testenv/testenv.go`
- Test: `backend/server/sessions_test.go`
- Modify: `frontend/src/lib/api/client.ts`, `frontend/src/routes/setup/+page.svelte`
- Modify: `mobile/src/lib/api/client.ts`, `mobile/src/routes/SetupRoute.svelte`
- Modify: `reset.sh`, `run.sh`

- [ ] **Step 1: Scrivere il test che fallisce**

```go
func TestSetupRequiresToken(t *testing.T) {
	env := testenv.New(t)
	body := func(tok string) map[string]any {
		return map[string]any{
			"username": "admin", "email": "admin@example.com", "password": testenv.DefaultPassword,
			"allow_self_registration": false, "setup_token": tok,
		}
	}
	env.ExpectStatus(env.Do("POST", "/api/setup", body("")), http.StatusForbidden)
	env.ExpectStatus(env.Do("POST", "/api/setup", body("wrong")), http.StatusForbidden)
	env.ExpectStatus(env.Do("POST", "/api/setup", body(env.Cfg.SetupToken)), http.StatusCreated)
	env.ExpectStatus(env.Do("POST", "/api/setup", body(env.Cfg.SetupToken)), http.StatusConflict)
}
```

- [ ] **Step 2: Config e harness**

In `backend/config/config.go` aggiungere il campo `SetupToken string` e in `Load()`:

```go
		SetupToken:               os.Getenv("SETUP_TOKEN"),
```

In `backend/internal/testenv/testenv.go`:
- aggiungere `SetupToken: "test-setup-token",` al letterale `cfg`;
- in `SetupAdmin` aggiungere `"setup_token": e.Cfg.SetupToken,` alla mappa del body.

- [ ] **Step 3: Eseguire per vederlo fallire**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./server/ -run TestSetupRequiresToken 2>&1 | grep -E 'want|ok|FAIL'`
Expected: FAIL `status 201, want 403`.

- [ ] **Step 4: Implementare in `backend/handlers/setup.go`**

Aggiungere `"crypto/subtle"` e `"log"` agli import. Sostituire la struct e il costruttore:

```go
type SetupHandler struct {
	db    *sqlx.DB
	cfg   *config.Config
	token string
}

// NewSetupHandler prepares first-run setup. When the app is not initialised
// and SETUP_TOKEN is unset, a one-time token is generated and printed to the
// log: only someone with access to the server logs can create the admin.
func NewSetupHandler(db *sqlx.DB, cfg *config.Config) *SetupHandler {
	h := &SetupHandler{db: db, cfg: cfg, token: cfg.SetupToken}
	if !IsInitialized(db) && h.token == "" {
		t, err := utils.RandomID(18)
		if err != nil {
			panic("setup: cannot generate token: " + err.Error())
		}
		h.token = t
		log.Printf("════════ FIRST-RUN SETUP TOKEN: %s ════════", t)
	}
	return h
}
```

In `setupRequest` aggiungere:

```go
	SetupToken            string `json:"setup_token"`
```

In `Initialize`, subito dopo il blocco `decodeJSON` (prima di `req.Username = ...`):

```go
	if h.token == "" || subtle.ConstantTimeCompare([]byte(req.SetupToken), []byte(h.token)) != 1 {
		jsonError(w, http.StatusForbidden, "invalid setup token")
		return
	}
```

- [ ] **Step 5: Eseguire i test**

Run: `TEST`
Expected: tutti `ok`.

- [ ] **Step 6: Frontend web**

In `frontend/src/lib/api/client.ts`, interfaccia `SetupPayload`, aggiungere `setup_token: string;`.

In `frontend/src/routes/setup/+page.svelte`:
- aggiungere `let setupToken = "";` vicino a `let username = "admin";`;
- nella chiamata `setup.initialize({ ... })` aggiungere `setup_token: setupToken.trim(),`;
- nel `<form>`, come **primo** campo prima di Username:

```svelte
                <!-- Setup token -->
                <div class="form-control">
                    <label class="flex flex-col gap-1.5 pb-1" for="setup-token">
                        <span class="flex flex-col gap-1.5-text font-medium">Setup token</span>
                    </label>
                    <input id="setup-token" type="text" placeholder="Printed in the server log at first start" class="flex h-10 w-full rounded-md border border-border bg-background px-3 py-2 text-sm font-mono" bind:value={setupToken} autocomplete="off" required />
                </div>
```

- [ ] **Step 7: Mobile**

In `mobile/src/lib/api/client.ts` aggiungere `setup_token: string;` all'interfaccia del payload di setup (stesso nome dell'interfaccia web; verificare con `grep -n "allow_self_registration" mobile/src/lib/api/client.ts`).

In `mobile/src/routes/SetupRoute.svelte`:
- aggiungere `let setupToken = "";`;
- passare `setup_token: setupToken.trim()` a `setup.initialize`;
- aggiungere come primo campo del form, copiando le classi del campo Username già presente nel file:

```svelte
            <label for="setup-token">Setup token</label>
            <input id="setup-token" type="text" placeholder="From the server log" bind:value={setupToken} autocomplete="off" required />
```

- [ ] **Step 8: Script di sviluppo**

In `reset.sh`, dopo la riga `echo -e "${GREEN}Backend ready. Setup status: ${STATUS}${NC}"`, aggiungere:

```bash
echo -e "${YELLOW}Setup token:${NC} $(grep -o 'FIRST-RUN SETUP TOKEN: [^ ]*' /tmp/keepcrumb-backend.log | tail -1 | cut -d' ' -f4)"
```

In `run.sh`, prima di `echo -e "${GREEN}Both servers running.${NC}"`, aggiungere:

```bash
sleep 2
TOKEN_LINE=$(grep -o 'FIRST-RUN SETUP TOKEN: [^ ]*' /tmp/keepcrumb-backend.log | tail -1)
[ -n "$TOKEN_LINE" ] && echo -e "${YELLOW}${TOKEN_LINE}${NC}"
```

- [ ] **Step 9: Verifica end-to-end**

Run: `./reset.sh`
Expected: viene stampato `Setup token: <valore>`. Aprire http://localhost:5173: il setup senza token mostra `invalid setup token`; con il token completa e fa login.

Run: `cd frontend && npm run build 2>&1 | tail -2 && cd ../mobile && npm run build 2>&1 | tail -2`
Expected: entrambe le build OK.

- [ ] **Step 10: Commit**

```bash
git add backend frontend/src mobile/src reset.sh run.sh
git commit -m "feat(setup): require a one-time setup token for first-run admin creation"
```

---

### Task 2.7: Ultimo admin protetto e validazioni coerenti

**Files:**
- Modify: `backend/handlers/auth.go` (`validateRegister` + nuovi helper)
- Modify: `backend/handlers/admin.go` (`UpdateUser`)
- Test: `backend/server/sessions_test.go`

- [ ] **Step 1: Scrivere i test che falliscono**

```go
func TestCannotDemoteLastAdmin(t *testing.T) {
	env := testenv.New(t)
	admin := env.SetupAdmin()

	resp := env.Do("PUT", "/api/admin/users/"+admin.UserID,
		map[string]any{"is_admin": false}, testenv.WithToken(admin.AccessToken))
	env.ExpectStatus(resp, http.StatusConflict)

	resp = env.Do("POST", "/api/admin/users", map[string]any{
		"username": "admin2", "email": "admin2@example.com", "password": testenv.DefaultPassword, "is_admin": true,
	}, testenv.WithToken(admin.AccessToken))
	env.ExpectStatus(resp, http.StatusCreated)

	resp = env.Do("PUT", "/api/admin/users/"+admin.UserID,
		map[string]any{"is_admin": false}, testenv.WithToken(admin.AccessToken))
	env.ExpectStatus(resp, http.StatusOK)
}

func TestAdminUpdateValidatesUsernameAndEmail(t *testing.T) {
	env := testenv.New(t)
	admin := env.SetupAdmin()
	bob := env.CreateUser(admin, "bob")

	resp := env.Do("PUT", "/api/admin/users/"+bob.UserID,
		map[string]any{"username": "bad name!"}, testenv.WithToken(admin.AccessToken))
	env.ExpectStatus(resp, http.StatusUnprocessableEntity)

	resp = env.Do("PUT", "/api/admin/users/"+bob.UserID,
		map[string]any{"email": "a@b@c"}, testenv.WithToken(admin.AccessToken))
	env.ExpectStatus(resp, http.StatusUnprocessableEntity)
}
```

- [ ] **Step 2: Eseguire per vederli fallire**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./server/ -run 'LastAdmin|ValidatesUsername' 2>&1 | grep -E 'want|ok|FAIL'`
Expected: FAIL `status 200, want 409` e `status 200, want 422`.

- [ ] **Step 3: Validazioni condivise in `backend/handlers/auth.go`**

Aggiungere `"net/mail"` e `"unicode/utf8"` agli import. Sostituire `validateRegister` con:

```go
func validateUsername(u string) error {
	if n := utf8.RuneCountInString(u); n < 3 || n > 32 {
		return errors.New("username must be 3-32 characters")
	}
	for _, c := range u {
		if !unicode.IsLetter(c) && !unicode.IsDigit(c) && c != '_' && c != '-' {
			return errors.New("username may only contain letters, digits, _ or -")
		}
	}
	return nil
}

func validateEmail(e string) error {
	addr, err := mail.ParseAddress(e)
	if err != nil || addr.Address != e {
		return errors.New("invalid email address")
	}
	return nil
}

func validateRegister(req registerRequest) error {
	if err := validateUsername(req.Username); err != nil {
		return err
	}
	if err := validateEmail(req.Email); err != nil {
		return err
	}
	if len(req.Password) < 8 {
		return errors.New("password must be at least 8 characters")
	}
	return nil
}
```

- [ ] **Step 4: `UpdateUser` in `backend/handlers/admin.go`**

Sostituire i tre blocchi `if req.Username != nil {...}`, `if req.Email != nil {...}`, `if req.IsAdmin != nil {...}` con:

```go
	if req.Username != nil {
		u := strings.TrimSpace(*req.Username)
		if err := validateUsername(u); err != nil {
			jsonError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		target.Username = u
	}
	if req.Email != nil {
		e := strings.ToLower(strings.TrimSpace(*req.Email))
		if err := validateEmail(e); err != nil {
			jsonError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		target.Email = e
	}
	if req.IsAdmin != nil {
		if target.IsAdmin && !*req.IsAdmin {
			var admins int
			if err := h.db.Get(&admins, `SELECT COUNT(*) FROM users WHERE is_admin=1`); err != nil {
				jsonError(w, http.StatusInternalServerError, "database error")
				return
			}
			if admins <= 1 {
				jsonError(w, http.StatusConflict, "cannot remove admin rights from the last admin")
				return
			}
		}
		target.IsAdmin = *req.IsAdmin
	}
```

- [ ] **Step 5: Eseguire i test**

Run: `TEST`
Expected: tutti `ok`.

- [ ] **Step 6: Commit**

```bash
git add backend/handlers backend/server/sessions_test.go
git commit -m "fix(admin): protect the last admin; shared username/email validation"
```

---

## Verifica di fine fase

- [ ] `TEST` con `-race`: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test -race ./...` è tutto verde.
- [ ] `./reset.sh` → setup con token → login web → ricarica (la sessione resta) → logout → ricarica (si torna al login).
- [ ] App mobile (emulatore): login → logout → riavvio dell'app: deve chiedere di nuovo il login.
- [ ] README principale: documentare `SETUP_TOKEN` e il token stampato nel log al primo avvio.
