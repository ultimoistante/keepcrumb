# Fase 4 — Allegati e integrità dei dati

> **Per chi esegue con agenti:** SUB-SKILL RICHIESTA: usare superpowers:subagent-driven-development (consigliato) o superpowers:executing-plans. Step con checkbox (`- [ ]`).

**Obiettivo:**
- upload in streaming, senza tenere fino a 50 MB in RAM per ogni richiesta;
- download con supporto Range (seek dell'audio su iOS/Safari);
- `Content-Disposition` e `Content-Type` sicuri;
- nessun file orfano su disco;
- impossibile collegare i tag di altri utenti;
- limiti su titolo, colore e tag.

**Architettura:** modifiche a `handlers/attachments.go`, `handlers/notes.go`, `handlers/admin.go`, `handlers/tags.go`, più un nuovo `handlers/validation.go`. Una scansione all'avvio (`database.SweepOrphanAttachments`) rimuove gli avanzi. Il timeout di 30 s di chi si applica solo alle rotte JSON; upload e download sono limitati dai timeout dell'`http.Server` (Fase 1).

**Prerequisiti:** Fasi 1–3 completate.

**Comando di test (`TEST`):**

```bash
cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./... 2>&1 | grep -v -E 'sqlite3-binding|warning:|^\s*[0-9]+ \||\^~'
```

---

## Mappa dei file

| File | Azione | Responsabilità |
|------|--------|----------------|
| `backend/config/config.go` | Modify | `MAX_UPLOAD_MB` |
| `backend/server/router.go` | Modify (riscrittura) | Timeout solo sulle rotte JSON, nuovi costruttori |
| `backend/handlers/attachments.go` | Modify | Upload in streaming, `ServeContent`, ownership via query |
| `backend/handlers/files.go` | Create | Rimozione dei file su disco |
| `backend/handlers/notes.go` | Modify | Cancellazione dei file, tag con ownership |
| `backend/handlers/admin.go` | Modify | Cancellazione dei file dell'utente |
| `backend/handlers/tags.go` | Modify | Limiti su nome ed emoji |
| `backend/handlers/validation.go` | Create | Regole di validazione |
| `backend/database/maintenance.go` | Modify | Scansione degli orfani |
| `backend/main.go` | Modify | Scansione all'avvio |
| `backend/internal/testenv/testenv.go` | Modify | Helper `CreateNote`, `Upload` |
| `backend/server/attachments_test.go`, `backend/server/data_test.go`, `backend/database/maintenance_test.go` | Create/Modify | Test |

---

### Task 4.1: Upload in streaming e timeout solo sulle rotte JSON

**Files:**
- Modify: `backend/config/config.go`
- Modify: `backend/server/router.go`
- Modify: `backend/handlers/attachments.go`
- Modify: `backend/internal/testenv/testenv.go`
- Test: `backend/server/attachments_test.go`

- [ ] **Step 1: Helper di test**

In `backend/internal/testenv/testenv.go` aggiungere `"fmt"`, `"mime/multipart"`, `"net/textproto"` agli import e in fondo al file:

```go
// CreateNote creates a plain note and returns its id.
func (e *Env) CreateNote(s Session, title string) string {
	e.T.Helper()
	resp := e.Do("POST", "/api/notes", map[string]any{"title": title, "body": "<p>x</p>"}, WithToken(s.AccessToken))
	e.ExpectStatus(resp, http.StatusCreated)
	return Decode[struct {
		ID string `json:"id"`
	}](e.T, resp).ID
}

// Upload posts a multipart file to a note.
func (e *Env) Upload(s Session, noteID, filename, contentType string, data []byte) *http.Response {
	e.T.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, filename))
	h.Set("Content-Type", contentType)
	part, err := mw.CreatePart(h)
	if err != nil {
		e.T.Fatal(err)
	}
	part.Write(data)
	mw.Close()

	req, err := http.NewRequest("POST", e.Server.URL+"/api/notes/"+noteID+"/attachments", &buf)
	if err != nil {
		e.T.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+s.AccessToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.T.Fatal(err)
	}
	e.T.Cleanup(func() { resp.Body.Close() })
	return resp
}
```

Nel letterale `cfg` di `New` aggiungere `MaxUploadBytes: 1 << 20,` (1 MiB nei test).

- [ ] **Step 2: Scrivere i test che falliscono** `backend/server/attachments_test.go`

```go
package server_test

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"testing"

	"keepcrumb/backend/config"
	"keepcrumb/backend/internal/testenv"
)

type attResp struct {
	ID           string `json:"id"`
	OriginalName string `json:"original_name"`
	MimeType     string `json:"mime_type"`
	Size         int64  `json:"size"`
}

func TestUploadAndDownload(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	note := env.CreateNote(s, "n")
	data := bytes.Repeat([]byte("abc"), 1000)

	resp := env.Upload(s, note, "hello.txt", "text/plain", data)
	env.ExpectStatus(resp, http.StatusCreated)
	att := testenv.Decode[attResp](t, resp)
	if att.Size != int64(len(data)) || att.OriginalName != "hello.txt" {
		t.Fatalf("bad attachment: %+v", att)
	}

	get := env.Do("GET", "/api/attachments/"+att.ID+"/content", nil, testenv.WithToken(s.AccessToken))
	env.ExpectStatus(get, http.StatusOK)
	got, _ := io.ReadAll(get.Body)
	if !bytes.Equal(got, data) {
		t.Fatal("downloaded content differs")
	}
}

func TestUploadTooLargeIsRejectedAndLeavesNoFile(t *testing.T) {
	env := testenv.New(t, func(c *config.Config) { c.MaxUploadBytes = 1024 })
	s := env.SetupAdmin()
	note := env.CreateNote(s, "n")

	resp := env.Upload(s, note, "big.bin", "application/octet-stream", make([]byte, 4096))
	env.ExpectStatus(resp, http.StatusRequestEntityTooLarge)

	entries, _ := os.ReadDir(env.Cfg.AttachmentsDir)
	if len(entries) != 0 {
		t.Fatalf("leftover files: %v", entries)
	}
}

func TestUploadToForeignNoteIs404(t *testing.T) {
	env := testenv.New(t)
	admin := env.SetupAdmin()
	bob := env.CreateUser(admin, "bob")
	note := env.CreateNote(admin, "admin's")
	env.ExpectStatus(env.Upload(bob, note, "x.txt", "text/plain", []byte("x")), http.StatusNotFound)
}
```

- [ ] **Step 3: Eseguire per vederli fallire**

Run: `TEST`
Expected: errore di compilazione `unknown field MaxUploadBytes`.

- [ ] **Step 4: Config**

In `Config` aggiungere `MaxUploadBytes int64`. In `Load()`:

```go
		MaxUploadBytes:           int64(getEnvInt("MAX_UPLOAD_MB", 50)) << 20,
```

- [ ] **Step 5: Riscrivere `backend/server/router.go`**

Sostituire l'intera funzione `NewRouter` (la funzione `securityHeaders` resta com'è):

```go
func NewRouter(cfg *config.Config, db *sqlx.DB) http.Handler {
	vaultSvc := vault.NewService(db, vault.NewKeyring([]byte(cfg.VaultPepper), 2))
	authHandler := handlers.NewAuthHandler(db, cfg, vaultSvc)
	notesHandler := handlers.NewNotesHandler(db, vaultSvc)
	setupHandler := handlers.NewSetupHandler(db, cfg)
	attachmentsHandler := handlers.NewAttachmentsHandler(db, cfg.AttachmentsDir, cfg.MaxUploadBytes)
	adminHandler := handlers.NewAdminHandler(db)
	tagsHandler := handlers.NewTagsHandler(db)

	r := chi.NewRouter()

	r.Use(middleware.RealIP(cfg.TrustedProxies))
	r.Use(chiMiddleware.RequestID)
	r.Use(chiMiddleware.Logger)
	r.Use(chiMiddleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowOriginFunc:  cfg.IsOriginAllowed,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "Content-Disposition", "X-Client-Type", "Range"},
		ExposedHeaders:   []string{"Content-Disposition", "Content-Range", "Accept-Ranges"},
		AllowCredentials: true,
		MaxAge:           300,
	}))
	r.Use(securityHeaders(cfg.CookieSecure))

	// JSON endpoints get a 30 s budget. Upload/download stream large bodies
	// and rely on the http.Server Read/WriteTimeout instead.
	jsonTimeout := chiMiddleware.Timeout(30 * time.Second)

	r.Group(func(r chi.Router) {
		r.Use(jsonTimeout)
		r.Use(httprate.LimitByIP(cfg.AuthRateLimitPerMin, time.Minute))

		r.Get("/api/setup/status", setupHandler.Status)
		r.Post("/api/setup", setupHandler.Initialize)

		r.Post("/api/auth/register", authHandler.Register)
		r.Post("/api/auth/login", authHandler.Login)
		r.Post("/api/auth/refresh", authHandler.Refresh)
		r.Post("/api/auth/logout", authHandler.Logout)
	})

	r.Group(func(r chi.Router) {
		r.Use(middleware.Auth(cfg.JWTSecret))
		r.Use(httprate.LimitByIP(cfg.APIRateLimitPerMin, time.Minute))

		r.Post("/api/notes/{id}/attachments", attachmentsHandler.Upload)
		r.Get("/api/attachments/{id}/content", attachmentsHandler.Serve)

		r.Group(func(r chi.Router) {
			r.Use(jsonTimeout)

			r.Get("/api/auth/me", authHandler.Me)
			r.Post("/api/auth/vault", authHandler.SetupVault)
			r.Patch("/api/auth/vault", authHandler.SetVaultCredential)
			r.Post("/api/auth/vault/migrate", authHandler.MigrateVault)

			r.Get("/api/notes", notesHandler.List)
			r.Post("/api/notes", notesHandler.Create)
			r.Get("/api/notes/{id}", notesHandler.Get)
			r.Put("/api/notes/{id}", notesHandler.Update)
			r.Delete("/api/notes/{id}", notesHandler.Delete)
			r.Post("/api/notes/{id}/unlock", notesHandler.Unlock)

			r.Get("/api/notes/{id}/attachments", attachmentsHandler.List)
			r.Delete("/api/attachments/{id}", attachmentsHandler.Delete)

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
	})

	r.Get("/api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})

	return r
}
```

- [ ] **Step 6: Upload in streaming** (`backend/handlers/attachments.go`)

Import necessari: `"database/sql"`, `"errors"`, `"io"`, `"mime"`, `"mime/multipart"`, `"net/http"`, `"os"`, `"path/filepath"`, `"strings"`, `"unicode/utf8"` più quelli già presenti. Togliere la costante `maxUploadSize`.

Struct e costruttore:

```go
type AttachmentsHandler struct {
	db             *sqlx.DB
	attachmentsDir string
	maxUpload      int64
}

func NewAttachmentsHandler(db *sqlx.DB, attachmentsDir string, maxUpload int64) *AttachmentsHandler {
	if err := os.MkdirAll(attachmentsDir, 0o750); err != nil {
		panic("attachments: cannot create storage directory: " + err.Error())
	}
	return &AttachmentsHandler{db: db, attachmentsDir: attachmentsDir, maxUpload: maxUpload}
}
```

Sostituire `Upload` con:

```go
// POST /api/notes/{id}/attachments — streams the file to disk; never buffers it in memory.
func (h *AttachmentsHandler) Upload(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	noteID := chi.URLParam(r, "id")
	if !h.ownsNote(w, userID, noteID) {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, h.maxUpload+1<<20) // +1 MiB multipart overhead
	mr, err := r.MultipartReader()
	if err != nil {
		jsonError(w, http.StatusBadRequest, "expected multipart/form-data")
		return
	}
	part, err := nextFilePart(mr)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "missing file field")
		return
	}
	defer part.Close()

	filename := sanitizeFilename(part.FileName())
	mimeType := detectMimeType(part.Header.Get("Content-Type"), filename)

	attID, err := utils.RandomID(16)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to generate id")
		return
	}
	storedName, err := utils.RandomID(32) // no client-controlled extension on disk
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to generate storage name")
		return
	}

	tmp, err := os.CreateTemp(h.attachmentsDir, ".upload-*")
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to store file")
		return
	}
	tmpPath := tmp.Name()
	written, copyErr := io.Copy(tmp, io.LimitReader(part, h.maxUpload+1))
	closeErr := tmp.Close()
	if copyErr != nil || closeErr != nil || written > h.maxUpload {
		os.Remove(tmpPath)
		var mbe *http.MaxBytesError
		switch {
		case written > h.maxUpload, errors.As(copyErr, &mbe):
			jsonError(w, http.StatusRequestEntityTooLarge, "file too large")
		case copyErr != nil:
			jsonError(w, http.StatusBadRequest, "upload interrupted")
		default:
			jsonError(w, http.StatusInternalServerError, "failed to write file")
		}
		return
	}

	dstPath := filepath.Join(h.attachmentsDir, storedName)
	if err := os.Rename(tmpPath, dstPath); err != nil {
		os.Remove(tmpPath)
		jsonError(w, http.StatusInternalServerError, "failed to store file")
		return
	}

	if _, err := h.db.Exec(
		`INSERT INTO attachments (id, note_id, user_id, stored_name, original_name, mime_type, size)
		 VALUES (?,?,?,?,?,?,?)`,
		attID, noteID, userID, storedName, filename, mimeType, written,
	); err != nil {
		os.Remove(dstPath)
		jsonError(w, http.StatusInternalServerError, "failed to save attachment record")
		return
	}

	var att models.Attachment
	if err := h.db.Get(&att, `SELECT * FROM attachments WHERE id=?`, attID); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to fetch attachment")
		return
	}
	jsonResponse(w, http.StatusCreated, att.ToResponse())
}

// ownsNote writes 404 (also for other users' notes, so existence is not
// leaked) or 500, and returns false, unless userID owns noteID.
func (h *AttachmentsHandler) ownsNote(w http.ResponseWriter, userID, noteID string) bool {
	var one int
	err := h.db.Get(&one, `SELECT 1 FROM notes WHERE id=? AND user_id=?`, noteID, userID)
	if errors.Is(err, sql.ErrNoRows) {
		jsonError(w, http.StatusNotFound, "note not found")
		return false
	}
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "database error")
		return false
	}
	return true
}

func nextFilePart(mr *multipart.Reader) (*multipart.Part, error) {
	for {
		p, err := mr.NextPart()
		if err != nil {
			return nil, err
		}
		if p.FormName() == "file" && p.FileName() != "" {
			return p, nil
		}
		p.Close()
	}
}

// sanitizeFilename keeps only the base name, drops control characters and
// caps the length. The result is display/download metadata only, never a path.
func sanitizeFilename(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, name)
	if name == "" || name == "." || name == "/" {
		return "file"
	}
	if utf8.RuneCountInString(name) > 255 {
		name = string([]rune(name)[:255])
	}
	return name
}

func detectMimeType(declared, filename string) string {
	if declared != "" && declared != "application/octet-stream" {
		if _, _, err := mime.ParseMediaType(declared); err == nil {
			return declared
		}
	}
	if t := mime.TypeByExtension(filepath.Ext(filename)); t != "" {
		return t
	}
	return "application/octet-stream"
}
```

In `List` sostituire il blocco "Verify note ownership" (da `var ownerID string` fino alla chiusura di `if ownerID != userID {...}`) con:

```go
	if !h.ownsNote(w, userID, noteID) {
		return
	}
```

- [ ] **Step 7: Eseguire i test**

Run: `TEST`
Expected: tutti `ok`.

- [ ] **Step 8: Commit**

```bash
git add backend
git commit -m "fix(attachments): stream uploads to disk with size limit; JSON-only request timeout"
```

---

### Task 4.2: Download sicuro con Range

**Files:**
- Modify: `backend/handlers/attachments.go` (`Serve`, `Delete`)
- Test: `backend/server/attachments_test.go`

- [ ] **Step 1: Scrivere i test che falliscono**

Aggiungere a `attachments_test.go` (import aggiuntivo `"mime"`):

```go
func uploadOne(t *testing.T, env *testenv.Env, s testenv.Session, name, ct string, data []byte) attResp {
	t.Helper()
	note := env.CreateNote(s, "n")
	resp := env.Upload(s, note, name, ct, data)
	env.ExpectStatus(resp, http.StatusCreated)
	return testenv.Decode[attResp](t, resp)
}

func TestServeSupportsRange(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	att := uploadOne(t, env, s, "a.mp3", "audio/mpeg", []byte("0123456789"))

	resp := env.Do("GET", "/api/attachments/"+att.ID+"/content", nil,
		testenv.WithToken(s.AccessToken), testenv.WithHeader("Range", "bytes=2-5"))
	env.ExpectStatus(resp, http.StatusPartialContent)
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "2345" {
		t.Fatalf("range body=%q", body)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "audio/mpeg" {
		t.Fatalf("content-type=%q", ct)
	}
}

func TestServeNeutralisesActiveContentTypes(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	for _, ct := range []string{"image/svg+xml", "text/html", "application/javascript"} {
		att := uploadOne(t, env, s, "x", ct, []byte("<script>alert(1)</script>"))
		resp := env.Do("GET", "/api/attachments/"+att.ID+"/content", nil, testenv.WithToken(s.AccessToken))
		if got := resp.Header.Get("Content-Type"); got != "application/octet-stream" {
			t.Errorf("%s served as %q", ct, got)
		}
	}
}

func TestServeContentDispositionIsEscaped(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	name := `evil"; filename="x.html.txt`
	att := uploadOne(t, env, s, name, "text/plain", []byte("x"))

	resp := env.Do("GET", "/api/attachments/"+att.ID+"/content", nil, testenv.WithToken(s.AccessToken))
	disp, params, err := mime.ParseMediaType(resp.Header.Get("Content-Disposition"))
	if err != nil || disp != "attachment" || params["filename"] != name {
		t.Fatalf("disp=%q params=%v err=%v", disp, params, err)
	}
}

func TestForeignAttachmentIs404(t *testing.T) {
	env := testenv.New(t)
	admin := env.SetupAdmin()
	bob := env.CreateUser(admin, "bob")
	att := uploadOne(t, env, admin, "a.txt", "text/plain", []byte("x"))
	env.ExpectStatus(env.Do("GET", "/api/attachments/"+att.ID+"/content", nil, testenv.WithToken(bob.AccessToken)), http.StatusNotFound)
	env.ExpectStatus(env.Do("DELETE", "/api/attachments/"+att.ID, nil, testenv.WithToken(bob.AccessToken)), http.StatusNotFound)
}
```

- [ ] **Step 2: Eseguire per vederli fallire**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./server/ -run 'Serve|Foreign' 2>&1 | grep -E 'want|served|disp|FAIL|ok'`
Expected: FAIL `status 200, want 206`; `image/svg+xml served as "image/svg+xml"`; Content-Disposition non parsabile; `status 403, want 404`.

- [ ] **Step 3: Implementare**

Aggiungere in `backend/handlers/attachments.go`:

```go
// inlineSafeTypes are served with their real type. Anything else, including
// HTML, SVG and JavaScript, is served as application/octet-stream.
var inlineSafeTypes = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true, "image/avif": true,
	"audio/mpeg": true, "audio/ogg": true, "audio/wav": true, "audio/webm": true, "audio/mp4": true, "audio/aac": true,
	"video/mp4": true, "video/webm": true,
	"application/pdf": true, "text/plain": true,
}

func safeContentType(stored string) string {
	base, _, err := mime.ParseMediaType(stored)
	if err != nil || !inlineSafeTypes[base] {
		return "application/octet-stream"
	}
	return base
}

func contentDisposition(filename string) string {
	if v := mime.FormatMediaType("attachment", map[string]string{"filename": filename}); v != "" {
		return v
	}
	return "attachment"
}

// loadOwned fetches an attachment owned by userID, writing 404/500 otherwise.
func (h *AttachmentsHandler) loadOwned(w http.ResponseWriter, userID, attID string) (*models.Attachment, bool) {
	var att models.Attachment
	err := h.db.Get(&att, `SELECT * FROM attachments WHERE id=? AND user_id=?`, attID, userID)
	if errors.Is(err, sql.ErrNoRows) {
		jsonError(w, http.StatusNotFound, "attachment not found")
		return nil, false
	}
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "database error")
		return nil, false
	}
	return &att, true
}
```

Sostituire `Serve` con:

```go
// GET /api/attachments/{id}/content — supports Range, If-Modified-Since.
func (h *AttachmentsHandler) Serve(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	att, ok := h.loadOwned(w, userID, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	f, err := os.Open(filepath.Join(h.attachmentsDir, att.StoredName))
	if err != nil {
		jsonError(w, http.StatusNotFound, "file not found")
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", safeContentType(att.MimeType))
	w.Header().Set("Content-Disposition", contentDisposition(att.OriginalName))
	w.Header().Set("Cache-Control", "private, no-cache")
	http.ServeContent(w, r, "", att.CreatedAt, f)
}
```

Sostituire `Delete` con (prima la riga nel DB, poi il file: se il DB fallisce il file resta e il record resta coerente):

```go
// DELETE /api/attachments/{id}
func (h *AttachmentsHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	att, ok := h.loadOwned(w, userID, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	if _, err := h.db.Exec(`DELETE FROM attachments WHERE id=? AND user_id=?`, att.ID, userID); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to delete attachment record")
		return
	}
	removeStoredFiles(h.attachmentsDir, []string{att.StoredName})
	jsonResponse(w, http.StatusOK, map[string]string{"message": "attachment deleted"})
}
```

Creare `backend/handlers/files.go`:

```go
package handlers

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
)

// removeStoredFiles deletes attachment files. Failures are logged, not fatal:
// the startup sweep (database.SweepOrphanAttachments) removes leftovers.
func removeStoredFiles(dir string, names []string) {
	for _, n := range names {
		if err := os.Remove(filepath.Join(dir, n)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Printf("remove attachment file %s: %v", n, err)
		}
	}
}
```

- [ ] **Step 4: Eseguire i test**

Run: `TEST`
Expected: tutti `ok`.

- [ ] **Step 5: Commit**

```bash
git add backend
git commit -m "fix(attachments): ServeContent with Range, safe Content-Type/Disposition, 404 for foreign ids"
```

---

### Task 4.3: Nessun file orfano

**Files:**
- Modify: `backend/handlers/notes.go` (`Delete`, struct e costruttore)
- Modify: `backend/handlers/admin.go` (`DeleteUser`, struct e costruttore)
- Modify: `backend/server/router.go` (due costruttori)
- Modify: `backend/database/maintenance.go`
- Modify: `backend/main.go`
- Test: `backend/server/attachments_test.go`, `backend/database/maintenance_test.go`

- [ ] **Step 1: Scrivere i test che falliscono**

In `attachments_test.go`:

```go
func countFiles(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func TestDeletingNoteRemovesFiles(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	note := env.CreateNote(s, "n")
	env.ExpectStatus(env.Upload(s, note, "a.txt", "text/plain", []byte("a")), http.StatusCreated)
	if countFiles(t, env.Cfg.AttachmentsDir) != 1 {
		t.Fatal("expected 1 file")
	}
	env.ExpectStatus(env.Do("DELETE", "/api/notes/"+note, nil, testenv.WithToken(s.AccessToken)), http.StatusOK)
	if n := countFiles(t, env.Cfg.AttachmentsDir); n != 0 {
		t.Fatalf("%d orphan files", n)
	}
}

func TestDeletingUserRemovesFiles(t *testing.T) {
	env := testenv.New(t)
	admin := env.SetupAdmin()
	bob := env.CreateUser(admin, "bob")
	note := env.CreateNote(bob, "n")
	env.ExpectStatus(env.Upload(bob, note, "a.txt", "text/plain", []byte("a")), http.StatusCreated)
	env.ExpectStatus(env.Do("DELETE", "/api/admin/users/"+bob.UserID, nil, testenv.WithToken(admin.AccessToken)), http.StatusOK)
	if n := countFiles(t, env.Cfg.AttachmentsDir); n != 0 {
		t.Fatalf("%d orphan files", n)
	}
}
```

In `backend/database/maintenance_test.go` (import aggiuntivi `"os"`, `"strings"`, `"time"`):

```go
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
```

- [ ] **Step 2: Eseguire per vederli fallire**

Run: `TEST`
Expected: `undefined: SweepOrphanAttachments`. Dopo averlo implementato, i test HTTP falliscono con `1 orphan files`.

- [ ] **Step 3: Scansione degli orfani** (`backend/database/maintenance.go`)

Aggiungere gli import `"errors"`, `"io/fs"`, `"os"`, `"path/filepath"`, `"regexp"`, `"strings"`, `"time"` e:

```go
// storedNameRe matches names generated by the upload handler: 32 random bytes
// in base64url (43 chars), optionally followed by the extension legacy uploads kept.
// Files not matching it are never deleted, even if ATTACHMENTS_DIR is misconfigured.
var storedNameRe = regexp.MustCompile(`^[A-Za-z0-9_-]{43}(\.[A-Za-z0-9]{1,16})?$`)

// SweepOrphanAttachments deletes files in dir that no attachment row
// references, plus ".upload-*" temp files older than one hour. It returns
// the number of files removed. Run it before the server starts accepting requests.
func SweepOrphanAttachments(db *sqlx.DB, dir string) (int, error) {
	var names []string
	if err := db.Select(&names, `SELECT stored_name FROM attachments`); err != nil {
		return 0, err
	}
	known := make(map[string]struct{}, len(names))
	for _, n := range names {
		known[n] = struct{}{}
	}

	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}

	removed := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		switch {
		case strings.HasPrefix(name, ".upload-"):
			info, err := e.Info()
			if err != nil || time.Since(info.ModTime()) < time.Hour {
				continue
			}
		case storedNameRe.MatchString(name):
			if _, ok := known[name]; ok {
				continue
			}
		default:
			continue
		}
		if err := os.Remove(filepath.Join(dir, name)); err == nil {
			removed++
		}
	}
	return removed, nil
}
```

In `backend/main.go`, subito dopo `log.Println("database ready:", cfg.DatabasePath)`:

```go
	if n, err := database.SweepOrphanAttachments(db, cfg.AttachmentsDir); err != nil {
		log.Printf("attachment sweep: %v", err)
	} else if n > 0 {
		log.Printf("removed %d orphan attachment files", n)
	}
```

- [ ] **Step 4: Cancellazione delle note**

In `backend/handlers/notes.go`:

```go
type NotesHandler struct {
	db             *sqlx.DB
	vault          *vault.Service
	attachmentsDir string
}

func NewNotesHandler(db *sqlx.DB, v *vault.Service, attachmentsDir string) *NotesHandler {
	return &NotesHandler{db: db, vault: v, attachmentsDir: attachmentsDir}
}
```

Sostituire `Delete` con:

```go
func (h *NotesHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	noteID := chi.URLParam(r, "id")

	var stored []string
	if err := h.db.Select(&stored,
		`SELECT stored_name FROM attachments WHERE note_id=? AND user_id=?`, noteID, userID,
	); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to delete note")
		return
	}
	res, err := h.db.Exec(`DELETE FROM notes WHERE id=? AND user_id=?`, noteID, userID)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to delete note")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		jsonError(w, http.StatusNotFound, "note not found")
		return
	}
	removeStoredFiles(h.attachmentsDir, stored) // rows went with ON DELETE CASCADE
	jsonResponse(w, http.StatusOK, map[string]string{"message": "note deleted"})
}
```

- [ ] **Step 5: Cancellazione degli utenti**

In `backend/handlers/admin.go`:

```go
type AdminHandler struct {
	db             *sqlx.DB
	attachmentsDir string
}

func NewAdminHandler(db *sqlx.DB, attachmentsDir string) *AdminHandler {
	return &AdminHandler{db: db, attachmentsDir: attachmentsDir}
}
```

In `DeleteUser` sostituire il blocco `if _, err := h.db.Exec(`DELETE FROM users WHERE id=?`, targetID); ...` fino alla risposta finale con:

```go
	var stored []string
	if err := h.db.Select(&stored, `SELECT stored_name FROM attachments WHERE user_id=?`, targetID); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to delete user")
		return
	}
	if _, err := h.db.Exec(`DELETE FROM users WHERE id=?`, targetID); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to delete user")
		return
	}
	removeStoredFiles(h.attachmentsDir, stored)
	jsonResponse(w, http.StatusOK, map[string]string{"message": "user deleted"})
```

- [ ] **Step 6: Costruttori nel router**

In `backend/server/router.go`:

```go
	notesHandler := handlers.NewNotesHandler(db, vaultSvc, cfg.AttachmentsDir)
	adminHandler := handlers.NewAdminHandler(db, cfg.AttachmentsDir)
```

- [ ] **Step 7: Eseguire i test**

Run: `TEST`
Expected: tutti `ok`.

- [ ] **Step 8: Verifica sul DB di sviluppo**

Run: `./restart.sh && grep -E 'orphan|sweep' /tmp/keepcrumb-backend.log`
Expected: `removed N orphan attachment files` se c'erano orfani dalle versioni precedenti, altrimenti nessuna riga.

- [ ] **Step 9: Commit**

```bash
git add backend
git commit -m "fix(attachments): delete files with notes/users; sweep orphans at startup"
```

---

### Task 4.4: Tag solo dell'utente, in transazione

**Files:**
- Modify: `backend/handlers/notes.go` (`setNoteTags` e i due chiamanti)
- Test: `backend/server/data_test.go`

- [ ] **Step 1: Scrivere il test che fallisce** `backend/server/data_test.go`

```go
package server_test

import (
	"net/http"
	"testing"

	"keepcrumb/backend/internal/testenv"
)

type tagResp struct {
	ID string `json:"id"`
}

type noteWithTags struct {
	ID   string    `json:"id"`
	Tags []tagResp `json:"tags"`
}

func TestCannotAttachForeignTags(t *testing.T) {
	env := testenv.New(t)
	admin := env.SetupAdmin()
	bob := env.CreateUser(admin, "bob")

	resp := env.Do("POST", "/api/tags", map[string]string{"name": "private-admin-tag"}, testenv.WithToken(admin.AccessToken))
	env.ExpectStatus(resp, http.StatusCreated)
	adminTag := testenv.Decode[tagResp](t, resp)

	resp = env.Do("POST", "/api/notes", map[string]any{
		"title": "bob", "body": "", "tags": []string{adminTag.ID},
	}, testenv.WithToken(bob.AccessToken))
	env.ExpectStatus(resp, http.StatusCreated)
	if n := testenv.Decode[noteWithTags](t, resp); len(n.Tags) != 0 {
		t.Fatalf("foreign tag attached: %+v", n.Tags)
	}
}
```

- [ ] **Step 2: Eseguire per vederlo fallire**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./server/ -run ForeignTags 2>&1 | grep -E 'foreign|ok|FAIL'`
Expected: FAIL `foreign tag attached`.

- [ ] **Step 3: Implementare**

Sostituire `setNoteTags` in `backend/handlers/notes.go`:

```go
// setNoteTags replaces the note's tags atomically. Tag IDs that do not
// belong to userID are silently ignored.
func (h *NotesHandler) setNoteTags(userID, noteID string, tagIDs []string) error {
	tx, err := h.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.Exec(`DELETE FROM note_tags WHERE note_id=?`, noteID); err != nil {
		return err
	}
	for _, tagID := range tagIDs {
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO note_tags (note_id, tag_id)
			 SELECT ?, id FROM tags WHERE id=? AND user_id=?`,
			noteID, tagID, userID,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}
```

In `Create` sostituire `_ = h.setNoteTags(id, *req.Tags)` con:

```go
		if err := h.setNoteTags(userID, id, *req.Tags); err != nil {
			jsonError(w, http.StatusInternalServerError, "failed to save tags")
			return
		}
```

In `Update` sostituire `_ = h.setNoteTags(noteID, *req.Tags)` con lo stesso blocco, usando `noteID` al posto di `id`.

- [ ] **Step 4: Eseguire i test**

Run: `TEST`
Expected: tutti `ok`.

- [ ] **Step 5: Commit**

```bash
git add backend
git commit -m "fix(notes): only attach tags owned by the user, in a transaction"
```

---

### Task 4.5: Limiti su titolo, colore e tag

Il colore finisce in uno `style` inline in `NoteCard.svelte:45-46`: un valore come `#000; background:url(...)` inietta CSS.

**Files:**
- Create: `backend/handlers/validation.go`
- Modify: `backend/handlers/notes.go` (`Create`, `Update`)
- Modify: `backend/handlers/tags.go` (`Create`, `Update`)
- Test: `backend/server/data_test.go`

- [ ] **Step 1: Scrivere i test che falliscono**

Aggiungere a `data_test.go` (import `"strings"`):

```go
func TestNoteAndTagInputLimits(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	tok := testenv.WithToken(s.AccessToken)

	cases := []struct {
		name   string
		method string
		path   string
		body   map[string]any
		want   int
	}{
		{"css injection in color", "POST", "/api/notes", map[string]any{"title": "t", "color": "#000; background:url(//evil)"}, 422},
		{"unknown color", "POST", "/api/notes", map[string]any{"title": "t", "color": "red"}, 422},
		{"title too long", "POST", "/api/notes", map[string]any{"title": strings.Repeat("a", 501)}, 422},
		{"palette color ok", "POST", "/api/notes", map[string]any{"title": "t", "color": "yellow"}, 201},
		{"hex color ok", "POST", "/api/notes", map[string]any{"title": "t", "color": "#a1B2c3"}, 201},
		{"tag name too long", "POST", "/api/tags", map[string]any{"name": strings.Repeat("a", 65)}, 422},
		{"tag emoji too long", "POST", "/api/tags", map[string]any{"name": "x", "emoji": strings.Repeat("😀", 10)}, 422},
		{"tag ok", "POST", "/api/tags", map[string]any{"name": "ok", "emoji": "😀"}, 201},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			env.ExpectStatus(env.Do(c.method, c.path, c.body, tok), c.want)
		})
	}

	id := env.CreateNote(s, "n")
	env.ExpectStatus(env.Do("PUT", "/api/notes/"+id, map[string]any{"color": "url(x)"}, tok), 422)
}
```

- [ ] **Step 2: Eseguire per vederlo fallire**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./server/ -run InputLimits 2>&1 | grep -E 'want|ok|FAIL'`
Expected: FAIL `status 201, want 422`.

- [ ] **Step 3: Implementare** `backend/handlers/validation.go`

```go
package handlers

import (
	"errors"
	"regexp"
	"unicode/utf8"
)

const (
	maxTitleRunes   = 500
	maxTagNameRunes = 64
	maxEmojiBytes   = 32
)

// noteColorRe allows the palette used by the web and mobile clients, plus
// plain hex colours. Anything else could inject CSS into the card's style attribute.
var noteColorRe = regexp.MustCompile(`^(|yellow|blue|green|pink|purple|#[0-9a-fA-F]{3}|#[0-9a-fA-F]{6})$`)

func validateNoteTitle(title string) error {
	if utf8.RuneCountInString(title) > maxTitleRunes {
		return errors.New("title must be at most 500 characters")
	}
	return nil
}

func validateNoteColor(color string) error {
	if !noteColorRe.MatchString(color) {
		return errors.New("invalid color")
	}
	return nil
}

func validateTag(name, emoji string) error {
	if utf8.RuneCountInString(name) > maxTagNameRunes {
		return errors.New("tag name must be at most 64 characters")
	}
	if len(emoji) > maxEmojiBytes {
		return errors.New("emoji too long")
	}
	return nil
}
```

In `notes.go`, `Create`, subito dopo `req.Title = strings.TrimSpace(req.Title)`:

```go
	if err := validateNoteTitle(req.Title); err != nil {
		jsonError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := validateNoteColor(req.Color); err != nil {
		jsonError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
```

In `Update` sostituire i blocchi `if req.Title != nil {...}` e `if req.Color != nil {...}` con:

```go
	if req.Title != nil {
		note.Title = strings.TrimSpace(*req.Title)
		if err := validateNoteTitle(note.Title); err != nil {
			jsonError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
	}
	if req.Color != nil {
		if err := validateNoteColor(*req.Color); err != nil {
			jsonError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		note.Color = *req.Color
	}
```

In `tags.go`, `Create`, subito dopo il controllo `if req.Name == ""`:

```go
	if err := validateTag(req.Name, req.Emoji); err != nil {
		jsonError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
```

In `tags.go`, `Update`, subito dopo `if req.Emoji != nil { tag.Emoji = *req.Emoji }`:

```go
	if err := validateTag(tag.Name, tag.Emoji); err != nil {
		jsonError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
```

- [ ] **Step 4: Verificare i dati esistenti**

Run: `sqlite3 backend/keepcrumb.db "SELECT DISTINCT color FROM notes"`
Expected: solo valori della palette (`''`, `yellow`, `blue`, `green`, `pink`, `purple`) o hex. Se compare altro, decidere se correggerlo con `UPDATE notes SET color='' WHERE color NOT IN (...)` prima del rilascio: altrimenti quelle note non si potranno aggiornare cambiando il colore.

- [ ] **Step 5: Eseguire i test**

Run: `TEST`
Expected: tutti `ok`.

- [ ] **Step 6: Commit**

```bash
git add backend
git commit -m "fix(validation): bound note title, whitelist colors, bound tag name/emoji"
```

---

## Verifica di fine fase

- [ ] `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test -race ./...`: tutto verde.
- [ ] Manuale (`./restart.sh`): allegare un'immagine (anteprima OK), un audio (play e **seek** OK), un file `.html` (si scarica, non si apre); cancellare la nota e verificare che `backend/attachments/` non contenga più quei file.
- [ ] Upload di un file da 60 MB: errore `file too large` e nessun picco di RAM sul processo (`ps -o rss= -p $(pgrep keepcrumb-backend)` resta sotto ~100 MB).
