# Fase 3 — Vault v2 (envelope encryption)

> **Per chi esegue con agenti:** SUB-SKILL RICHIESTA: usare superpowers:subagent-driven-development (consigliato) o superpowers:executing-plans. Step con checkbox (`- [ ]`).

**Obiettivo:** riprogettare il vault delle note segrete per eliminare tre problemi.
- **Perdita di dati:** `POST /api/auth/vault` rigenera il salt e rende illeggibili le note esistenti.
- **Note inaccessibili:** PIN e password cifrano con chiavi diverse, quindi una nota creata col PIN non si apre con la password.
- **Brute force:** un PIN di 4 cifre si forza online (nessun blocco) e offline (con hash bcrypt e salt nel DB).

**Architettura:** nuovo package `backend/vault`.
- Una DEK casuale per utente cifra i body delle note.
- La DEK è salvata cifrata (AES-256-GCM) una volta per ogni credenziale configurata, con KEK = `HMAC-SHA256(VAULT_PEPPER, Argon2id(credenziale, salt))`.
- La credenziale si verifica sbloccando la DEK; gli hash bcrypt del vault spariscono.
- Un mutex per utente e un contatore in DB applicano il blocco esponenziale.
- Un semaforo limita le esecuzioni di Argon2id in parallelo.
- I vault esistenti (v1) si convertono con un endpoint di migrazione che richiede tutte le credenziali legacy.

**Tech stack:** Go, `golang.org/x/crypto/argon2`, `crypto/aes`, `crypto/hmac`, sqlx/SQLite, Svelte.

**Prerequisiti:** Fasi 1 e 2 completate (`testenv`, migrazioni versionate).

**Comando di test (`TEST`):**

```bash
cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./... 2>&1 | grep -v -E 'sqlite3-binding|warning:|^\s*[0-9]+ \||\^~'
```

---

## Modello dati dopo la fase

**`users`**

| Colonna | Stato | Note |
|---------|-------|------|
| `vault_pin_salt`, `vault_pin_dek` | nuove | Salt (base64) e DEK cifrata con la KEK del PIN (base64 di nonce‖ciphertext) |
| `vault_pass_salt`, `vault_pass_dek` | nuove | Come sopra, per la password |
| `vault_failed_attempts` | nuova | Tentativi falliti consecutivi |
| `vault_locked_until` | nuova | RFC3339 UTC, NULL se non bloccato |
| `vault_salt`, `vault_pin_hash`, `vault_pass_hash` | legacy | Valorizzate solo nei vault v1 non ancora migrati; dopo la migrazione sono NULL |

**`notes`**

| Colonna | Stato | Note |
|---------|-------|------|
| `enc_version` | nuova | `1` = legacy (chiave derivata dalla credenziale); `2` = cifrata con la DEK |

**Stati di un utente:**

| Stato | Condizione | Endpoint utilizzabili |
|-------|-----------|-----------------------|
| nessun vault | tutte le colonne vault NULL | `POST /api/auth/vault` |
| legacy | `vault_salt` non NULL e nessuna `*_dek` | `POST /api/auth/vault/migrate` (operazioni sulle note segrete → 409) |
| v2 | almeno una `*_dek` non NULL | `PATCH /api/auth/vault`, note segrete |

**Errori HTTP del vault**

| Errore | Status | Messaggio |
|--------|--------|-----------|
| Credenziale errata | **403** (non 401: il client riproverebbe dopo il refresh, contando due tentativi) | `invalid vault credential` |
| Bloccato | **423** + `Retry-After` | `vault temporarily locked after too many failed attempts` |
| Serve la migrazione | 409 | `vault upgrade required: open Settings to upgrade it` |
| Già configurato | 409 | `vault already configured` |
| Non configurato | 422 | `vault not configured` |
| Note illeggibili durante la migrazione | 422 + `unreadable_notes` | vedi Task 3.6 |

---

## Mappa dei file

| File | Azione | Responsabilità |
|------|--------|----------------|
| `backend/config/config.go` | Modify | `VAULT_PEPPER` obbligatorio |
| `scripts/dev-env.sh` | Modify | Genera `VAULT_PEPPER` in sviluppo |
| `backend/database/migrations.go` | Modify | Migrazione v2 |
| `backend/models/user.go` | Modify | Nuovi campi e flag pubblici |
| `backend/models/note.go` | Modify | `EncVersion` |
| `backend/vault/crypto.go` | Create | Keyring (KEK), Seal/Open, generazione di salt e DEK |
| `backend/vault/crypto_test.go` | Create | |
| `backend/vault/service.go` | Create | Setup, Unlock, SetCredential, blocco |
| `backend/vault/service_test.go` | Create | |
| `backend/vault/migrate.go` | Create | Migrazione v1 → v2 |
| `backend/vault/migrate_test.go` | Create | |
| `backend/vault/helpers_test.go` | Create | Keyring e DB economici per i test |
| `backend/handlers/vault_errors.go` | Create | Mappatura errore → HTTP |
| `backend/handlers/auth.go` | Modify | Endpoint del vault |
| `backend/handlers/notes.go` | Modify | Uso della DEK |
| `backend/server/router.go` | Modify | Wiring e nuova rotta |
| `backend/internal/testenv/testenv.go` | Modify | Pepper |
| `backend/server/vault_test.go` | Create | Test d'integrazione |
| `frontend/src/lib/api/client.ts`, `frontend/src/routes/settings/+page.svelte` | Modify | Nuova API e UI di migrazione |
| `mobile/src/lib/api/client.ts`, `mobile/src/routes/SettingsRoute.svelte` | Modify | Idem |
| `README.md` | Modify | Pepper, backup, limiti |

---

### Task 3.1: Configurare `VAULT_PEPPER`

**Files:**
- Modify: `backend/config/config.go`
- Test: `backend/config/config_test.go`
- Modify: `backend/internal/testenv/testenv.go`
- Modify: `scripts/dev-env.sh`

- [ ] **Step 1: Scrivere il test che fallisce**

Aggiungere a `backend/config/config_test.go`:

```go
func TestLoadRequiresVaultPepper(t *testing.T) {
	t.Setenv("JWT_SECRET", strings.Repeat("s", 32))
	t.Setenv("VAULT_PEPPER", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected error when VAULT_PEPPER is empty")
	}
	t.Setenv("VAULT_PEPPER", strings.Repeat("p", 32))
	cfg, err := Load()
	if err != nil || cfg.VaultPepper != strings.Repeat("p", 32) {
		t.Fatalf("cfg=%v err=%v", cfg, err)
	}
}
```

In `TestLoadRequiresStrongJWTSecret`, aggiungere `t.Setenv("VAULT_PEPPER", strings.Repeat("p", 32))` come prima riga, così quel test resta focalizzato su `JWT_SECRET`.

- [ ] **Step 2: Eseguire per vederlo fallire**

Run: `cd backend && go test ./config/`
Expected: FAIL in compilazione: `cfg.VaultPepper undefined`.

- [ ] **Step 3: Implementare**

In `Config` aggiungere:

```go
	// VaultPepper is mixed into every vault key. It must never be stored in
	// the database. Losing it makes every secret note unrecoverable.
	VaultPepper string
```

In `Load()`, dentro il letterale: `VaultPepper: os.Getenv("VAULT_PEPPER"),`. Dopo il controllo su `JWT_SECRET`:

```go
	if len(cfg.VaultPepper) < minSecretLen {
		return nil, errors.New("VAULT_PEPPER must be set to at least 32 characters (generate one with: openssl rand -base64 48). Back it up: losing it makes secret notes unrecoverable")
	}
```

In `backend/internal/testenv/testenv.go`, letterale `cfg`: aggiungere `VaultPepper: strings.Repeat("v", 48),`.

In `scripts/dev-env.sh`, sotto `ensure_secret JWT_SECRET`, aggiungere:

```bash
ensure_secret VAULT_PEPPER
```

- [ ] **Step 4: Eseguire i test**

Run: `TEST`
Expected: tutti `ok`.

- [ ] **Step 5: Commit**

```bash
git add backend/config backend/internal scripts/dev-env.sh
git commit -m "feat(config): require VAULT_PEPPER"
```

---

### Task 3.2: Migrazione dello schema e modelli

**Files:**
- Modify: `backend/database/migrations.go`
- Modify: `backend/models/user.go`
- Modify: `backend/models/note.go`
- Modify: `backend/handlers/notes.go` (le due SELECT con `attachment_count`)
- Test: `backend/database/migrations_test.go`, `backend/server/vault_test.go`

- [ ] **Step 1: Scrivere i test che falliscono**

Aggiungere a `backend/database/migrations_test.go`:

```go
func TestMigrationV2AddsVaultColumns(t *testing.T) {
	db, err := New(filepath.Join(t.TempDir(), "v2.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		`SELECT vault_pin_salt, vault_pin_dek, vault_pass_salt, vault_pass_dek, vault_failed_attempts, vault_locked_until FROM users LIMIT 0`,
		`SELECT enc_version FROM notes LIMIT 0`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}
```

Creare `backend/server/vault_test.go`:

```go
package server_test

import (
	"net/http"
	"testing"

	"keepcrumb/backend/internal/testenv"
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
```

- [ ] **Step 2: Eseguire per vederli fallire**

Run: `TEST`
Expected: FAIL `no such column: vault_pin_salt`.

- [ ] **Step 3: Migrazione v2**

In `backend/database/migrations.go` aggiungere la costante e l'elemento della lista:

```go
const schemaV2 = `
ALTER TABLE users ADD COLUMN vault_pin_salt TEXT;
ALTER TABLE users ADD COLUMN vault_pin_dek TEXT;
ALTER TABLE users ADD COLUMN vault_pass_salt TEXT;
ALTER TABLE users ADD COLUMN vault_pass_dek TEXT;
ALTER TABLE users ADD COLUMN vault_failed_attempts INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN vault_locked_until TEXT;
ALTER TABLE notes ADD COLUMN enc_version INTEGER NOT NULL DEFAULT 1;
`
```

```go
var migrations = []string{
	schemaV1, // v1: initial schema
	schemaV2, // v2: vault envelope encryption
}
```

- [ ] **Step 4: Modello `User`**

In `backend/models/user.go`, alla struct `User` aggiungere, dopo `VaultSalt`. **Obbligatorio:** il codice usa `SELECT * FROM users` e sqlx fallisce se una colonna non ha un campo corrispondente.

```go
	VaultPinSalt        *string `db:"vault_pin_salt"        json:"-"`
	VaultPinDEK         *string `db:"vault_pin_dek"         json:"-"`
	VaultPassSalt       *string `db:"vault_pass_salt"       json:"-"`
	VaultPassDEK        *string `db:"vault_pass_dek"        json:"-"`
	VaultFailedAttempts int     `db:"vault_failed_attempts" json:"-"`
	VaultLockedUntil    *string `db:"vault_locked_until"    json:"-"`
```

Sostituire `UserPublic` e `Public()` con:

```go
type UserPublic struct {
	ID                  string    `json:"id"`
	Username            string    `json:"username"`
	Email               string    `json:"email"`
	IsAdmin             bool      `json:"is_admin"`
	HasVault            bool      `json:"has_vault"`
	VaultHasPIN         bool      `json:"vault_has_pin"`
	VaultHasPassword    bool      `json:"vault_has_password"`
	VaultNeedsMigration bool      `json:"vault_needs_migration"`
	CreatedAt           time.Time `json:"created_at"`
}

func (u *User) Public() UserPublic {
	v2 := u.VaultPinDEK != nil || u.VaultPassDEK != nil
	legacy := !v2 && u.VaultSalt != nil
	return UserPublic{
		ID:                  u.ID,
		Username:            u.Username,
		Email:               u.Email,
		IsAdmin:             u.IsAdmin,
		HasVault:            v2 || legacy,
		VaultHasPIN:         u.VaultPinDEK != nil || (legacy && u.VaultPinHash != nil),
		VaultHasPassword:    u.VaultPassDEK != nil || (legacy && u.VaultPassHash != nil),
		VaultNeedsMigration: legacy,
		CreatedAt:           u.CreatedAt,
	}
}
```

- [ ] **Step 5: Modello `Note`**

In `backend/models/note.go`, struct `Note`, aggiungere dopo `BodyNonce`:

```go
	EncVersion      int       `db:"enc_version"     json:"-"`
```

In `backend/handlers/notes.go`, nelle **due** query che iniziano con `SELECT n.id, n.user_id, n.title, n.body, n.is_secret, n.body_nonce,` (in `List` e in `getNote`), aggiungere `n.enc_version,` subito dopo `n.body_nonce,`.

- [ ] **Step 6: Eseguire i test**

Run: `TEST`
Expected: tutti `ok`.

- [ ] **Step 7: Commit**

```bash
git add backend/database backend/models backend/handlers/notes.go backend/server/vault_test.go
git commit -m "feat(db): schema v2 for vault envelope encryption"
```

---

### Task 3.3: Primitive crittografiche (`vault/crypto.go`)

**Files:**
- Create: `backend/vault/crypto.go`
- Create: `backend/vault/helpers_test.go`
- Test: `backend/vault/crypto_test.go`

- [ ] **Step 1: Helper dei test** `backend/vault/helpers_test.go`

```go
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
```

- [ ] **Step 2: Scrivere i test che falliscono** `backend/vault/crypto_test.go`

```go
package vault

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestSealOpenRoundTrip(t *testing.T) {
	key, _ := NewDEK()
	sealed, err := Seal(key, []byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Open(key, sealed)
	if err != nil || string(got) != "hello" {
		t.Fatalf("got %q err %v", got, err)
	}
	other, _ := NewDEK()
	if _, err := Open(other, sealed); err != ErrDecrypt {
		t.Fatalf("wrong key: err=%v, want ErrDecrypt", err)
	}
	if _, err := Open(key, "!!notbase64"); err != ErrDecrypt {
		t.Fatalf("garbage: err=%v, want ErrDecrypt", err)
	}
}

func TestKEKDependsOnPepperCredentialAndSalt(t *testing.T) {
	ctx := context.Background()
	salt, _ := NewSalt()
	a := testKeyring(strings.Repeat("a", 32))
	b := testKeyring(strings.Repeat("b", 32))

	k1, _ := a.KEK(ctx, "1234", salt)
	k2, _ := a.KEK(ctx, "1234", salt)
	if !bytes.Equal(k1, k2) || len(k1) != 32 {
		t.Fatal("KEK must be deterministic and 32 bytes")
	}
	k3, _ := b.KEK(ctx, "1234", salt)
	k4, _ := a.KEK(ctx, "1235", salt)
	salt2, _ := NewSalt()
	k5, _ := a.KEK(ctx, "1234", salt2)
	for _, k := range [][]byte{k3, k4, k5} {
		if bytes.Equal(k1, k) {
			t.Fatal("KEK collision across pepper/credential/salt")
		}
	}
}

func TestKEKRespectsContextWhenSaturated(t *testing.T) {
	k := testKeyring(strings.Repeat("a", 32))
	k.sem = make(chan struct{}, 1)
	k.sem <- struct{}{} // saturate
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := k.KEK(ctx, "x", []byte("salt")); err == nil {
		t.Fatal("expected context error while semaphore is full")
	}
}
```

- [ ] **Step 3: Eseguire per vederli fallire**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./vault/ 2>&1 | grep -E 'undefined|ok|FAIL' | head`
Expected: errori di compilazione `undefined: NewDEK`, `Seal`, `NewService`, …

- [ ] **Step 4: Implementare** `backend/vault/crypto.go`

```go
// Package vault implements envelope encryption for secret notes: a random
// data-encryption key (DEK) per user encrypts note bodies; the DEK is stored
// wrapped by one key-encryption key (KEK) per configured credential.
package vault

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"

	"golang.org/x/crypto/argon2"
)

const keyLen = 32

// ErrDecrypt is returned for any authentication or decoding failure.
var ErrDecrypt = errors.New("vault: decryption failed")

// Keyring derives KEKs from credentials.
// KEK = HMAC-SHA256(pepper, Argon2id(credential, salt)).
// The pepper lives only in the server environment, so a stolen database
// alone is not enough to brute-force short PINs offline.
type Keyring struct {
	pepper  []byte
	sem     chan struct{}
	time    uint32
	memKiB  uint32
	threads uint8
}

// NewKeyring returns a Keyring that runs at most maxConcurrent Argon2id
// derivations at once (each needs 64 MiB of RAM).
func NewKeyring(pepper []byte, maxConcurrent int) *Keyring {
	if maxConcurrent < 1 {
		maxConcurrent = 1
	}
	return &Keyring{
		pepper:  pepper,
		sem:     make(chan struct{}, maxConcurrent),
		time:    2,
		memKiB:  64 * 1024,
		threads: 4,
	}
}

// KEK derives the key-encryption key for one credential.
func (k *Keyring) KEK(ctx context.Context, credential string, salt []byte) ([]byte, error) {
	select {
	case k.sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-k.sem }()

	stretched := argon2.IDKey([]byte(credential), salt, k.time, k.memKiB, k.threads, keyLen)
	mac := hmac.New(sha256.New, k.pepper)
	mac.Write(stretched)
	return mac.Sum(nil), nil
}

func randomBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	_, err := io.ReadFull(rand.Reader, b)
	return b, err
}

// NewSalt returns a random 16-byte salt.
func NewSalt() ([]byte, error) { return randomBytes(16) }

// NewDEK returns a random 32-byte data-encryption key.
func NewDEK() ([]byte, error) { return randomBytes(keyLen) }

// Seal encrypts plaintext with AES-256-GCM; output is base64(nonce||ciphertext).
func Seal(key, plaintext []byte) (string, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	nonce, err := randomBytes(gcm.NonceSize())
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, plaintext, nil)), nil
}

// Open reverses Seal.
func Open(key []byte, sealed string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return nil, ErrDecrypt
	}
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	ns := gcm.NonceSize()
	if len(raw) < ns {
		return nil, ErrDecrypt
	}
	pt, err := gcm.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return nil, ErrDecrypt
	}
	return pt, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
```

- [ ] **Step 5: Stub temporaneo per compilare `helpers_test.go`**

`helpers_test.go` usa `NewService`, che arriva nel Task 3.4. Per eseguire subito i test crittografici, creare `backend/vault/service.go` con il minimo indispensabile:

```go
package vault

import "github.com/jmoiron/sqlx"

type Service struct {
	db *sqlx.DB
	kr *Keyring
}

func NewService(db *sqlx.DB, kr *Keyring) *Service { return &Service{db: db, kr: kr} }
```

Il Task 3.4 lo sostituisce per intero.

- [ ] **Step 6: Eseguire i test**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./vault/ 2>&1 | grep -E '^(ok|FAIL|---)'`
Expected: `ok  keepcrumb/backend/vault`.

- [ ] **Step 7: Commit**

```bash
git add backend/vault
git commit -m "feat(vault): KEK derivation with server pepper, AES-GCM seal/open"
```

---

### Task 3.4: Servizio vault: setup, sblocco, credenziali, blocco

**Files:**
- Modify (sostituzione completa): `backend/vault/service.go`
- Test: `backend/vault/service_test.go`

- [ ] **Step 1: Scrivere i test che falliscono** `backend/vault/service_test.go`

```go
package vault

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

var ctx = context.Background()

func TestSetupAndUnlock(t *testing.T) {
	s, _ := newTestService(t)
	if _, err := s.Unlock(ctx, "u1", "1234"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("before setup: %v", err)
	}
	if err := s.Setup(ctx, "u1", PIN, "1234"); err != nil {
		t.Fatal(err)
	}
	dek, err := s.Unlock(ctx, "u1", "1234")
	if err != nil || len(dek) != 32 {
		t.Fatalf("unlock: len=%d err=%v", len(dek), err)
	}
	if _, err := s.Unlock(ctx, "u1", "9999"); !errors.Is(err, ErrInvalidCredential) {
		t.Fatalf("wrong pin: %v", err)
	}
}

func TestSetupTwiceIsRejected(t *testing.T) {
	s, _ := newTestService(t)
	if err := s.Setup(ctx, "u1", PIN, "1234"); err != nil {
		t.Fatal(err)
	}
	if err := s.Setup(ctx, "u1", Password, "another-secret"); !errors.Is(err, ErrAlreadyConfigured) {
		t.Fatalf("second setup: %v", err)
	}
}

func TestPinAndPasswordUnlockTheSameDEK(t *testing.T) {
	s, _ := newTestService(t)
	if err := s.Setup(ctx, "u1", PIN, "1234"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCredential(ctx, "u1", "1234", Password, "long-secret"); err != nil {
		t.Fatal(err)
	}
	a, err1 := s.Unlock(ctx, "u1", "1234")
	b, err2 := s.Unlock(ctx, "u1", "long-secret")
	if err1 != nil || err2 != nil || !bytes.Equal(a, b) {
		t.Fatalf("err1=%v err2=%v equal=%v", err1, err2, bytes.Equal(a, b))
	}
	// Replacing the PIN keeps the same DEK; the old PIN stops working.
	if err := s.SetCredential(ctx, "u1", "long-secret", PIN, "5678"); err != nil {
		t.Fatal(err)
	}
	c, err := s.Unlock(ctx, "u1", "5678")
	if err != nil || !bytes.Equal(a, c) {
		t.Fatalf("new pin: err=%v", err)
	}
	if _, err := s.Unlock(ctx, "u1", "1234"); !errors.Is(err, ErrInvalidCredential) {
		t.Fatalf("old pin still works: %v", err)
	}
}

func TestSetCredentialRequiresValidCurrent(t *testing.T) {
	s, _ := newTestService(t)
	s.Setup(ctx, "u1", PIN, "1234")
	if err := s.SetCredential(ctx, "u1", "0000", Password, "long-secret"); !errors.Is(err, ErrInvalidCredential) {
		t.Fatalf("got %v", err)
	}
}

func TestLockoutAfterFiveFailures(t *testing.T) {
	s, db := newTestService(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	s.Setup(ctx, "u1", PIN, "1234")

	for i := 1; i <= 4; i++ {
		if _, err := s.Unlock(ctx, "u1", "0000"); !errors.Is(err, ErrInvalidCredential) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	var locked *LockedError
	if _, err := s.Unlock(ctx, "u1", "0000"); !errors.As(err, &locked) {
		t.Fatalf("attempt 5: %v, want LockedError", err)
	}
	if !locked.Until.Equal(now.Add(time.Minute)) {
		t.Fatalf("until=%v, want +1m", locked.Until)
	}
	// Correct PIN is refused while locked.
	if _, err := s.Unlock(ctx, "u1", "1234"); !errors.As(err, &locked) {
		t.Fatalf("correct pin while locked: %v", err)
	}
	// After the lock expires the correct PIN works and resets the counter.
	now = now.Add(61 * time.Second)
	if _, err := s.Unlock(ctx, "u1", "1234"); err != nil {
		t.Fatalf("after lock: %v", err)
	}
	var attempts int
	db.Get(&attempts, `SELECT vault_failed_attempts FROM users WHERE id='u1'`)
	if attempts != 0 {
		t.Fatalf("attempts=%d, want 0", attempts)
	}
}

func TestLockoutDoubles(t *testing.T) {
	s, _ := newTestService(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	s.Setup(ctx, "u1", PIN, "1234")
	for i := 0; i < 5; i++ {
		s.Unlock(ctx, "u1", "0000")
	}
	now = now.Add(2 * time.Minute)
	var locked *LockedError
	if _, err := s.Unlock(ctx, "u1", "0000"); !errors.As(err, &locked) || !locked.Until.Equal(now.Add(2*time.Minute)) {
		t.Fatalf("6th failure: %v", err)
	}
}

func TestConcurrentGuessesCannotBypassLockout(t *testing.T) {
	s, db := newTestService(t)
	s.Setup(ctx, "u1", PIN, "1234")
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); s.Unlock(ctx, "u1", "0000") }()
	}
	wg.Wait()
	var attempts int
	db.Get(&attempts, `SELECT vault_failed_attempts FROM users WHERE id='u1'`)
	if attempts != 5 {
		t.Fatalf("attempts=%d, want exactly 5 (the rest must hit the lock)", attempts)
	}
}

func TestValidateCredential(t *testing.T) {
	ok := []struct {
		t CredType
		c string
	}{{PIN, "1234"}, {PIN, "12345678"}, {Password, "abcdef"}}
	bad := []struct {
		t CredType
		c string
	}{{PIN, "123"}, {PIN, "123456789"}, {PIN, "12a4"}, {Password, "abc"}, {"other", "123456"}}
	for _, c := range ok {
		if err := ValidateCredential(c.t, c.c); err != nil {
			t.Errorf("%v %q: %v", c.t, c.c, err)
		}
	}
	for _, c := range bad {
		if err := ValidateCredential(c.t, c.c); err == nil {
			t.Errorf("%v %q: expected error", c.t, c.c)
		}
	}
}
```

- [ ] **Step 2: Eseguire per vederli fallire**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./vault/ 2>&1 | grep -E 'undefined' | head -3`
Expected: `undefined: ErrNotConfigured` (e simili).

- [ ] **Step 3: Implementare** `backend/vault/service.go` (sostituisce lo stub)

```go
package vault

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"
)

type CredType string

const (
	PIN      CredType = "pin"
	Password CredType = "password"
)

var (
	ErrNotConfigured     = errors.New("vault not configured")
	ErrAlreadyConfigured = errors.New("vault already configured")
	ErrNeedsMigration    = errors.New("vault needs migration")
	ErrNotLegacy         = errors.New("vault does not need migration")
	ErrInvalidCredential = errors.New("invalid vault credential")
	ErrUndecryptable     = errors.New("some secret notes cannot be decrypted with the supplied credentials")
)

// LockedError is returned while the vault is locked after repeated failures.
type LockedError struct{ Until time.Time }

func (e *LockedError) Error() string {
	return "vault locked until " + e.Until.UTC().Format(time.RFC3339)
}

const (
	freeAttempts = 5              // failures allowed before the first lock
	maxLock      = 24 * time.Hour // cap of the exponential lock
)

// ValidateCredential enforces the format of a credential of type t.
func ValidateCredential(t CredType, c string) error {
	switch t {
	case PIN:
		if len(c) < 4 || len(c) > 8 {
			return errors.New("PIN must be 4-8 digits")
		}
		for _, r := range c {
			if r < '0' || r > '9' {
				return errors.New("PIN must be numeric")
			}
		}
	case Password:
		if len(c) < 6 {
			return errors.New("vault password must be at least 6 characters")
		}
	default:
		return errors.New("type must be 'pin' or 'password'")
	}
	return nil
}

// Service manages per-user vaults.
type Service struct {
	db  *sqlx.DB
	kr  *Keyring
	now func() time.Time

	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

func NewService(db *sqlx.DB, kr *Keyring) *Service {
	return &Service{db: db, kr: kr, now: time.Now, locks: map[string]*sync.Mutex{}}
}

// lockUser serialises vault operations per user, so parallel guesses all
// see the failure counter written by the previous one.
func (s *Service) lockUser(userID string) (unlock func()) {
	s.mu.Lock()
	m, ok := s.locks[userID]
	if !ok {
		m = &sync.Mutex{}
		s.locks[userID] = m
	}
	s.mu.Unlock()
	m.Lock()
	return m.Unlock
}

type state struct {
	PinSalt        *string `db:"vault_pin_salt"`
	PinDEK         *string `db:"vault_pin_dek"`
	PassSalt       *string `db:"vault_pass_salt"`
	PassDEK        *string `db:"vault_pass_dek"`
	LegacySalt     *string `db:"vault_salt"`
	LegacyPinHash  *string `db:"vault_pin_hash"`
	LegacyPassHash *string `db:"vault_pass_hash"`
	FailedAttempts int     `db:"vault_failed_attempts"`
	LockedUntil    *string `db:"vault_locked_until"`
}

func (st state) configured() bool { return st.PinDEK != nil || st.PassDEK != nil }
func (st state) legacy() bool     { return !st.configured() && st.LegacySalt != nil }

func (st state) lockedUntil(now time.Time) (time.Time, bool) {
	if st.LockedUntil == nil {
		return time.Time{}, false
	}
	until, err := time.Parse(time.RFC3339, *st.LockedUntil)
	if err != nil || !now.Before(until) {
		return time.Time{}, false
	}
	return until, true
}

func (s *Service) load(userID string) (state, error) {
	var st state
	err := s.db.Get(&st, `
		SELECT vault_pin_salt, vault_pin_dek, vault_pass_salt, vault_pass_dek,
		       vault_salt, vault_pin_hash, vault_pass_hash,
		       vault_failed_attempts, vault_locked_until
		FROM users WHERE id=?`, userID)
	return st, err
}

// slotColumns returns the (salt, wrapped DEK) columns for a credential type.
// The values are constants, never user input, so formatting them into SQL is safe.
func slotColumns(t CredType) (saltCol, dekCol string) {
	if t == PIN {
		return "vault_pin_salt", "vault_pin_dek"
	}
	return "vault_pass_salt", "vault_pass_dek"
}

// wrapFor derives a KEK for cred under a fresh salt and wraps dek with it.
func (s *Service) wrapFor(ctx context.Context, cred string, dek []byte) (saltB64, wrapped string, err error) {
	salt, err := NewSalt()
	if err != nil {
		return "", "", err
	}
	kek, err := s.kr.KEK(ctx, cred, salt)
	if err != nil {
		return "", "", err
	}
	wrapped, err = Seal(kek, dek)
	return base64.StdEncoding.EncodeToString(salt), wrapped, err
}

func (s *Service) storeSlot(q sqlx.Execer, userID string, t CredType, saltB64, wrapped string) error {
	saltCol, dekCol := slotColumns(t)
	_, err := q.Exec(fmt.Sprintf(
		`UPDATE users SET %s=?, %s=?, updated_at=strftime('%%Y-%%m-%%dT%%H:%%M:%%SZ','now') WHERE id=?`,
		saltCol, dekCol), saltB64, wrapped, userID)
	return err
}

// Setup creates the vault with its first credential. The caller validates
// the credential with ValidateCredential first.
func (s *Service) Setup(ctx context.Context, userID string, t CredType, cred string) error {
	defer s.lockUser(userID)()
	st, err := s.load(userID)
	if err != nil {
		return err
	}
	switch {
	case st.legacy():
		return ErrNeedsMigration
	case st.configured():
		return ErrAlreadyConfigured
	}
	dek, err := NewDEK()
	if err != nil {
		return err
	}
	salt, wrapped, err := s.wrapFor(ctx, cred, dek)
	if err != nil {
		return err
	}
	return s.storeSlot(s.db, userID, t, salt, wrapped)
}

// Unlock verifies cred and returns the user's DEK.
func (s *Service) Unlock(ctx context.Context, userID, cred string) ([]byte, error) {
	defer s.lockUser(userID)()
	return s.unlockLocked(ctx, userID, cred)
}

// unlockLocked is Unlock without taking the user lock (caller holds it).
func (s *Service) unlockLocked(ctx context.Context, userID, cred string) ([]byte, error) {
	st, err := s.load(userID)
	if err != nil {
		return nil, err
	}
	if st.legacy() {
		return nil, ErrNeedsMigration
	}
	if !st.configured() {
		return nil, ErrNotConfigured
	}
	if until, locked := st.lockedUntil(s.now()); locked {
		return nil, &LockedError{Until: until}
	}

	for _, slot := range [][2]*string{{st.PinSalt, st.PinDEK}, {st.PassSalt, st.PassDEK}} {
		if slot[0] == nil || slot[1] == nil {
			continue
		}
		salt, err := base64.StdEncoding.DecodeString(*slot[0])
		if err != nil {
			return nil, fmt.Errorf("corrupt vault salt: %w", err)
		}
		kek, err := s.kr.KEK(ctx, cred, salt)
		if err != nil {
			return nil, err
		}
		if dek, err := Open(kek, *slot[1]); err == nil {
			if st.FailedAttempts > 0 || st.LockedUntil != nil {
				if _, err := s.db.Exec(`UPDATE users SET vault_failed_attempts=0, vault_locked_until=NULL WHERE id=?`, userID); err != nil {
					return nil, err
				}
			}
			return dek, nil
		}
	}
	return nil, s.registerFailure(userID, st.FailedAttempts+1)
}

// registerFailure stores the failed-attempt count. From the freeAttempts-th
// failure on, the vault is locked for 1, 2, 4, ... minutes, capped at maxLock.
// It returns the error the caller must report.
func (s *Service) registerFailure(userID string, attempts int) error {
	var lockedUntil *string
	var result error = ErrInvalidCredential
	if attempts >= freeAttempts {
		d := time.Minute << min(attempts-freeAttempts, 20)
		if d > maxLock {
			d = maxLock
		}
		until := s.now().Add(d).UTC().Truncate(time.Second)
		v := until.Format(time.RFC3339)
		lockedUntil = &v
		result = &LockedError{Until: until}
	}
	if _, err := s.db.Exec(
		`UPDATE users SET vault_failed_attempts=?, vault_locked_until=? WHERE id=?`,
		attempts, lockedUntil, userID,
	); err != nil {
		return err
	}
	return result
}

// SetCredential sets or replaces the credential of type t. It is authorised
// by any current credential. No note needs re-encryption: the DEK is unchanged.
func (s *Service) SetCredential(ctx context.Context, userID, current string, t CredType, newCred string) error {
	defer s.lockUser(userID)()
	dek, err := s.unlockLocked(ctx, userID, current)
	if err != nil {
		return err
	}
	salt, wrapped, err := s.wrapFor(ctx, newCred, dek)
	if err != nil {
		return err
	}
	return s.storeSlot(s.db, userID, t, salt, wrapped)
}
```

Nota sul test `TestLockoutAfterFiveFailures`: il tempo di test è già a secondi interi, quindi `Truncate(time.Second)` non altera il confronto `now.Add(time.Minute)`. Il troncamento serve perché la colonna salva al secondo.

- [ ] **Step 4: Eseguire i test**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test -race ./vault/ 2>&1 | grep -E '^(ok|FAIL|---)'`
Expected: `ok  keepcrumb/backend/vault`.

- [ ] **Step 5: Commit**

```bash
git add backend/vault
git commit -m "feat(vault): DEK service with per-user lockout and shared DEK across PIN/password"
```

---

### Task 3.5: Migrazione dei vault legacy

**Files:**
- Create: `backend/vault/migrate.go`
- Test: `backend/vault/migrate_test.go`

- [ ] **Step 1: Scrivere i test che falliscono** `backend/vault/migrate_test.go`

```go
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
```

- [ ] **Step 2: Eseguire per vederli fallire**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./vault/ 2>&1 | grep -E 'undefined' | head -3`
Expected: `s.Migrate undefined`.

- [ ] **Step 3: Implementare** `backend/vault/migrate.go`

```go
package vault

import (
	"context"

	"keepcrumb/backend/utils"
)

// Migrate converts a legacy (v1) vault, whose notes were encrypted with keys
// derived directly from the PIN or the password, to the DEK scheme.
//
// Every legacy credential the user configured must be supplied, because each
// note may be encrypted under either of them. Notes that neither credential
// decrypts (orphaned by the old SetupVault bug) block the migration unless
// force is true; with force they are left untouched (enc_version=1).
// It returns the number of such unreadable notes.
func (s *Service) Migrate(ctx context.Context, userID, pin, password string, force bool) (int, error) {
	defer s.lockUser(userID)()
	st, err := s.load(userID)
	if err != nil {
		return 0, err
	}
	if !st.legacy() {
		return 0, ErrNotLegacy
	}
	if until, locked := st.lockedUntil(s.now()); locked {
		return 0, &LockedError{Until: until}
	}

	creds := map[CredType]string{}
	if st.LegacyPinHash != nil {
		if pin == "" || !utils.CheckPassword(pin, *st.LegacyPinHash) {
			return 0, s.registerFailure(userID, st.FailedAttempts+1)
		}
		creds[PIN] = pin
	}
	if st.LegacyPassHash != nil {
		if password == "" || !utils.CheckPassword(password, *st.LegacyPassHash) {
			return 0, s.registerFailure(userID, st.FailedAttempts+1)
		}
		creds[Password] = password
	}
	if len(creds) == 0 {
		return 0, ErrNotLegacy
	}

	legacyKeys := make([][]byte, 0, len(creds))
	for _, c := range creds {
		k, err := utils.DeriveKey(c, *st.LegacySalt)
		if err != nil {
			return 0, err
		}
		legacyKeys = append(legacyKeys, k)
	}

	var notes []struct {
		ID        string  `db:"id"`
		Body      string  `db:"body"`
		BodyNonce *string `db:"body_nonce"`
	}
	if err := s.db.Select(&notes,
		`SELECT id, body, body_nonce FROM notes WHERE user_id=? AND is_secret=1 AND enc_version=1`, userID,
	); err != nil {
		return 0, err
	}

	dek, err := NewDEK()
	if err != nil {
		return 0, err
	}

	type noteUpdate struct {
		id, body string
		nonce    *string
	}
	var updates []noteUpdate
	unreadable := 0
	for _, n := range notes {
		if n.BodyNonce == nil { // empty secret note
			updates = append(updates, noteUpdate{id: n.ID})
			continue
		}
		plain, ok := "", false
		for _, k := range legacyKeys {
			if p, err := utils.DecryptBodyWithKey(n.Body, *n.BodyNonce, k); err == nil {
				plain, ok = p, true
				break
			}
		}
		if !ok {
			unreadable++
			continue
		}
		ct, nonce, err := utils.EncryptBodyWithKey(plain, dek)
		if err != nil {
			return 0, err
		}
		updates = append(updates, noteUpdate{id: n.ID, body: ct, nonce: &nonce})
	}
	if unreadable > 0 && !force {
		return unreadable, ErrUndecryptable
	}

	type slot struct{ salt, wrapped string }
	slots := map[CredType]slot{}
	for t, c := range creds {
		salt, wrapped, err := s.wrapFor(ctx, c, dek)
		if err != nil {
			return 0, err
		}
		slots[t] = slot{salt, wrapped}
	}

	tx, err := s.db.Beginx()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck

	for _, u := range updates {
		// updated_at deliberately untouched: migration must not reorder notes.
		if _, err := tx.Exec(
			`UPDATE notes SET body=?, body_nonce=?, enc_version=2 WHERE id=? AND user_id=?`,
			u.body, u.nonce, u.id, userID,
		); err != nil {
			return 0, err
		}
	}
	for t, sl := range slots {
		if err := s.storeSlot(tx, userID, t, sl.salt, sl.wrapped); err != nil {
			return 0, err
		}
	}
	if _, err := tx.Exec(
		`UPDATE users SET vault_salt=NULL, vault_pin_hash=NULL, vault_pass_hash=NULL,
		        vault_failed_attempts=0, vault_locked_until=NULL WHERE id=?`, userID,
	); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return unreadable, nil
}
```

- [ ] **Step 4: Eseguire i test**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test -race ./vault/ 2>&1 | grep -E '^(ok|FAIL|---)'`
Expected: `ok`.

- [ ] **Step 5: Commit**

```bash
git add backend/vault
git commit -m "feat(vault): migrate legacy v1 vaults to DEK envelope encryption"
```

---

### Task 3.6: Collegare il vault agli handler

**Files:**
- Create: `backend/handlers/vault_errors.go`
- Modify: `backend/handlers/auth.go`
- Modify: `backend/handlers/notes.go`
- Modify: `backend/server/router.go`
- Test: `backend/server/vault_test.go`

- [ ] **Step 1: Scrivere i test d'integrazione che falliscono**

Aggiungere a `backend/server/vault_test.go` (aggiungere agli import `"strings"`, `"keepcrumb/backend/utils"`):

```go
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
```

- [ ] **Step 2: Eseguire per vederli fallire**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./server/ -run 'Secret|Vault|Legacy' 2>&1 | grep -E 'want|FAIL|ok' | head`
Expected: FAIL. Per esempio il secondo setup restituisce `status 200, want 409`.

- [ ] **Step 3: Creare `backend/handlers/vault_errors.go`**

```go
package handlers

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"keepcrumb/backend/vault"
)

// writeVaultError maps vault errors to HTTP responses. A wrong credential is
// 403, never 401: clients auto-refresh and retry on 401, which would count
// every wrong guess twice against the lockout.
func writeVaultError(w http.ResponseWriter, err error) {
	var locked *vault.LockedError
	switch {
	case errors.As(err, &locked):
		secs := int(time.Until(locked.Until).Seconds()) + 1
		if secs < 1 {
			secs = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		jsonError(w, http.StatusLocked, "vault temporarily locked after too many failed attempts")
	case errors.Is(err, vault.ErrInvalidCredential):
		jsonError(w, http.StatusForbidden, "invalid vault credential")
	case errors.Is(err, vault.ErrNeedsMigration):
		jsonError(w, http.StatusConflict, "vault upgrade required: open Settings to upgrade it")
	case errors.Is(err, vault.ErrAlreadyConfigured):
		jsonError(w, http.StatusConflict, "vault already configured")
	case errors.Is(err, vault.ErrNotLegacy):
		jsonError(w, http.StatusConflict, "vault does not need an upgrade")
	case errors.Is(err, vault.ErrNotConfigured):
		jsonError(w, http.StatusUnprocessableEntity, "vault not configured")
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		jsonError(w, http.StatusServiceUnavailable, "vault busy, retry later")
	default:
		log.Printf("vault error: %v", err)
		jsonError(w, http.StatusInternalServerError, "vault error")
	}
}
```

- [ ] **Step 4: Endpoint del vault in `backend/handlers/auth.go`**

- Aggiungere `vault *vault.Service` ad `AuthHandler` e cambiare il costruttore in `NewAuthHandler(db *sqlx.DB, cfg *config.Config, v *vault.Service) *AuthHandler { return &AuthHandler{db: db, cfg: cfg, vault: v} }`. Aggiungere l'import `"keepcrumb/backend/vault"`.
- **Eliminare** per intero: `vaultSetupRequest`, `SetupVault`, `vaultRotateRequest`, `RotateVault`.
- Aggiungere al loro posto:

```go
// ── Vault ─────────────────────────────────────────────────────────────────────

type vaultSetupRequest struct {
	Type       string `json:"type"`       // "pin" or "password"
	Credential string `json:"credential"` // the PIN or password value
}

// SetupVault creates the vault. Refused (409) if one already exists, so it
// can never wipe existing secret notes.
func (h *AuthHandler) SetupVault(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	var req vaultSetupRequest
	if err := decodeJSON(r, &req); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	t := vault.CredType(req.Type)
	if err := vault.ValidateCredential(t, req.Credential); err != nil {
		jsonError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := h.vault.Setup(r.Context(), userID, t, req.Credential); err != nil {
		writeVaultError(w, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"message": "vault configured"})
}

type vaultSetCredentialRequest struct {
	Type          string `json:"type"`           // credential to set or replace
	OldCredential string `json:"old_credential"` // any current credential (PIN or password)
	NewCredential string `json:"new_credential"`
}

// SetVaultCredential adds or replaces the PIN or the password. No re-encryption.
func (h *AuthHandler) SetVaultCredential(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	var req vaultSetCredentialRequest
	if err := decodeJSON(r, &req); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	t := vault.CredType(req.Type)
	if err := vault.ValidateCredential(t, req.NewCredential); err != nil {
		jsonError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if req.OldCredential == "" {
		jsonError(w, http.StatusUnprocessableEntity, "old_credential is required")
		return
	}
	if err := h.vault.SetCredential(r.Context(), userID, req.OldCredential, t, req.NewCredential); err != nil {
		writeVaultError(w, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"message": "vault credential updated"})
}

type vaultMigrateRequest struct {
	PIN      string `json:"pin"`
	Password string `json:"password"`
	Force    bool   `json:"force"` // keep unreadable notes locked and proceed
}

// MigrateVault upgrades a legacy vault. All configured legacy credentials are required.
func (h *AuthHandler) MigrateVault(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	var req vaultMigrateRequest
	if err := decodeJSON(r, &req); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	unreadable, err := h.vault.Migrate(r.Context(), userID, req.PIN, req.Password, req.Force)
	if errors.Is(err, vault.ErrUndecryptable) {
		jsonResponse(w, http.StatusUnprocessableEntity, map[string]any{
			"error":            "some secret notes cannot be decrypted with these credentials (they were probably encrypted with an older credential); retry with force to keep them locked and continue",
			"unreadable_notes": unreadable,
		})
		return
	}
	if err != nil {
		writeVaultError(w, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"message": "vault upgraded", "unreadable_notes": unreadable})
}
```

- [ ] **Step 5: Note in `backend/handlers/notes.go`**

- Struct e costruttore:

```go
type NotesHandler struct {
	db    *sqlx.DB
	vault *vault.Service
}

func NewNotesHandler(db *sqlx.DB, v *vault.Service) *NotesHandler {
	return &NotesHandler{db: db, vault: v}
}
```

Aggiungere l'import `"keepcrumb/backend/vault"`.

- **Eliminare** `getUserVaultSaltAndVerify`.
- Aggiungere in fondo al file:

```go
const encVersionDEK = 2

var errLegacyNote = errors.New("note encrypted with a previous vault credential")

// openVault returns the user's DEK, or writes the error response and returns false.
func (h *NotesHandler) openVault(w http.ResponseWriter, r *http.Request, userID, cred string) ([]byte, bool) {
	if cred == "" {
		jsonError(w, http.StatusUnprocessableEntity, "vault credential required")
		return nil, false
	}
	dek, err := h.vault.Unlock(r.Context(), userID, cred)
	if err != nil {
		writeVaultError(w, err)
		return nil, false
	}
	return dek, true
}

func sealBody(dek []byte, plain string) (string, *string, error) {
	ct, nonce, err := utils.EncryptBodyWithKey(plain, dek)
	if err != nil {
		return "", nil, err
	}
	return ct, &nonce, nil
}

func openBody(n *models.Note, dek []byte) (string, error) {
	if n.BodyNonce == nil {
		return "", nil
	}
	if n.EncVersion != encVersionDEK {
		return "", errLegacyNote
	}
	return utils.DecryptBodyWithKey(n.Body, *n.BodyNonce, dek)
}

func writeOpenBodyError(w http.ResponseWriter, err error) {
	if errors.Is(err, errLegacyNote) {
		jsonError(w, http.StatusUnprocessableEntity, "this note was encrypted with an older vault credential and cannot be opened")
		return
	}
	jsonError(w, http.StatusInternalServerError, "failed to decrypt note")
}
```

- In `Create` sostituire il blocco `if req.IsSecret { ... }` e l'INSERT con:

```go
	if req.IsSecret {
		dek, ok := h.openVault(w, r, userID, req.Credential)
		if !ok {
			return
		}
		ct, nonce, err := sealBody(dek, req.Body)
		if err != nil {
			jsonError(w, http.StatusInternalServerError, "failed to encrypt note")
			return
		}
		body, bodyNonce = ct, nonce
	}

	_, err = h.db.Exec(
		`INSERT INTO notes (id, user_id, title, body, is_secret, body_nonce, color, enc_version)
		 VALUES (?,?,?,?,?,?,?,?)`,
		id, userID, req.Title, body, req.IsSecret, bodyNonce, req.Color, encVersionDEK,
	)
```

- In `Update` sostituire tutto il blocco da `// Handle is_secret toggling` fino alla chiusura dell'`else if req.Body != nil { ... }` con:

```go
	if req.IsSecret != nil && *req.IsSecret != note.IsSecret {
		dek, ok := h.openVault(w, r, userID, req.Credential)
		if !ok {
			return
		}
		if *req.IsSecret {
			plain := note.Body
			if req.Body != nil {
				plain = *req.Body
			}
			ct, nonce, err := sealBody(dek, plain)
			if err != nil {
				jsonError(w, http.StatusInternalServerError, "failed to encrypt note")
				return
			}
			note.Body, note.BodyNonce, note.IsSecret, note.EncVersion = ct, nonce, true, encVersionDEK
		} else {
			plain, err := openBody(note, dek)
			if err != nil {
				writeOpenBodyError(w, err)
				return
			}
			note.Body, note.BodyNonce, note.IsSecret = plain, nil, false
		}
	} else if req.Body != nil {
		if note.IsSecret {
			dek, ok := h.openVault(w, r, userID, req.Credential)
			if !ok {
				return
			}
			ct, nonce, err := sealBody(dek, *req.Body)
			if err != nil {
				jsonError(w, http.StatusInternalServerError, "failed to encrypt note")
				return
			}
			note.Body, note.BodyNonce, note.EncVersion = ct, nonce, encVersionDEK
		} else {
			note.Body = *req.Body
		}
	}
```

e la `UPDATE` subito dopo con:

```go
	_, err = h.db.Exec(
		`UPDATE notes SET title=?, body=?, is_secret=?, body_nonce=?, enc_version=?, is_pinned=?, color=?, updated_at=?
		 WHERE id=? AND user_id=?`,
		note.Title, note.Body, note.IsSecret, note.BodyNonce, note.EncVersion, note.IsPinned, note.Color, now,
		noteID, userID,
	)
```

- In `Unlock` sostituire il codice da `salt, err := h.getUserVaultSaltAndVerify(...)` fino alla fine della funzione con:

```go
	dek, ok := h.openVault(w, r, userID, req.Credential)
	if !ok {
		return
	}
	plaintext, err := openBody(note, dek)
	if err != nil {
		writeOpenBodyError(w, err)
		return
	}
	jsonResponse(w, http.StatusOK, note.ToResponse(&plaintext, h.getNoteTags(note.ID)))
```

- [ ] **Step 6: Wiring nel router** (`backend/server/router.go`)

Aggiungere l'import `"keepcrumb/backend/vault"`. All'inizio di `NewRouter`, **sostituire** le righe esistenti `authHandler := ...` e `notesHandler := ...` con:

```go
	vaultSvc := vault.NewService(db, vault.NewKeyring([]byte(cfg.VaultPepper), 2))
	authHandler := handlers.NewAuthHandler(db, cfg, vaultSvc)
	notesHandler := handlers.NewNotesHandler(db, vaultSvc)
```

Al posto delle due righe del vault nel gruppo protetto:

```go
		r.Post("/api/auth/vault", authHandler.SetupVault)
		r.Patch("/api/auth/vault", authHandler.SetVaultCredential)
		r.Post("/api/auth/vault/migrate", authHandler.MigrateVault)
```

- [ ] **Step 7: Eseguire tutti i test**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test -race ./... 2>&1 | grep -E '^(ok|FAIL|---)'`
Expected: tutti `ok`. `go vet ./...` non segnala nulla: `utils.EncryptBody`/`DecryptBody` restano, perché sono usati dai test e dalla migrazione.

- [ ] **Step 8: Commit**

```bash
git add backend
git commit -m "feat(vault): wire DEK vault into handlers; 403 for wrong credential, 423 when locked"
```

---

### Task 3.7: Frontend web

**Files:**
- Modify: `frontend/src/lib/api/client.ts`
- Modify: `frontend/src/routes/settings/+page.svelte`

- [ ] **Step 1: Tipi e API in `client.ts`**

In `interface User` aggiungere:

```ts
    vault_has_pin: boolean;
    vault_has_password: boolean;
    vault_needs_migration: boolean;
```

Sostituire la classe `ApiError` con (il campo `data` serve per leggere `unreadable_notes`):

```ts
export class ApiError extends Error {
    constructor(
        public readonly status: number,
        message: string,
        public readonly data: Record<string, unknown> = {}
    ) {
        super(message);
        this.name = 'ApiError';
    }
}
```

In `request()` **e** in `requestFormData()` sostituire `throw new ApiError(res.status, err.error ?? 'Unknown error');` con:

```ts
        throw new ApiError(res.status, err.error ?? 'Unknown error', err);
```

Nell'oggetto `auth` sostituire `rotateVault` con:

```ts
    /** Adds or replaces the PIN or the password, authorised by any current credential. */
    setVaultCredential: (type: 'pin' | 'password', old_credential: string, new_credential: string) =>
        request<{ message: string }>('PATCH', '/auth/vault', { type, old_credential, new_credential }),

    migrateVault: (pin: string, password: string, force: boolean) =>
        request<{ message: string; unreadable_notes: number }>('POST', '/auth/vault/migrate', { pin, password, force })
```

- [ ] **Step 2: Script della pagina impostazioni**

In `frontend/src/routes/settings/+page.svelte`:
- cambiare l'import in `import { auth as authApi, ApiError } from "$lib/api/client";`;
- in `saveVault()` sostituire le due righe del ramo `has_vault`:

```ts
                await authApi.setVaultCredential(vaultType, oldCredential, vaultCredential);
                vaultSuccess = `Vault ${vaultType === "pin" ? "PIN" : "password"} updated. Both PIN and password unlock the same notes.`;
```

- aggiungere, dopo la funzione `saveVault`:

```ts
    // Legacy (v1) vault upgrade
    let migratePin = "";
    let migratePassword = "";
    let migrateForce = false;
    let migrateUnreadable = 0;
    let migrateLoading = false;
    let migrateError = "";

    async function migrateVault() {
        migrateError = "";
        migrateLoading = true;
        try {
            const res = await authApi.migrateVault(migratePin, migratePassword, migrateForce);
            vaultSuccess =
                res.unreadable_notes > 0
                    ? `Vault upgraded. ${res.unreadable_notes} note(s) encrypted with an older credential remain locked.`
                    : "Vault upgraded. PIN and password now unlock the same notes.";
            migratePin = "";
            migratePassword = "";
            migrateForce = false;
            migrateUnreadable = 0;
            authStore.setUser(await authApi.me());
        } catch (e: unknown) {
            if (e instanceof ApiError && typeof e.data.unreadable_notes === "number") {
                migrateUnreadable = e.data.unreadable_notes;
            }
            migrateError = e instanceof Error ? e.message : "Failed to upgrade vault";
        } finally {
            migrateLoading = false;
        }
    }
```

- [ ] **Step 3: Markup**

Nella sezione `<!-- Vault / Secret notes -->`, dentro `<div class="px-4 py-4 flex flex-col gap-4">`, **subito dopo** il paragrafo `<p class="text-sm text-muted-foreground">…</p>`, aprire il condizionale e inserire il blocco di migrazione:

```svelte
                {#if $currentUser?.vault_needs_migration}
                    <div class="flex gap-2.5 rounded-lg bg-yellow-500/10 border border-yellow-500/25 px-3 py-2.5 text-xs text-yellow-700 dark:text-yellow-400">
                        <span>Your vault uses an older format. Enter your current credentials once to upgrade it. Until then, secret notes cannot be opened. After the upgrade, PIN and password unlock the same notes.</span>
                    </div>
                    {#if $currentUser.vault_has_pin}
                        <div class="flex flex-col gap-1.5">
                            <label class="text-xs font-medium text-muted-foreground" for="migrate-pin">Current PIN</label>
                            <input id="migrate-pin" type="password" inputmode="numeric" placeholder="••••" class="h-10 w-full rounded-md border border-border bg-card px-3 py-2 text-sm text-foreground placeholder:text-muted-foreground focus:outline-none focus:ring-2 focus:ring-primary/35" bind:value={migratePin} autocomplete="off" />
                        </div>
                    {/if}
                    {#if $currentUser.vault_has_password}
                        <div class="flex flex-col gap-1.5">
                            <label class="text-xs font-medium text-muted-foreground" for="migrate-pass">Current vault password</label>
                            <input id="migrate-pass" type="password" placeholder="••••••••" class="h-10 w-full rounded-md border border-border bg-card px-3 py-2 text-sm text-foreground placeholder:text-muted-foreground focus:outline-none focus:ring-2 focus:ring-primary/35" bind:value={migratePassword} autocomplete="off" />
                        </div>
                    {/if}
                    {#if migrateUnreadable > 0}
                        <label class="flex items-start gap-2 text-sm text-foreground">
                            <input type="checkbox" class="mt-1" bind:checked={migrateForce} />
                            <span>Continue anyway. {migrateUnreadable} note(s) encrypted with an older credential will stay locked (their content is kept, not deleted).</span>
                        </label>
                    {/if}
                    {#if migrateError}
                        <div class="rounded-md bg-destructive/10 border border-destructive/30 text-destructive px-3 py-2 text-sm">{migrateError}</div>
                    {/if}
                    <button class="h-10 px-4 bg-primary text-primary-foreground hover:bg-primary/90 rounded-md inline-flex items-center justify-center text-sm font-medium disabled:opacity-50 transition-colors self-start" on:click={migrateVault} disabled={migrateLoading || ($currentUser.vault_has_pin && !migratePin) || ($currentUser.vault_has_password && !migratePassword) || (migrateUnreadable > 0 && !migrateForce)} type="button">
                        {#if migrateLoading}
                            <span class="mr-2 h-4 w-4 animate-spin rounded-full border-2 border-current border-r-transparent" />
                        {/if}
                        Upgrade vault
                    </button>
                {:else}
```

Poi chiudere il condizionale con `{/if}` **subito dopo** il `</button>` del pulsante "Set/Update vault credential", prima di `</div>` e `</section>`. Tutto il form esistente (banner, toggle, input, messaggi, pulsante) finisce nel ramo `{:else}`.

- [ ] **Step 4: Testi del form esistente**

- Banner verde (ramo `has_vault`): sostituire il testo dello `<span>` con `Set or replace your PIN or vault password. Authorise the change with any credential you already have. Secret notes are not re-encrypted.`
- Label `vault-old-cred`: sostituire `Current {vaultType === "pin" ? "PIN" : "vault password"}` con `Current PIN or vault password`.
- Input `vault-old-cred`: sostituire `inputmode={vaultType === "pin" ? "numeric" : "text"}` con `inputmode="text"`.

- [ ] **Step 5: Build e verifica manuale**

Run: `cd frontend && npm run build 2>&1 | tail -3`
Expected: build OK, nessun errore di tipo.

Verifica manuale (`./restart.sh`):
1. Utente nuovo: imposta PIN → crea una nota segreta → aggiungi una password usando il PIN come "current" → sblocca la nota con la password.
2. Sblocco con PIN errato ×5: il quinto tentativo mostra `vault temporarily locked…`.
3. Su una copia del vecchio DB (`backend/keepcrumb.db` prima della Fase 3) con note segrete: la sezione mostra "Upgrade vault"; dopo l'upgrade le note si aprono.

- [ ] **Step 6: Commit**

```bash
git add frontend/src
git commit -m "feat(web): vault v2 settings (add credential, legacy upgrade, lockout messages)"
```

---

### Task 3.8: App mobile

**Files:**
- Modify: `mobile/src/lib/api/client.ts`
- Modify: `mobile/src/routes/SettingsRoute.svelte`

- [ ] **Step 1: `client.ts`**

Applicare **esattamente** le modifiche dello Step 1 del Task 3.7 al file mobile: tre campi in `User`, `ApiError` con `data`, il terzo argomento `err` in ogni `throw new ApiError(...)`, `setVaultCredential` e `migrateVault` al posto di `rotateVault`. Verificare che non resti nulla con: `grep -n "rotateVault\|new ApiError" mobile/src -r`. Ogni `new ApiError` deve avere tre argomenti.

- [ ] **Step 2: Script di `SettingsRoute.svelte`**

- Importare `ApiError` accanto a `auth as authApi`.
- Nel ramo `has_vault` di `saveVault()`, stesse due righe dello Step 2 del Task 3.7 (`setVaultCredential` e il nuovo messaggio).
- Aggiungere lo stesso blocco `// Legacy (v1) vault upgrade` (variabili + `migrateVault()`) dello Step 2 del Task 3.7.

- [ ] **Step 3: Markup**

Dentro `<div class="card-body">` della sezione vault, subito dopo `<p class="body-text">…</p>`:

```svelte
                    {#if $currentUser?.vault_needs_migration}
                        <div class="info-banner info-blue">
                            <span>Your vault uses an older format. Enter your current credentials once to upgrade it. Until then, secret notes cannot be opened.</span>
                        </div>
                        {#if $currentUser.vault_has_pin}
                            <div class="field">
                                <label class="field-label" for="migrate-pin">Current PIN</label>
                                <input id="migrate-pin" type="password" inputmode="numeric" class="field-input" placeholder="••••" bind:value={migratePin} autocomplete="off" />
                            </div>
                        {/if}
                        {#if $currentUser.vault_has_password}
                            <div class="field">
                                <label class="field-label" for="migrate-pass">Current vault password</label>
                                <input id="migrate-pass" type="password" class="field-input" placeholder="••••••••" bind:value={migratePassword} autocomplete="off" />
                            </div>
                        {/if}
                        {#if migrateUnreadable > 0}
                            <label class="field">
                                <span><input type="checkbox" bind:checked={migrateForce} /> Continue anyway. {migrateUnreadable} unreadable note(s) will stay locked.</span>
                            </label>
                        {/if}
                        {#if migrateError}
                            <div class="alert alert-error">{migrateError}</div>
                        {/if}
                        <button class="btn-primary" on:click={migrateVault} disabled={migrateLoading || ($currentUser.vault_has_pin && !migratePin) || ($currentUser.vault_has_password && !migratePassword) || (migrateUnreadable > 0 && !migrateForce)} type="button">
                            {#if migrateLoading}<span class="spinner" />{/if}
                            Upgrade vault
                        </button>
                    {:else}
```

Chiudere con `{/if}` subito dopo il `</button>` di "Set/Update vault credential". Aggiornare il testo del banner `info-green` e la label `vault-old` come nello Step 4 del Task 3.7, e mettere `inputmode="text"` sull'input `vault-old`.

- [ ] **Step 4: Build**

Run: `cd mobile && npm run build 2>&1 | tail -3`
Expected: build OK.

- [ ] **Step 5: Commit**

```bash
git add mobile/src
git commit -m "feat(mobile): vault v2 settings and legacy upgrade"
```

---

### Task 3.9: Documentazione

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Aggiornare la feature "Secret notes"**

Sostituire il punto elenco **Secret notes** con:

```markdown
- **Secret notes** — body encrypted at rest with **AES-256-GCM** using a per-user random data key. The data key is stored wrapped once per vault credential (PIN and/or password), with a key derived via **Argon2id** and a server-side pepper (`VAULT_PEPPER`). PIN and password unlock the same notes; after 5 wrong attempts the vault locks with exponential back-off. Encryption is **server-side**: the server sees the plaintext while unlocking. Attachments of secret notes are **not** encrypted.
```

- [ ] **Step 2: Aggiungere una sezione "Backups & secrets"**

```markdown
## Backups & secrets

Back up together: the SQLite database (`DB_PATH`), the attachments directory (`ATTACHMENTS_DIR`) and the value of `VAULT_PEPPER`.

> ⚠️ **If `VAULT_PEPPER` is lost or changed, every secret note becomes permanently unreadable.** Store it in your password manager or secret store, never in the database directory.

Upgrading from a version before the vault v2: each user with secret notes is asked once, in Settings, to enter their current PIN and/or password to upgrade the vault.
```

- [ ] **Step 3: Commit**

```bash
git add README.md
git commit -m "docs: document vault v2, VAULT_PEPPER and backups"
```

---

## Verifica di fine fase

- [ ] `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test -race ./...`: tutto verde.
- [ ] `grep -rn "getUserVaultSaltAndVerify\|RotateVault\|rotateVault" backend frontend/src mobile/src`: nessun risultato.
- [ ] Prova di upgrade su una **copia** del DB di produzione/sviluppo, con il backend nuovo e un `VAULT_PEPPER` nuovo: login, upgrade del vault, apertura delle note segrete.
- [ ] Dopo l'upgrade, nel DB: `SELECT COUNT(*) FROM users WHERE vault_pin_hash IS NOT NULL OR vault_pass_hash IS NOT NULL;` → 0 per gli utenti migrati.
