package handlers

import (
	"database/sql"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jmoiron/sqlx"

	"keepcrumb/backend/middleware"
	"keepcrumb/backend/models"
	"keepcrumb/backend/utils"
)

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

// ── Upload ────────────────────────────────────────────────────────────────────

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

// ── List ──────────────────────────────────────────────────────────────────────

// GET /api/notes/{id}/attachments
func (h *AttachmentsHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	noteID := chi.URLParam(r, "id")

	if !h.ownsNote(w, userID, noteID) {
		return
	}

	var atts []models.Attachment
	if err := h.db.Select(&atts,
		`SELECT * FROM attachments WHERE note_id=? ORDER BY created_at ASC`, noteID,
	); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to fetch attachments")
		return
	}

	result := make([]models.AttachmentResponse, len(atts))
	for i, a := range atts {
		result[i] = a.ToResponse()
	}
	jsonResponse(w, http.StatusOK, result)
}

// ── Delete ────────────────────────────────────────────────────────────────────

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

// ── Serve ─────────────────────────────────────────────────────────────────────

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

// ── helpers ───────────────────────────────────────────────────────────────────

// inlineSafeTypes are served with their real type. Anything else, including
// HTML, SVG and JavaScript, is served as application/octet-stream.
var inlineSafeTypes = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true, "image/avif": true,
	"audio/mpeg": true, "audio/ogg": true, "audio/wav": true, "audio/webm": true, "audio/mp4": true, "audio/aac": true,
	"audio/x-wav": true, "audio/x-m4a": true, "audio/flac": true,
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
