package server_test

import (
	"io"
	"net/http"
	"testing"

	"migajas/backend/internal/testenv"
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
