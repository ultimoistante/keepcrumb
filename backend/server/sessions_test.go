package server_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"keepcrumb/backend/internal/testenv"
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

func TestRefreshTokenIsSingleUse(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()

	first := env.Do("POST", "/api/auth/refresh", nil, testenv.WithCookie(s.RefreshCookie))
	env.ExpectStatus(first, http.StatusOK)

	reuse := env.Do("POST", "/api/auth/refresh", nil, testenv.WithCookie(s.RefreshCookie))
	env.ExpectStatus(reuse, http.StatusUnauthorized)
}

func TestRefreshConcurrentReuseOnlyOneWins(t *testing.T) {
	env := testenv.New(t)
	env.SetupAdmin()
	s := env.Login("admin", testenv.DefaultPassword, testenv.WithHeader("X-Client-Type", "capacitor"))

	const n = 8
	results := make(chan int, n)
	for i := 0; i < n; i++ {
		go func() {
			req, _ := http.NewRequest("POST", env.Server.URL+"/api/auth/refresh",
				strings.NewReader(`{"refresh_token":"`+s.RefreshToken+`"}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Client-Type", "capacitor")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				results <- -1
				return
			}
			resp.Body.Close()
			results <- resp.StatusCode
		}()
	}
	ok := 0
	for i := 0; i < n; i++ {
		if <-results == http.StatusOK {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("%d concurrent refreshes succeeded, want exactly 1", ok)
	}
}

func TestExpiredRefreshTokenRejected(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	if _, err := env.DB.Exec(`UPDATE refresh_tokens SET expires_at='2000-01-01T00:00:00Z'`); err != nil {
		t.Fatal(err)
	}
	resp := env.Do("POST", "/api/auth/refresh", nil, testenv.WithCookie(s.RefreshCookie))
	env.ExpectStatus(resp, http.StatusUnauthorized)
}

func TestLogoutRevokesCapacitorToken(t *testing.T) {
	env := testenv.New(t)
	env.SetupAdmin()
	s := env.Login("admin", testenv.DefaultPassword, testenv.WithHeader("X-Client-Type", "capacitor"))

	// No access token: logout must work even after the access token expired.
	resp := env.Do("POST", "/api/auth/logout", map[string]string{"refresh_token": s.RefreshToken})
	env.ExpectStatus(resp, http.StatusOK)

	resp = env.Do("POST", "/api/auth/refresh", map[string]string{"refresh_token": s.RefreshToken},
		testenv.WithHeader("X-Client-Type", "capacitor"))
	env.ExpectStatus(resp, http.StatusUnauthorized)
}

func TestLogoutRevokesWebCookie(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	resp := env.Do("POST", "/api/auth/logout", nil, testenv.WithCookie(s.RefreshCookie))
	env.ExpectStatus(resp, http.StatusOK)
	resp = env.Do("POST", "/api/auth/refresh", nil, testenv.WithCookie(s.RefreshCookie))
	env.ExpectStatus(resp, http.StatusUnauthorized)
}

func TestAdminPasswordChangeRevokesSessions(t *testing.T) {
	env := testenv.New(t)
	admin := env.SetupAdmin()
	bob := env.CreateUser(admin, "bob")

	resp := env.Do("PUT", "/api/admin/users/"+bob.UserID,
		map[string]string{"password": "newpassword1"}, testenv.WithToken(admin.AccessToken))
	env.ExpectStatus(resp, http.StatusOK)

	resp = env.Do("POST", "/api/auth/refresh", nil, testenv.WithCookie(bob.RefreshCookie))
	env.ExpectStatus(resp, http.StatusUnauthorized)
}

func TestSetupRequiresToken(t *testing.T) {
	env := testenv.New(t)
	body := func(tok string) map[string]any {
		return map[string]any{
			"username": "admin", "email": "admin@example.com", "password": testenv.DefaultPassword,
			"allow_self_registration": false, "setup_token": tok,
		}
	}
	env.ExpectStatus(env.Do("POST", "/api/setup", body("")), http.StatusForbidden)
	env.ExpectStatus(env.Do("POST", "/api/setup", body("wrong")), http.StatusForbidden)
	env.ExpectStatus(env.Do("POST", "/api/setup", body(env.Cfg.SetupToken)), http.StatusCreated)
	env.ExpectStatus(env.Do("POST", "/api/setup", body(env.Cfg.SetupToken)), http.StatusConflict)
}

func TestCannotDemoteLastAdmin(t *testing.T) {
	env := testenv.New(t)
	admin := env.SetupAdmin()

	resp := env.Do("PUT", "/api/admin/users/"+admin.UserID,
		map[string]any{"is_admin": false}, testenv.WithToken(admin.AccessToken))
	env.ExpectStatus(resp, http.StatusConflict)

	resp = env.Do("POST", "/api/admin/users", map[string]any{
		"username": "admin2", "email": "admin2@example.com", "password": testenv.DefaultPassword, "is_admin": true,
	}, testenv.WithToken(admin.AccessToken))
	env.ExpectStatus(resp, http.StatusCreated)

	resp = env.Do("PUT", "/api/admin/users/"+admin.UserID,
		map[string]any{"is_admin": false}, testenv.WithToken(admin.AccessToken))
	env.ExpectStatus(resp, http.StatusOK)
}

func TestAdminUpdateValidatesUsernameAndEmail(t *testing.T) {
	env := testenv.New(t)
	admin := env.SetupAdmin()
	bob := env.CreateUser(admin, "bob")

	resp := env.Do("PUT", "/api/admin/users/"+bob.UserID,
		map[string]any{"username": "bad name!"}, testenv.WithToken(admin.AccessToken))
	env.ExpectStatus(resp, http.StatusUnprocessableEntity)

	resp = env.Do("PUT", "/api/admin/users/"+bob.UserID,
		map[string]any{"email": "a@b@c"}, testenv.WithToken(admin.AccessToken))
	env.ExpectStatus(resp, http.StatusUnprocessableEntity)
}

func TestOverlongPasswordRejected(t *testing.T) {
	env := testenv.New(t)
	admin := env.SetupAdmin()
	long := strings.Repeat("p", 73) // bcrypt only accepts 72 bytes

	resp := env.Do("POST", "/api/admin/users", map[string]any{
		"username": "bob", "email": "bob@example.com", "password": long,
	}, testenv.WithToken(admin.AccessToken))
	env.ExpectStatus(resp, http.StatusUnprocessableEntity)

	resp = env.Do("PUT", "/api/admin/users/"+admin.UserID,
		map[string]any{"password": long}, testenv.WithToken(admin.AccessToken))
	env.ExpectStatus(resp, http.StatusUnprocessableEntity)
}
