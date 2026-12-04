# Fase 1 — Fondamenta backend

> **Per chi esegue con agenti:** SUB-SKILL RICHIESTA: usare superpowers:subagent-driven-development (consigliato) o superpowers:executing-plans. Step con checkbox (`- [ ]`).

**Obiettivo:** rendere il backend testabile e chiudere le falle di configurazione e di trasporto: segreto JWT di default, spoofing dell'IP che aggira il rate limit, CORS a prefisso, cookie senza `Secure`, server senza timeout.

**Architettura:** il router esce da `main.go` e va in `backend/server/router.go` (`NewRouter(cfg, db)`). Un package `backend/internal/testenv` avvia un `httptest.Server` completo su un DB SQLite temporaneo. Le migrazioni diventano una lista versionata con `PRAGMA user_version`.

**Tech stack:** Go 1.25, chi v5, go-chi/cors, go-chi/httprate, sqlx, mattn/go-sqlite3.

**Comando di test** (vale per tutta la fase):

```bash
cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./... 2>&1 | grep -v -E 'sqlite3-binding|warning:|^\s*[0-9]+ \||\^~'
```

Il filtro `grep` serve solo a nascondere i warning C di `go-sqlite3`. Più avanti questo comando è indicato come `TEST`.

---

## Mappa dei file

| File | Azione | Responsabilità |
|------|--------|----------------|
| `backend/server/router.go` | Create | Costruzione del router: middleware globali, gruppi, rotte |
| `backend/main.go` | Modify | Solo bootstrap: config, DB, `http.Server`, shutdown |
| `backend/internal/testenv/testenv.go` | Create | Server di test, helper HTTP e sessioni |
| `backend/server/health_test.go` | Create | Smoke test e header di sicurezza |
| `backend/config/config.go` | Modify | Validazione, nuove variabili, CORS esatto, proxy fidati |
| `backend/config/config_test.go` | Create | Test di config e origin |
| `backend/database/migrations.go` | Modify | Migrazioni versionate |
| `backend/database/migrations_test.go` | Create | Test delle migrazioni |
| `backend/middleware/realip.go` | Create | IP reale solo da proxy fidati |
| `backend/middleware/realip_test.go` | Create | Test unitari di RealIP |
| `backend/server/ratelimit_test.go` | Create | Test d'integrazione: lo spoofing non aggira il limite |
| `backend/handlers/auth.go` | Modify | Helper del cookie (`Secure`, `Path`) |
| `backend/server/auth_cookie_test.go` | Create | Test degli attributi del cookie |
| `backend/utils/crypto.go` | Modify | `BcryptCost` diventa una variabile (test veloci) |
| `scripts/dev-env.sh` | Create | Genera e carica i segreti di sviluppo |
| `run.sh`, `reset.sh` | Modify | Usano `scripts/dev-env.sh` |

---

### Task 1.1: Estrarre il router e creare l'harness di test

**Files:**
- Create: `backend/server/router.go`
- Modify: `backend/main.go`
- Modify: `backend/config/config.go`
- Modify: `backend/utils/crypto.go:15-21`
- Create: `backend/internal/testenv/testenv.go`
- Test: `backend/server/health_test.go`

- [ ] **Step 1: Rendere configurabile il costo bcrypt** (con costo 12 ogni hash nei test costa ~250 ms)

In `backend/utils/crypto.go` sostituire:

```go
const bcryptCost = 12

// HashPassword returns a bcrypt hash of the password.
func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	return string(b), err
}
```

con:

```go
// BcryptCost is the bcrypt work factor. It is a variable only so tests can
// lower it; production code must never change it.
var BcryptCost = 12

// HashPassword returns a bcrypt hash of the password.
func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), BcryptCost)
	return string(b), err
}
```

- [ ] **Step 2: Aggiungere i limiti di rate alla config**

In `backend/config/config.go` aggiungere alla struct `Config`:

```go
	AuthRateLimitPerMin int // requests/minute per IP on public auth endpoints
	APIRateLimitPerMin  int // requests/minute per IP on authenticated endpoints
```

e in `Load()`:

```go
		AuthRateLimitPerMin:      getEnvInt("AUTH_RATE_LIMIT_PER_MIN", 20),
		APIRateLimitPerMin:       getEnvInt("API_RATE_LIMIT_PER_MIN", 200),
```

- [ ] **Step 3: Creare `backend/server/router.go`**

```go
package server

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/go-chi/httprate"
	"github.com/jmoiron/sqlx"

	"keepcrumb/backend/config"
	"keepcrumb/backend/handlers"
	"keepcrumb/backend/middleware"
)

// NewRouter builds the complete HTTP handler. It lives outside main so tests
// can exercise the real routes against a temporary database.
func NewRouter(cfg *config.Config, db *sqlx.DB) http.Handler {
	authHandler := handlers.NewAuthHandler(db, cfg)
	notesHandler := handlers.NewNotesHandler(db)
	setupHandler := handlers.NewSetupHandler(db, cfg)
	attachmentsHandler := handlers.NewAttachmentsHandler(db, cfg.AttachmentsDir)
	adminHandler := handlers.NewAdminHandler(db)
	tagsHandler := handlers.NewTagsHandler(db)

	r := chi.NewRouter()

	r.Use(chiMiddleware.RequestID)
	r.Use(chiMiddleware.RealIP)
	r.Use(chiMiddleware.Logger)
	r.Use(chiMiddleware.Recoverer)
	r.Use(chiMiddleware.Timeout(30 * time.Second))

	r.Use(cors.Handler(cors.Options{
		AllowOriginFunc:  cfg.IsOriginAllowed,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "Content-Disposition", "X-Client-Type"},
		ExposedHeaders:   []string{"Content-Disposition"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
			next.ServeHTTP(w, r)
		})
	})

	r.Group(func(r chi.Router) {
		r.Use(httprate.LimitByIP(cfg.AuthRateLimitPerMin, time.Minute))

		r.Get("/api/setup/status", setupHandler.Status)
		r.Post("/api/setup", setupHandler.Initialize)

		r.Post("/api/auth/register", authHandler.Register)
		r.Post("/api/auth/login", authHandler.Login)
		r.Post("/api/auth/refresh", authHandler.Refresh)
	})

	r.Group(func(r chi.Router) {
		r.Use(middleware.Auth(cfg.JWTSecret))
		r.Use(httprate.LimitByIP(cfg.APIRateLimitPerMin, time.Minute))

		r.Post("/api/auth/logout", authHandler.Logout)
		r.Get("/api/auth/me", authHandler.Me)
		r.Post("/api/auth/vault", authHandler.SetupVault)
		r.Patch("/api/auth/vault", authHandler.RotateVault)

		r.Get("/api/notes", notesHandler.List)
		r.Post("/api/notes", notesHandler.Create)
		r.Get("/api/notes/{id}", notesHandler.Get)
		r.Put("/api/notes/{id}", notesHandler.Update)
		r.Delete("/api/notes/{id}", notesHandler.Delete)
		r.Post("/api/notes/{id}/unlock", notesHandler.Unlock)

		r.Post("/api/notes/{id}/attachments", attachmentsHandler.Upload)
		r.Get("/api/notes/{id}/attachments", attachmentsHandler.List)
		r.Delete("/api/attachments/{id}", attachmentsHandler.Delete)
		r.Get("/api/attachments/{id}/content", attachmentsHandler.Serve)

		r.Get("/api/tags", tagsHandler.List)
		r.Post("/api/tags", tagsHandler.Create)
		r.Put("/api/tags/{id}", tagsHandler.Update)
		r.Delete("/api/tags/{id}", tagsHandler.Delete)

		r.Get("/api/admin/users", adminHandler.ListUsers)
		r.Post("/api/admin/users", adminHandler.CreateUser)
		r.Put("/api/admin/users/{id}", adminHandler.UpdateUser)
		r.Delete("/api/admin/users/{id}", adminHandler.DeleteUser)

		r.Get("/api/admin/settings", adminHandler.GetSettings)
		r.Put("/api/admin/settings/self-registration", adminHandler.UpdateSelfRegistration)
	})

	r.Get("/api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})

	return r
}
```

Per ora il contenuto è identico a quello di `main.go`: questo task sposta codice, non cambia comportamento. Unica differenza: i due limiti di rate letti dalla config.

- [ ] **Step 4: Ridurre `backend/main.go` al bootstrap**

```go
package main

import (
	"log"
	"net/http"

	"keepcrumb/backend/config"
	"keepcrumb/backend/database"
	"keepcrumb/backend/server"
)

func main() {
	cfg := config.Load()

	db, err := database.New(cfg.DatabasePath)
	if err != nil {
		log.Fatalf("failed to open database: %v", err)
	}
	defer db.Close()
	log.Println("database ready:", cfg.DatabasePath)

	addr := ":" + cfg.Port
	log.Printf("keepcrumb API listening on %s", addr)
	if err := http.ListenAndServe(addr, server.NewRouter(cfg, db)); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
```

- [ ] **Step 5: Creare `backend/internal/testenv/testenv.go`**

```go
// Package testenv starts a full keepcrumb API on a temporary SQLite database
// for integration tests.
package testenv

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"golang.org/x/crypto/bcrypt"

	"keepcrumb/backend/config"
	"keepcrumb/backend/database"
	"keepcrumb/backend/server"
	"keepcrumb/backend/utils"
)

type Env struct {
	T      *testing.T
	DB     *sqlx.DB
	Cfg    *config.Config
	Server *httptest.Server
}

// New starts a server. Optional mutators adjust the config before start.
func New(t *testing.T, mutators ...func(*config.Config)) *Env {
	t.Helper()
	utils.BcryptCost = bcrypt.MinCost

	dir := t.TempDir()
	cfg := &config.Config{
		Port:                "0",
		DatabasePath:        filepath.Join(dir, "test.db"),
		AttachmentsDir:      filepath.Join(dir, "attachments"),
		JWTSecret:           strings.Repeat("j", 48),
		AccessTokenTTL:      15,
		RefreshTokenTTL:     7,
		FrontendURL:         "http://localhost:5173",
		AuthRateLimitPerMin: 1000,
		APIRateLimitPerMin:  10000,
	}
	for _, m := range mutators {
		m(cfg)
	}

	db, err := database.New(cfg.DatabasePath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	srv := httptest.NewServer(server.NewRouter(cfg, db))
	t.Cleanup(srv.Close)

	return &Env{T: t, DB: db, Cfg: cfg, Server: srv}
}

// Opt customises a request.
type Opt func(*http.Request)

func WithToken(tok string) Opt {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+tok) }
}

func WithHeader(k, v string) Opt {
	return func(r *http.Request) { r.Header.Set(k, v) }
}

func WithCookie(c *http.Cookie) Opt {
	return func(r *http.Request) { r.AddCookie(c) }
}

// Do sends a request. A non-nil body is JSON-encoded.
func (e *Env) Do(method, path string, body any, opts ...Opt) *http.Response {
	e.T.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			e.T.Fatalf("marshal: %v", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, e.Server.URL+path, rdr)
	if err != nil {
		e.T.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, o := range opts {
		o(req)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.T.Fatalf("%s %s: %v", method, path, err)
	}
	e.T.Cleanup(func() { resp.Body.Close() })
	return resp
}

// ExpectStatus fails the test (printing the body) if the status differs.
func (e *Env) ExpectStatus(resp *http.Response, want int) {
	e.T.Helper()
	if resp.StatusCode != want {
		b, _ := io.ReadAll(resp.Body)
		e.T.Fatalf("%s %s: status %d, want %d; body=%s",
			resp.Request.Method, resp.Request.URL.Path, resp.StatusCode, want, b)
	}
}

// Decode reads a JSON response body into T.
func Decode[T any](t *testing.T, resp *http.Response) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return v
}

// Session is a logged-in user.
type Session struct {
	UserID        string
	AccessToken   string
	RefreshToken  string       // set only for capacitor logins
	RefreshCookie *http.Cookie // set for web logins
}

const DefaultPassword = "password123"

// SetupAdmin initialises the app and returns the admin session.
func (e *Env) SetupAdmin() Session {
	e.T.Helper()
	resp := e.Do("POST", "/api/setup", map[string]any{
		"username":                "admin",
		"email":                   "admin@example.com",
		"password":                DefaultPassword,
		"allow_self_registration": true,
	})
	e.ExpectStatus(resp, http.StatusCreated)
	return e.Login("admin", DefaultPassword)
}

// Login logs in; pass WithHeader("X-Client-Type","capacitor") for mobile mode.
func (e *Env) Login(user, pass string, opts ...Opt) Session {
	e.T.Helper()
	resp := e.Do("POST", "/api/auth/login",
		map[string]string{"username_or_email": user, "password": pass}, opts...)
	e.ExpectStatus(resp, http.StatusOK)
	body := Decode[struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		User         struct {
			ID string `json:"id"`
		} `json:"user"`
	}](e.T, resp)
	s := Session{UserID: body.User.ID, AccessToken: body.AccessToken, RefreshToken: body.RefreshToken}
	for _, c := range resp.Cookies() {
		if c.Name == "refresh_token" && c.Value != "" {
			s.RefreshCookie = c
		}
	}
	return s
}

// CreateUser creates a regular user via the admin API and logs them in.
func (e *Env) CreateUser(admin Session, username string) Session {
	e.T.Helper()
	resp := e.Do("POST", "/api/admin/users", map[string]any{
		"username": username,
		"email":    username + "@example.com",
		"password": DefaultPassword,
		"is_admin": false,
	}, WithToken(admin.AccessToken))
	e.ExpectStatus(resp, http.StatusCreated)
	return e.Login(username, DefaultPassword)
}
```

- [ ] **Step 6: Scrivere lo smoke test** `backend/server/health_test.go`

```go
package server_test

import (
	"net/http"
	"testing"

	"keepcrumb/backend/internal/testenv"
)

func TestHealth(t *testing.T) {
	env := testenv.New(t)
	resp := env.Do("GET", "/api/health", nil)
	env.ExpectStatus(resp, http.StatusOK)
}

func TestSetupAndLogin(t *testing.T) {
	env := testenv.New(t)
	admin := env.SetupAdmin()
	if admin.AccessToken == "" || admin.UserID == "" {
		t.Fatalf("empty session: %+v", admin)
	}
	resp := env.Do("GET", "/api/auth/me", nil, testenv.WithToken(admin.AccessToken))
	env.ExpectStatus(resp, http.StatusOK)
}
```

- [ ] **Step 7: Eseguire i test**

Run: `TEST`
Expected: `ok  keepcrumb/backend/server` (gli altri package: `no test files`).

- [ ] **Step 8: Verificare che il binario compili**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go build -o keepcrumb-backend . && echo BUILD_OK`
Expected: `BUILD_OK`

- [ ] **Step 9: Commit**

```bash
git add backend/server backend/internal backend/main.go backend/config/config.go backend/utils/crypto.go
git commit -m "refactor(backend): extract router into server package and add integration test harness"
```

---

### Task 1.2: Migrazioni versionate

Oggi lo schema è un unico blocco `CREATE ... IF NOT EXISTS`: le modifiche future (per esempio le colonne del vault v2) non arriverebbero mai ai DB esistenti.

**Files:**
- Modify: `backend/database/migrations.go`
- Test: `backend/database/migrations_test.go`

- [ ] **Step 1: Scrivere il test che fallisce**

```go
package database

import (
	"path/filepath"
	"testing"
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
```

Aggiungere `"github.com/jmoiron/sqlx"` agli import del file di test.

- [ ] **Step 2: Eseguire il test per vederlo fallire**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./database/ 2>&1 | tail -5`
Expected: FAIL in compilazione, `undefined: migrations`.

- [ ] **Step 3: Implementare le migrazioni versionate**

In `backend/database/migrations.go`:
- rinominare la costante `schema` in `schemaV1`, lasciando invariato il contenuto;
- sostituire la funzione `migrate` e il blocco import con:

```go
import (
	"fmt"

	"github.com/jmoiron/sqlx"
)

// migrations[i] brings the schema from version i to i+1. Append only:
// never edit or reorder an entry that has been released.
var migrations = []string{
	schemaV1, // v1: initial schema (idempotent, so legacy DBs at version 0 upgrade cleanly)
}

func migrate(db *sqlx.DB) error {
	var version int
	if err := db.Get(&version, `PRAGMA user_version`); err != nil {
		return fmt.Errorf("read user_version: %w", err)
	}
	for i := version; i < len(migrations); i++ {
		tx, err := db.Beginx()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		// PRAGMA user_version is transactional in SQLite.
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, i+1)); err != nil {
			tx.Rollback()
			return fmt.Errorf("set user_version %d: %w", i+1, err)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
```

- [ ] **Step 4: Eseguire i test**

Run: `TEST`
Expected: `ok` per `database` e `server`.

- [ ] **Step 5: Verificare sul DB di sviluppo esistente** (se `backend/keepcrumb.db` c'è)

Lavorare su una copia, così il DB originale non viene toccato:

```bash
cd backend
cp keepcrumb.db /tmp/mig-check.db
CGO_CFLAGS="-Wno-discarded-qualifiers" go build -o /tmp/mig-check-bin .
DB_PATH=/tmp/mig-check.db PORT=18080 /tmp/mig-check-bin & PID=$!
sleep 2; kill $PID
sqlite3 /tmp/mig-check.db 'PRAGMA user_version; SELECT COUNT(*) FROM notes;'
```

Expected: `1` seguito dal numero di note esistenti, senza errori. In questo task `JWT_SECRET` non è ancora obbligatorio; dopo il Task 1.3 va aggiunto `JWT_SECRET=$(openssl rand -base64 48)` all'avvio.

- [ ] **Step 6: Commit**

```bash
git add backend/database
git commit -m "feat(db): versioned migrations via PRAGMA user_version"
```

---

### Task 1.3: Segreto JWT obbligatorio e script di sviluppo

**Files:**
- Modify: `backend/config/config.go`
- Modify: `backend/main.go`
- Test: `backend/config/config_test.go`
- Create: `scripts/dev-env.sh`
- Modify: `run.sh`, `reset.sh`

- [ ] **Step 1: Scrivere il test che fallisce** `backend/config/config_test.go`

```go
package config

import (
	"strings"
	"testing"
)

func TestLoadRequiresStrongJWTSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected error when JWT_SECRET is empty")
	}
	t.Setenv("JWT_SECRET", "short")
	if _, err := Load(); err == nil {
		t.Fatal("expected error when JWT_SECRET is short")
	}
	t.Setenv("JWT_SECRET", strings.Repeat("s", 32))
	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.JWTSecret != strings.Repeat("s", 32) {
		t.Fatal("secret not loaded")
	}
}
```

- [ ] **Step 2: Eseguire il test per vederlo fallire**

Run: `cd backend && go test ./config/`
Expected: FAIL in compilazione: `Load()` restituisce un solo valore.

- [ ] **Step 3: Implementare**

In `backend/config/config.go`:
- rimuovere il campo `JWTRefreshSecret` e la sua riga in `Load()`;
- aggiungere `"errors"` agli import;
- sostituire l'inizio di `Load` con:

```go
const minSecretLen = 32

func Load() (*Config, error) {
	cfg := &Config{
		Port:                     getEnv("PORT", "8080"),
		DatabasePath:             getEnv("DB_PATH", "./keepcrumb.db"),
		AttachmentsDir:           getEnv("ATTACHMENTS_DIR", "./attachments"),
		JWTSecret:                os.Getenv("JWT_SECRET"),
		AccessTokenTTL:           getEnvInt("ACCESS_TOKEN_TTL_MINUTES", 15),
		RefreshTokenTTL:          getEnvInt("REFRESH_TOKEN_TTL_DAYS", 7),
		FrontendURL:              getEnv("FRONTEND_URL", "http://localhost:5173"),
		AdditionalAllowedOrigins: getEnv("ADDITIONAL_ALLOWED_ORIGINS", ""),
		AuthRateLimitPerMin:      getEnvInt("AUTH_RATE_LIMIT_PER_MIN", 20),
		APIRateLimitPerMin:       getEnvInt("API_RATE_LIMIT_PER_MIN", 200),
	}
	if len(cfg.JWTSecret) < minSecretLen {
		return nil, errors.New("JWT_SECRET must be set to at least 32 characters (generate one with: openssl rand -base64 48)")
	}
	return cfg, nil
}
```

In `backend/main.go` sostituire `cfg := config.Load()` con:

```go
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
```

e cambiare la riga successiva `db, err := database.New(...)` in `db, err = database.New(...)`, perché `err` adesso esiste già.

- [ ] **Step 4: Creare `scripts/dev-env.sh`**

```bash
#!/usr/bin/env bash
# Sourced by run.sh / reset.sh. Generates development secrets once into
# backend/.dev-secrets (git-ignored by the ".*" rule) and exports them.
# NEVER use this file in production.

_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SECRETS_FILE="$_ROOT/backend/.dev-secrets"

touch "$SECRETS_FILE"
chmod 600 "$SECRETS_FILE"

ensure_secret() {
    grep -q "^$1=" "$SECRETS_FILE" || echo "$1=$(openssl rand -base64 48 | tr -d '\n')" >> "$SECRETS_FILE"
}

ensure_secret JWT_SECRET

set -a
# shellcheck disable=SC1090
. "$SECRETS_FILE"
set +a

export COOKIE_SECURE="${COOKIE_SECURE:-false}"
```

`COOKIE_SECURE` viene introdotto nel Task 1.6. Esportarlo già qui non ha effetti finché il backend non lo legge.

- [ ] **Step 5: Usarlo negli script**

In `run.sh`, subito dopo la riga `ROOT="$(cd "$(dirname "$0")" && pwd)"`, aggiungere:

```bash
. "$ROOT/scripts/dev-env.sh"
```

In `reset.sh`, subito dopo la sua riga `ROOT=...`, aggiungere la stessa riga.

- [ ] **Step 6: Eseguire i test e verificare gli script**

Run: `TEST`
Expected: tutti `ok`.

Run: `bash -c '. scripts/dev-env.sh && echo ${#JWT_SECRET}'`
Expected: `64`. Il file `backend/.dev-secrets` esiste con permessi `-rw-------`, e `git status` **non** lo mostra.

- [ ] **Step 7: Commit**

```bash
chmod +x scripts/dev-env.sh
git add backend/config backend/main.go scripts/dev-env.sh run.sh reset.sh
git commit -m "fix(security): require JWT_SECRET; generate dev secrets locally"
```

---

### Task 1.4: IP reale solo da proxy fidati

`chiMiddleware.RealIP` si fida di `X-Forwarded-For`/`X-Real-IP` di qualunque client. `httprate.LimitByIP` usa `r.RemoteAddr` (verificato in `httprate@v0.15.0/httprate.go:44`), quindi chi falsifica l'header aggira il limite.

**Files:**
- Create: `backend/middleware/realip.go`
- Test: `backend/middleware/realip_test.go`
- Modify: `backend/config/config.go`
- Modify: `backend/server/router.go`
- Test: `backend/server/ratelimit_test.go`

- [ ] **Step 1: Scrivere il test unitario che fallisce** `backend/middleware/realip_test.go`

```go
package middleware

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func mustCIDRs(t *testing.T, cidrs ...string) []*net.IPNet {
	t.Helper()
	var out []*net.IPNet
	for _, c := range cidrs {
		_, n, err := net.ParseCIDR(c)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	return out
}

func TestRealIP(t *testing.T) {
	cases := []struct {
		name       string
		trusted    []string
		remoteAddr string
		xff        string
		xRealIP    string
		wantHost   string
	}{
		{"untrusted peer ignores XFF", nil, "203.0.113.5:1111", "1.2.3.4", "", "203.0.113.5"},
		{"untrusted peer ignores X-Real-IP", nil, "203.0.113.5:1111", "", "1.2.3.4", "203.0.113.5"},
		{"trusted proxy uses XFF", []string{"10.0.0.0/8"}, "10.0.0.2:1111", "1.2.3.4", "", "1.2.3.4"},
		{"skips trusted hops right-to-left", []string{"10.0.0.0/8"}, "10.0.0.2:1111", "6.6.6.6, 1.2.3.4, 10.0.0.3", "", "1.2.3.4"},
		{"trusted proxy falls back to X-Real-IP", []string{"10.0.0.0/8"}, "10.0.0.2:1111", "", "1.2.3.4", "1.2.3.4"},
		{"garbage XFF keeps peer", []string{"10.0.0.0/8"}, "10.0.0.2:1111", "not-an-ip", "", "10.0.0.2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got string
			h := RealIP(mustCIDRs(t, tc.trusted...))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got, _, _ = net.SplitHostPort(r.RemoteAddr)
			}))
			req := httptest.NewRequest("GET", "/", nil)
			req.RemoteAddr = tc.remoteAddr
			if tc.xff != "" {
				req.Header.Set("X-Forwarded-For", tc.xff)
			}
			if tc.xRealIP != "" {
				req.Header.Set("X-Real-IP", tc.xRealIP)
			}
			h.ServeHTTP(httptest.NewRecorder(), req)
			if got != tc.wantHost {
				t.Fatalf("got %q, want %q", got, tc.wantHost)
			}
		})
	}
}
```

- [ ] **Step 2: Eseguire per vederlo fallire**

Run: `cd backend && go test ./middleware/`
Expected: FAIL, `undefined: RealIP`.

- [ ] **Step 3: Implementare** `backend/middleware/realip.go`

```go
package middleware

import (
	"net"
	"net/http"
	"strings"
)

// RealIP rewrites r.RemoteAddr from X-Forwarded-For / X-Real-IP only when the
// direct peer is a trusted proxy. Requests from anyone else keep their socket
// address, so clients cannot spoof their IP to evade per-IP rate limiting.
func RealIP(trusted []*net.IPNet) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if peer := peerIP(r.RemoteAddr); peer != nil && inNets(trusted, peer) {
				if ip := clientIPFromHeaders(r, trusted); ip != "" {
					r.RemoteAddr = net.JoinHostPort(ip, "0")
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func peerIP(remoteAddr string) net.IP {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	return net.ParseIP(host)
}

func inNets(nets []*net.IPNet, ip net.IP) bool {
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// clientIPFromHeaders walks X-Forwarded-For right-to-left, skipping trusted
// proxies, and returns the first untrusted address. Any malformed entry
// aborts (returns "") so the peer address is kept.
func clientIPFromHeaders(r *http.Request, trusted []*net.IPNet) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			ip := net.ParseIP(strings.TrimSpace(parts[i]))
			if ip == nil {
				return ""
			}
			if !inNets(trusted, ip) {
				return ip.String()
			}
		}
		return ""
	}
	if ip := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); ip != nil {
		return ip.String()
	}
	return ""
}
```

- [ ] **Step 4: Eseguire il test unitario**

Run: `cd backend && go test ./middleware/`
Expected: `ok`.

- [ ] **Step 5: Aggiungere `TRUSTED_PROXIES` alla config**

In `backend/config/config.go`:
- aggiungere `"fmt"` e `"net"` agli import;
- aggiungere il campo `TrustedProxies []*net.IPNet` alla struct;
- in `Load()`, prima di `return cfg, nil`:

```go
	proxies, err := parseCIDRs(os.Getenv("TRUSTED_PROXIES"))
	if err != nil {
		return nil, err
	}
	cfg.TrustedProxies = proxies
```

- aggiungere in fondo al file:

```go
// parseCIDRs parses a comma-separated CIDR list; bare IPs get a /32 or /128.
func parseCIDRs(s string) ([]*net.IPNet, error) {
	var out []*net.IPNet
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !strings.Contains(part, "/") {
			if ip := net.ParseIP(part); ip != nil && ip.To4() != nil {
				part += "/32"
			} else {
				part += "/128"
			}
		}
		_, n, err := net.ParseCIDR(part)
		if err != nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES: invalid entry %q: %w", part, err)
		}
		out = append(out, n)
	}
	return out, nil
}
```

Aggiungere a `config_test.go`:

```go
func TestParseCIDRs(t *testing.T) {
	nets, err := parseCIDRs("127.0.0.1, 10.0.0.0/8 ,::1")
	if err != nil || len(nets) != 3 {
		t.Fatalf("nets=%v err=%v", nets, err)
	}
	if _, err := parseCIDRs("nope"); err == nil {
		t.Fatal("expected error")
	}
}
```

- [ ] **Step 6: Usare il nuovo middleware nel router**

In `backend/server/router.go`:
- sostituire `r.Use(chiMiddleware.RealIP)` con `r.Use(middleware.RealIP(cfg.TrustedProxies))`;
- spostare questa riga **prima** di `r.Use(chiMiddleware.RequestID)`, così anche il logger vede l'IP corretto.

- [ ] **Step 7: Scrivere il test d'integrazione** `backend/server/ratelimit_test.go`

```go
package server_test

import (
	"fmt"
	"net/http"
	"testing"

	"keepcrumb/backend/config"
	"keepcrumb/backend/internal/testenv"
)

func TestAuthRateLimitCannotBeBypassedWithSpoofedHeaders(t *testing.T) {
	env := testenv.New(t, func(c *config.Config) { c.AuthRateLimitPerMin = 3 })
	body := map[string]string{"username_or_email": "nobody", "password": "x"}
	for i := 0; i < 3; i++ {
		resp := env.Do("POST", "/api/auth/login", body,
			testenv.WithHeader("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i)))
		env.ExpectStatus(resp, http.StatusUnauthorized)
	}
	resp := env.Do("POST", "/api/auth/login", body,
		testenv.WithHeader("X-Forwarded-For", "198.51.100.99"))
	env.ExpectStatus(resp, http.StatusTooManyRequests)
}
```

- [ ] **Step 8: Eseguire tutti i test**

Run: `TEST`
Expected: tutti `ok`. Prima dello Step 6 il test d'integrazione avrebbe fallito con `status 401, want 429`.

- [ ] **Step 9: Commit**

```bash
git add backend/middleware backend/config backend/server
git commit -m "fix(security): honour X-Forwarded-For only from TRUSTED_PROXIES"
```

---

### Task 1.5: CORS con confronto esatto dell'origin

`strings.HasPrefix(origin, "http://localhost")` accetta `http://localhost.evil.com`, con `AllowCredentials: true`. In più qualsiasi porta di localhost è accettata anche in produzione.

**Files:**
- Modify: `backend/config/config.go` (`AllowedOrigins`, `IsOriginAllowed`)
- Test: `backend/config/config_test.go`

- [ ] **Step 1: Scrivere il test che fallisce**

Aggiungere a `backend/config/config_test.go`:

```go
func TestIsOriginAllowed(t *testing.T) {
	c := &Config{FrontendURL: "https://notes.example.com", AdditionalAllowedOrigins: "http://localhost:5174"}
	cases := map[string]bool{
		"https://notes.example.com":       true,
		"HTTPS://NOTES.EXAMPLE.COM":       true,
		"https://notes.example.com/":      true,
		"capacitor://localhost":           true,
		"http://localhost":                true,
		"https://localhost":               true,
		"http://localhost:5174":           true,
		"http://localhost:9999":           false,
		"http://localhost.evil.com":       false,
		"capacitor://localhost.evil.com":  false,
		"https://notes.example.com.evil":  false,
		"https://user@notes.example.com":  false,
		"https://notes.example.com/x":     false,
		"null":                            false,
		"":                                false,
	}
	for origin, want := range cases {
		if got := c.IsOriginAllowed(nil, origin); got != want {
			t.Errorf("IsOriginAllowed(%q)=%v, want %v", origin, got, want)
		}
	}
}
```

- [ ] **Step 2: Eseguire per vederlo fallire**

Run: `cd backend && go test ./config/ -run TestIsOriginAllowed`
Expected: FAIL su `http://localhost:9999`, `http://localhost.evil.com`, `capacitor://localhost.evil.com`, `https://localhost`.

- [ ] **Step 3: Implementare**

In `backend/config/config.go` aggiungere `"net/url"` agli import e sostituire `AllowedOrigins` e `IsOriginAllowed` con:

```go
// AllowedOrigins returns every CORS-allowed origin. Capacitor WebView origins
// are always included so the mobile app works out of the box:
// Android uses http(s)://localhost depending on androidScheme, iOS capacitor://localhost.
func (c *Config) AllowedOrigins() []string {
	origins := []string{c.FrontendURL, "http://localhost", "https://localhost", "capacitor://localhost"}
	for _, o := range strings.Split(c.AdditionalAllowedOrigins, ",") {
		if o = strings.TrimSpace(o); o != "" {
			origins = append(origins, o)
		}
	}
	return origins
}

// IsOriginAllowed is the AllowOriginFunc for the CORS middleware: exact
// scheme+host+port match against AllowedOrigins, nothing else.
func (c *Config) IsOriginAllowed(_ *http.Request, origin string) bool {
	o, ok := normalizeOrigin(origin)
	if !ok {
		return false
	}
	for _, a := range c.AllowedOrigins() {
		if n, ok := normalizeOrigin(a); ok && n == o {
			return true
		}
	}
	return false
}

// normalizeOrigin returns lowercase "scheme://host[:port]", rejecting values
// that carry userinfo, a path other than "/", a query or a fragment.
func normalizeOrigin(s string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", false
	}
	return strings.ToLower(u.Scheme + "://" + u.Host), true
}
```

- [ ] **Step 4: Eseguire tutti i test**

Run: `TEST`
Expected: tutti `ok`.

- [ ] **Step 5: Verificare che lo sviluppo web non dipenda da CORS**

Il dev server Vite fa da proxy per `/api` (`frontend/vite.config.ts`), quindi le richieste sono same-origin. Niente da cambiare. Per il dev server **mobile** su una porta diversa, usare `ADDITIONAL_ALLOWED_ORIGINS=http://localhost:<porta>`. La riga è già in `run.sh`: aggiornarla aggiungendo la porta reale del dev server mobile.

- [ ] **Step 6: Commit**

```bash
git add backend/config
git commit -m "fix(security): exact-match CORS origins instead of prefix match"
```

---

### Task 1.6: Cookie del refresh token con `Secure` e `Path` ristretto

**Files:**
- Modify: `backend/config/config.go`
- Modify: `backend/handlers/auth.go` (`Logout`, `issueRefreshTokenRaw`)
- Modify: `backend/internal/testenv/testenv.go`
- Test: `backend/server/auth_cookie_test.go`

- [ ] **Step 1: Scrivere il test che fallisce** `backend/server/auth_cookie_test.go`

```go
package server_test

import (
	"net/http"
	"testing"

	"keepcrumb/backend/internal/testenv"
)

func TestRefreshCookieAttributes(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	c := s.RefreshCookie
	if c == nil {
		t.Fatal("no refresh cookie")
	}
	if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/api/auth" {
		t.Fatalf("bad cookie attributes: %+v", c)
	}
}
```

- [ ] **Step 2: Eseguire per vederlo fallire**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./server/ -run TestRefreshCookieAttributes 2>&1 | tail -3`
Expected: FAIL `bad cookie attributes` (`Secure:false`, `Path:/`).

- [ ] **Step 3: Aggiungere `CookieSecure` alla config**

In `Config` aggiungere `CookieSecure bool`. In `Load()` aggiungere `CookieSecure: getEnvBool("COOKIE_SECURE", true),`. In fondo al file:

```go
func getEnvBool(key string, fallback bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return fallback
}
```

In `testenv.New`, dentro il letterale `cfg`, aggiungere `CookieSecure: true,`.

- [ ] **Step 4: Centralizzare il cookie in `backend/handlers/auth.go`**

Aggiungere in fondo al file:

```go
const (
	refreshCookieName = "refresh_token"
	refreshCookiePath = "/api/auth" // only sent to refresh/logout, never to note endpoints
)

func (h *AuthHandler) setRefreshCookie(w http.ResponseWriter, value string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    value,
		Path:     refreshCookiePath,
		Expires:  expires,
		HttpOnly: true,
		Secure:   h.cfg.CookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

// clearRefreshCookie expires the cookie on the current path and on "/", the
// path used before this change, so old browsers drop the legacy cookie too.
func (h *AuthHandler) clearRefreshCookie(w http.ResponseWriter) {
	for _, p := range []string{refreshCookiePath, "/"} {
		http.SetCookie(w, &http.Cookie{
			Name:     refreshCookieName,
			Value:    "",
			Path:     p,
			MaxAge:   -1,
			HttpOnly: true,
			Secure:   h.cfg.CookieSecure,
			SameSite: http.SameSiteStrictMode,
		})
	}
}
```

In `issueRefreshTokenRaw` sostituire l'intero blocco `http.SetCookie(w, &http.Cookie{ ... })` con:

```go
	h.setRefreshCookie(w, raw, expiresAt)
```

In `Logout` sostituire il blocco `http.SetCookie(w, &http.Cookie{ ... MaxAge: -1 ... })` con:

```go
	h.clearRefreshCookie(w)
```

- [ ] **Step 5: Eseguire tutti i test**

Run: `TEST`
Expected: tutti `ok`.

- [ ] **Step 6: Verifica manuale nel browser**

Run: `./restart.sh`. Aprire http://localhost:5173, fare login e ricaricare la pagina: la sessione deve restare attiva, perché il refresh avviene via cookie su `/api/auth/refresh`. DevTools → Application → Cookies: `refresh_token` con Path `/api/auth`.

- [ ] **Step 7: Commit**

```bash
git add backend/config backend/handlers/auth.go backend/internal backend/server
git commit -m "fix(security): Secure refresh cookie scoped to /api/auth"
```

---

### Task 1.7: Timeout HTTP, graceful shutdown, header di sicurezza

**Files:**
- Modify: `backend/main.go`
- Modify: `backend/server/router.go`
- Test: `backend/server/health_test.go`

- [ ] **Step 1: Scrivere il test che fallisce**

Aggiungere a `backend/server/health_test.go`:

```go
func TestSecurityHeaders(t *testing.T) {
	env := testenv.New(t)
	resp := env.Do("GET", "/api/health", nil)
	want := map[string]string{
		"X-Content-Type-Options":    "nosniff",
		"X-Frame-Options":           "DENY",
		"Referrer-Policy":           "no-referrer",
		"Content-Security-Policy":   "default-src 'none'; frame-ancestors 'none'",
		"Strict-Transport-Security": "max-age=31536000",
	}
	for k, v := range want {
		if got := resp.Header.Get(k); got != v {
			t.Errorf("%s=%q, want %q", k, got, v)
		}
	}
}
```

- [ ] **Step 2: Eseguire per vederlo fallire**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./server/ -run TestSecurityHeaders 2>&1 | tail -5`
Expected: FAIL su `Referrer-Policy`, `Content-Security-Policy`, `Strict-Transport-Security`.

- [ ] **Step 3: Implementare gli header**

In `backend/server/router.go` sostituire il middleware anonimo degli header con `r.Use(securityHeaders(cfg.CookieSecure))` e aggiungere in fondo al file:

```go
// securityHeaders sets headers suitable for a JSON API. HSTS is sent only when
// the deployment is HTTPS (signalled by CookieSecure); browsers ignore it on HTTP.
func securityHeaders(hsts bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Referrer-Policy", "no-referrer")
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			if hsts {
				h.Set("Strict-Transport-Security", "max-age=31536000")
			}
			next.ServeHTTP(w, r)
		})
	}
}
```

- [ ] **Step 4: `http.Server` con timeout e graceful shutdown**

Sostituire l'intero `backend/main.go` con:

```go
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"keepcrumb/backend/config"
	"keepcrumb/backend/database"
	"keepcrumb/backend/server"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	db, err := database.New(cfg.DatabasePath)
	if err != nil {
		log.Fatalf("failed to open database: %v", err)
	}
	defer db.Close()
	log.Println("database ready:", cfg.DatabasePath)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           server.NewRouter(cfg, db),
		ReadHeaderTimeout: 10 * time.Second, // slowloris
		ReadTimeout:       5 * time.Minute,  // large uploads on slow links
		WriteTimeout:      5 * time.Minute,  // large downloads
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    1 << 20,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Printf("keepcrumb API listening on %s", srv.Addr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	case <-ctx.Done():
		log.Println("shutting down...")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
}
```

- [ ] **Step 5: Eseguire i test e la build**

Run: `TEST`
Expected: tutti `ok`.

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go build -o keepcrumb-backend . && echo BUILD_OK`
Expected: `BUILD_OK`

- [ ] **Step 6: Verificare lo shutdown**

Run: `./restart.sh && sleep 2 && pkill -INT -f keepcrumb-backend && sleep 1 && tail -3 /tmp/keepcrumb-backend.log`
Expected: l'ultima riga del log è `shutting down...`, senza panic.

- [ ] **Step 7: Commit**

```bash
git add backend/main.go backend/server
git commit -m "feat(backend): server timeouts, graceful shutdown, stricter API security headers"
```

---

## Verifica di fine fase

- [ ] `TEST`: tutto verde.
- [ ] `./restart.sh`: login, creazione di una nota, ricarica della pagina (la sessione resta attiva), logout.
- [ ] Senza `JWT_SECRET`, `./backend/keepcrumb-backend` esce con `config: JWT_SECRET must be set...`.
- [ ] Aggiornare il README principale, sezione deploy: nuove variabili `JWT_SECRET`, `TRUSTED_PROXIES`, `COOKIE_SECURE`, `*_RATE_LIMIT_PER_MIN`; `JWT_REFRESH_SECRET` rimossa.
