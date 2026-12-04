package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jmoiron/sqlx"
	"keepcrumb/backend/middleware"
	"keepcrumb/backend/models"
	"keepcrumb/backend/utils"
	"keepcrumb/backend/vault"
)

// noteColumns is shared by every query that loads a models.Note.
// attachment_count is a correlated subquery (uses idx_attachments_note),
// so no GROUP BY is needed and the ORDER BY can be served by an index.
const noteColumns = `n.id, n.user_id, n.title, n.body, n.is_secret, n.body_nonce, n.enc_version,
	n.is_pinned, n.color, n.background, n.created_at, n.updated_at,
	(SELECT COUNT(*) FROM attachments a WHERE a.note_id = n.id) AS attachment_count`

const listNotesQuery = `SELECT ` + noteColumns + `
	FROM notes n
	WHERE n.user_id=?
	ORDER BY n.is_pinned DESC, n.updated_at DESC`

const getNoteQuery = `SELECT ` + noteColumns + `
	FROM notes n
	WHERE n.id=? AND n.user_id=?`

type NotesHandler struct {
	db             *sqlx.DB
	vault          *vault.Service
	attachmentsDir string
}

func NewNotesHandler(db *sqlx.DB, v *vault.Service, attachmentsDir string) *NotesHandler {
	return &NotesHandler{db: db, vault: v, attachmentsDir: attachmentsDir}
}

// ── List notes ────────────────────────────────────────────────────────────────

func (h *NotesHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())

	var notes []models.Note
	if err := h.db.Select(&notes, listNotesQuery, userID); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to fetch notes")
		return
	}

	// Batch-fetch tags for all notes
	type noteTagRow struct {
		NoteID string `db:"note_id"`
		ID     string `db:"id"`
		Name   string `db:"name"`
		Emoji  string `db:"emoji"`
	}
	tagMap := make(map[string][]models.TagPublic)
	if len(notes) > 0 {
		noteIDs := make([]string, len(notes))
		for i, n := range notes {
			noteIDs[i] = n.ID
		}
		q, args, _ := sqlx.In(
			`SELECT nt.note_id, t.id, t.name, t.emoji FROM note_tags nt JOIN tags t ON t.id=nt.tag_id WHERE nt.note_id IN (?)`,
			noteIDs,
		)
		q = h.db.Rebind(q)
		var tagRows []noteTagRow
		if err := h.db.Select(&tagRows, q, args...); err == nil {
			for _, row := range tagRows {
				tagMap[row.NoteID] = append(tagMap[row.NoteID], models.TagPublic{ID: row.ID, Name: row.Name, Emoji: row.Emoji})
			}
		}
	}
	result := make([]models.NoteResponse, len(notes))
	for i, n := range notes {
		result[i] = n.ToResponse(nil, tagMap[n.ID]) // secret notes: body=nil
	}
	jsonResponse(w, http.StatusOK, result)
}

// ── Get single note ───────────────────────────────────────────────────────────

func (h *NotesHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	noteID := chi.URLParam(r, "id")

	note, err := h.getNote(noteID, userID)
	if errors.Is(err, sql.ErrNoRows) {
		jsonError(w, http.StatusNotFound, "note not found")
		return
	}
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "database error")
		return
	}

	jsonResponse(w, http.StatusOK, note.ToResponse(nil, h.getNoteTags(note.ID)))
}

// ── Create note ───────────────────────────────────────────────────────────────

type createNoteRequest struct {
	Title      string    `json:"title"`
	Body       string    `json:"body"`
	IsSecret   bool      `json:"is_secret"`
	Credential string    `json:"credential"` // required when is_secret=true
	Color      string    `json:"color"`
	Background string    `json:"background"`
	Tags       *[]string `json:"tags"` // optional list of tag IDs
}

func (h *NotesHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	var req createNoteRequest
	if err := decodeJSON(r, &req); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	req.Title = strings.TrimSpace(req.Title)
	if err := validateNoteTitle(req.Title); err != nil {
		jsonError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := validateNoteColor(req.Color); err != nil {
		jsonError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	if err := validateNoteBackground(req.Background); err != nil {
		jsonError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	id, err := utils.RandomID(16)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to generate id")
		return
	}

	body := req.Body
	var bodyNonce *string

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
		`INSERT INTO notes (id, user_id, title, body, is_secret, body_nonce, color, background, enc_version)
		 VALUES (?,?,?,?,?,?,?,?,?)`,
		id, userID, req.Title, body, req.IsSecret, bodyNonce, req.Color, req.Background, encVersionDEK,
	)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to create note")
		return
	}

	if req.Tags != nil {
		if err := h.setNoteTags(userID, id, *req.Tags); err != nil {
			jsonError(w, http.StatusInternalServerError, "failed to save tags")
			return
		}
	}

	note, _ := h.getNote(id, userID)
	jsonResponse(w, http.StatusCreated, note.ToResponse(nil, h.getNoteTags(id)))
}

// ── Update note ───────────────────────────────────────────────────────────────

type updateNoteRequest struct {
	Title      *string   `json:"title"`
	Body       *string   `json:"body"`
	IsSecret   *bool     `json:"is_secret"`
	Credential string    `json:"credential"` // required when changing secret body or toggling is_secret
	IsPinned   *bool     `json:"is_pinned"`
	Color      *string   `json:"color"`
	Background *string   `json:"background"`
	Tags       *[]string `json:"tags"` // optional list of tag IDs; nil means no change
}

func (h *NotesHandler) Update(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	noteID := chi.URLParam(r, "id")

	note, err := h.getNote(noteID, userID)
	if errors.Is(err, sql.ErrNoRows) {
		jsonError(w, http.StatusNotFound, "note not found")
		return
	}
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "database error")
		return
	}

	var req updateNoteRequest
	if err := decodeJSON(r, &req); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid request body")
		return
	}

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
	if req.Background != nil {
		if err := validateNoteBackground(*req.Background); err != nil {
			jsonError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		note.Background = *req.Background
	}
	if req.IsPinned != nil {
		note.IsPinned = *req.IsPinned
	}

	wasSecret := note.IsSecret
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
			// An edit sent along with the toggle wins. An empty body is ignored:
			// a client that never unlocked the note must not wipe it.
			if req.Body != nil && *req.Body != "" {
				plain = *req.Body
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

	now := time.Now().UTC().Format(time.RFC3339)
	// Body columns are written only when this request changes them, so a
	// metadata update can never put back a stale ciphertext.
	set := `title=?, is_pinned=?, color=?, background=?, updated_at=?`
	args := []any{note.Title, note.IsPinned, note.Color, note.Background, now}
	toggled := req.IsSecret != nil && *req.IsSecret != wasSecret
	if toggled || req.Body != nil {
		set += `, body=?, body_nonce=?, is_secret=?, enc_version=?`
		args = append(args, note.Body, note.BodyNonce, note.IsSecret, note.EncVersion)
	}
	_, err = h.db.Exec(`UPDATE notes SET `+set+` WHERE id=? AND user_id=?`, append(args, noteID, userID)...)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to update note")
		return
	}

	if req.Tags != nil {
		if err := h.setNoteTags(userID, noteID, *req.Tags); err != nil {
			jsonError(w, http.StatusInternalServerError, "failed to save tags")
			return
		}
	}

	updated, _ := h.getNote(noteID, userID)
	jsonResponse(w, http.StatusOK, updated.ToResponse(nil, h.getNoteTags(noteID)))
}

// ── Delete note ───────────────────────────────────────────────────────────────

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

// ── Unlock secret note ────────────────────────────────────────────────────────

type unlockRequest struct {
	Credential string `json:"credential"`
}

func (h *NotesHandler) Unlock(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	noteID := chi.URLParam(r, "id")

	note, err := h.getNote(noteID, userID)
	if errors.Is(err, sql.ErrNoRows) {
		jsonError(w, http.StatusNotFound, "note not found")
		return
	}
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "database error")
		return
	}
	if !note.IsSecret {
		jsonError(w, http.StatusBadRequest, "note is not secret")
		return
	}

	var req unlockRequest
	if err := decodeJSON(r, &req); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid request body")
		return
	}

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
}

// ── helpers ───────────────────────────────────────────────────────────────────

func (h *NotesHandler) getNote(noteID, userID string) (*models.Note, error) {
	var note models.Note
	err := h.db.Get(&note, getNoteQuery, noteID, userID)
	return &note, err
}

// getNoteTags returns the tags associated with a note, never nil.
func (h *NotesHandler) getNoteTags(noteID string) []models.TagPublic {
	var tags []models.TagPublic
	_ = h.db.Select(&tags,
		`SELECT t.id, t.name, t.emoji FROM note_tags nt JOIN tags t ON t.id=nt.tag_id WHERE nt.note_id=? ORDER BY t.name`,
		noteID,
	)
	if tags == nil {
		tags = []models.TagPublic{}
	}
	return tags
}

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

const encVersionDEK = 2

var errOrphanedNote = errors.New("note encrypted with a removed vault credential")

// openVault returns the user's DEK, or writes the error response and returns false.
func (h *NotesHandler) openVault(w http.ResponseWriter, r *http.Request, userID, cred string) ([]byte, bool) {
	if cred == "" {
		jsonError(w, http.StatusUnprocessableEntity, "vault password required")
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
		return "", errOrphanedNote
	}
	return utils.DecryptBodyWithKey(n.Body, *n.BodyNonce, dek)
}

func writeOpenBodyError(w http.ResponseWriter, err error) {
	if errors.Is(err, errOrphanedNote) {
		jsonError(w, http.StatusUnprocessableEntity, "this note was encrypted with a removed PIN or an older vault format and cannot be opened")
		return
	}
	jsonError(w, http.StatusInternalServerError, "failed to decrypt note")
}
