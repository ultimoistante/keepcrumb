package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jmoiron/sqlx"
	"keepcrumb/backend/middleware"
	"keepcrumb/backend/models"
	"keepcrumb/backend/utils"
)

type AdminHandler struct {
	db             *sqlx.DB
	attachmentsDir string
}

func NewAdminHandler(db *sqlx.DB, attachmentsDir string) *AdminHandler {
	return &AdminHandler{db: db, attachmentsDir: attachmentsDir}
}

// requireAdmin looks up the calling user and returns 403 if not admin.
// Returns true if the caller is allowed to proceed, false if the response was already written.
func (h *AdminHandler) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	userID := middleware.UserIDFromContext(r.Context())
	var isAdmin bool
	if err := h.db.QueryRow(`SELECT is_admin FROM users WHERE id=?`, userID).Scan(&isAdmin); err != nil {
		jsonError(w, http.StatusUnauthorized, "user not found")
		return false
	}
	if !isAdmin {
		jsonError(w, http.StatusForbidden, "admin access required")
		return false
	}
	return true
}

// ── List users ────────────────────────────────────────────────────────────────

func (h *AdminHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	if !h.requireAdmin(w, r) {
		return
	}
	var users []models.User
	if err := h.db.Select(&users, `SELECT * FROM users ORDER BY created_at ASC`); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to fetch users")
		return
	}
	result := make([]models.UserPublic, len(users))
	for i, u := range users {
		result[i] = u.Public()
	}
	jsonResponse(w, http.StatusOK, result)
}

// ── Create user ───────────────────────────────────────────────────────────────

type adminCreateUserRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
	IsAdmin  bool   `json:"is_admin"`
}

func (h *AdminHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	if !h.requireAdmin(w, r) {
		return
	}
	var req adminCreateUserRequest
	if err := decodeJSON(r, &req); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))

	if err := validateRegister(registerRequest{
		Username: req.Username,
		Email:    req.Email,
		Password: req.Password,
	}); err != nil {
		jsonError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	hash, err := utils.HashPassword(req.Password)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}
	id, err := utils.RandomID(16)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to generate id")
		return
	}

	_, err = h.db.Exec(
		`INSERT INTO users (id, username, email, password_hash, is_admin) VALUES (?,?,?,?,?)`,
		id, req.Username, req.Email, hash, req.IsAdmin,
	)
	if err != nil {
		if isUniqueConstraintError(err) {
			jsonError(w, http.StatusConflict, "username or email already taken")
			return
		}
		jsonError(w, http.StatusInternalServerError, "failed to create user")
		return
	}

	var newUser models.User
	if err := h.db.Get(&newUser, `SELECT * FROM users WHERE id=?`, id); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to fetch created user")
		return
	}
	jsonResponse(w, http.StatusCreated, newUser.Public())
}

// ── Update user ───────────────────────────────────────────────────────────────

type adminUpdateUserRequest struct {
	Username *string `json:"username"`
	Email    *string `json:"email"`
	Password *string `json:"password"`
	IsAdmin  *bool   `json:"is_admin"`
}

func (h *AdminHandler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	if !h.requireAdmin(w, r) {
		return
	}
	targetID := chi.URLParam(r, "id")

	var target models.User
	if err := h.db.Get(&target, `SELECT * FROM users WHERE id=?`, targetID); errors.Is(err, sql.ErrNoRows) {
		jsonError(w, http.StatusNotFound, "user not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "database error")
		return
	}

	var req adminUpdateUserRequest
	if err := decodeJSON(r, &req); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid request body")
		return
	}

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
	wasAdmin := target.IsAdmin
	if req.IsAdmin != nil {
		target.IsAdmin = *req.IsAdmin
	}

	passwordChanged := req.Password != nil && *req.Password != ""
	newHash := target.PasswordHash
	if passwordChanged {
		if err := validatePassword(*req.Password); err != nil {
			jsonError(w, http.StatusUnprocessableEntity, err.Error())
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

	// Checked inside the transaction so two concurrent demotions cannot both pass.
	if wasAdmin && !target.IsAdmin {
		if ok, err := hasOtherAdmin(tx, targetID); err != nil {
			jsonError(w, http.StatusInternalServerError, "database error")
			return
		} else if !ok {
			jsonError(w, http.StatusConflict, "cannot remove admin rights from the last admin")
			return
		}
	}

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

// ── Settings ──────────────────────────────────────────────────────────────────

type adminSettingsResponse struct {
	AllowSelfRegistration bool `json:"allow_self_registration"`
}

func (h *AdminHandler) GetSettings(w http.ResponseWriter, r *http.Request) {
	if !h.requireAdmin(w, r) {
		return
	}
	jsonResponse(w, http.StatusOK, adminSettingsResponse{
		AllowSelfRegistration: AllowSelfRegistration(h.db),
	})
}

type updateSelfRegistrationRequest struct {
	Enabled bool `json:"enabled"`
}

func (h *AdminHandler) UpdateSelfRegistration(w http.ResponseWriter, r *http.Request) {
	if !h.requireAdmin(w, r) {
		return
	}
	var req updateSelfRegistrationRequest
	if err := decodeJSON(r, &req); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	val := "false"
	if req.Enabled {
		val = "true"
	}
	_, err := h.db.Exec(
		`INSERT INTO settings (key, value) VALUES ('allow_self_registration', ?)
		 ON CONFLICT(key) DO UPDATE SET value=excluded.value`,
		val,
	)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to update setting")
		return
	}
	jsonResponse(w, http.StatusOK, adminSettingsResponse{AllowSelfRegistration: req.Enabled})
}

// ── Delete user ───────────────────────────────────────────────────────────────

func (h *AdminHandler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	callerID := middleware.UserIDFromContext(r.Context())
	if !h.requireAdmin(w, r) {
		return
	}
	targetID := chi.URLParam(r, "id")
	if targetID == callerID {
		jsonError(w, http.StatusBadRequest, "cannot delete your own account")
		return
	}

	var exists bool
	if err := h.db.QueryRow(`SELECT COUNT(*)>0 FROM users WHERE id=?`, targetID).Scan(&exists); err != nil || !exists {
		jsonError(w, http.StatusNotFound, "user not found")
		return
	}

	tx, err := h.db.Beginx()
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback() //nolint:errcheck

	if ok, err := hasOtherAdmin(tx, targetID); err != nil {
		jsonError(w, http.StatusInternalServerError, "database error")
		return
	} else if !ok {
		jsonError(w, http.StatusConflict, "cannot delete the last admin")
		return
	}
	var stored []string
	if err := tx.Select(&stored, `SELECT stored_name FROM attachments WHERE user_id=?`, targetID); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to delete user")
		return
	}
	if _, err := tx.Exec(`DELETE FROM users WHERE id=?`, targetID); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to delete user")
		return
	}
	if err := tx.Commit(); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to delete user")
		return
	}
	removeStoredFiles(h.attachmentsDir, stored)
	jsonResponse(w, http.StatusOK, map[string]string{"message": "user deleted"})
}

// hasOtherAdmin reports whether an admin other than userID exists.
func hasOtherAdmin(q sqlx.Queryer, userID string) (bool, error) {
	var n int
	err := sqlx.Get(q, &n, `SELECT COUNT(*) FROM users WHERE is_admin=1 AND id<>?`, userID)
	return n > 0, err
}
