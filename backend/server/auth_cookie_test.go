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
