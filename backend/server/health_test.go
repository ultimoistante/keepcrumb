package server_test

import (
	"net/http"
	"testing"

	"migajas/backend/internal/testenv"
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
