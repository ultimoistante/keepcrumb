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
