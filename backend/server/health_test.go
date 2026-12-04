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
