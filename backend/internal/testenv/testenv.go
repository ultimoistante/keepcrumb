// Package testenv starts a full keepcrumb API on a temporary SQLite database
// for integration tests.
package testenv

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"golang.org/x/crypto/bcrypt"

	"keepcrumb/backend/config"
	"keepcrumb/backend/database"
	"keepcrumb/backend/server"
	"keepcrumb/backend/utils"
)

type Env struct {
	T      *testing.T
	DB     *sqlx.DB
	Cfg    *config.Config
	Server *httptest.Server
}

// New starts a server. Optional mutators adjust the config before start.
func New(t *testing.T, mutators ...func(*config.Config)) *Env {
	t.Helper()
	utils.BcryptCost = bcrypt.MinCost

	dir := t.TempDir()
	cfg := &config.Config{
		Port:                "0",
		DatabasePath:        filepath.Join(dir, "test.db"),
		AttachmentsDir:      filepath.Join(dir, "attachments"),
		JWTSecret:           strings.Repeat("j", 48),
		AccessTokenTTL:      15,
		RefreshTokenTTL:     7,
		FrontendURL:         "http://localhost:5173",
		AuthRateLimitPerMin: 1000,
		APIRateLimitPerMin:  10000,
		CookieSecure:        true,
		SetupToken:          "test-setup-token",
		MaxUploadBytes:      1 << 20,
		VaultPepper:         strings.Repeat("v", 48),
	}
	for _, m := range mutators {
		m(cfg)
	}

	db, err := database.New(cfg.DatabasePath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	srv := httptest.NewServer(server.NewRouter(cfg, db))
	t.Cleanup(srv.Close)

	return &Env{T: t, DB: db, Cfg: cfg, Server: srv}
}

// Opt customises a request.
type Opt func(*http.Request)

func WithToken(tok string) Opt {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+tok) }
}

func WithHeader(k, v string) Opt {
	return func(r *http.Request) { r.Header.Set(k, v) }
}

func WithCookie(c *http.Cookie) Opt {
	return func(r *http.Request) { r.AddCookie(c) }
}

// Do sends a request. A non-nil body is JSON-encoded.
func (e *Env) Do(method, path string, body any, opts ...Opt) *http.Response {
	e.T.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			e.T.Fatalf("marshal: %v", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, e.Server.URL+path, rdr)
	if err != nil {
		e.T.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, o := range opts {
		o(req)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.T.Fatalf("%s %s: %v", method, path, err)
	}
	e.T.Cleanup(func() { resp.Body.Close() })
	return resp
}

// ExpectStatus fails the test (printing the body) if the status differs.
func (e *Env) ExpectStatus(resp *http.Response, want int) {
	e.T.Helper()
	if resp.StatusCode != want {
		b, _ := io.ReadAll(resp.Body)
		e.T.Fatalf("%s %s: status %d, want %d; body=%s",
			resp.Request.Method, resp.Request.URL.Path, resp.StatusCode, want, b)
	}
}

// Decode reads a JSON response body into T.
func Decode[T any](t *testing.T, resp *http.Response) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return v
}

// Session is a logged-in user.
type Session struct {
	UserID        string
	AccessToken   string
	RefreshToken  string       // set only for capacitor logins
	RefreshCookie *http.Cookie // set for web logins
}

const DefaultPassword = "password123"

// SetupAdmin initialises the app and returns the admin session.
func (e *Env) SetupAdmin() Session {
	e.T.Helper()
	resp := e.Do("POST", "/api/setup", map[string]any{
		"username":                "admin",
		"email":                   "admin@example.com",
		"password":                DefaultPassword,
		"allow_self_registration": true,
		"setup_token":             e.Cfg.SetupToken,
	})
	e.ExpectStatus(resp, http.StatusCreated)
	return e.Login("admin", DefaultPassword)
}

// Login logs in; pass WithHeader("X-Client-Type","capacitor") for mobile mode.
func (e *Env) Login(user, pass string, opts ...Opt) Session {
	e.T.Helper()
	resp := e.Do("POST", "/api/auth/login",
		map[string]string{"username_or_email": user, "password": pass}, opts...)
	e.ExpectStatus(resp, http.StatusOK)
	body := Decode[struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		User         struct {
			ID string `json:"id"`
		} `json:"user"`
	}](e.T, resp)
	s := Session{UserID: body.User.ID, AccessToken: body.AccessToken, RefreshToken: body.RefreshToken}
	for _, c := range resp.Cookies() {
		if c.Name == "refresh_token" && c.Value != "" {
			s.RefreshCookie = c
		}
	}
	return s
}

// CreateUser creates a regular user via the admin API and logs them in.
func (e *Env) CreateUser(admin Session, username string) Session {
	e.T.Helper()
	resp := e.Do("POST", "/api/admin/users", map[string]any{
		"username": username,
		"email":    username + "@example.com",
		"password": DefaultPassword,
		"is_admin": false,
	}, WithToken(admin.AccessToken))
	e.ExpectStatus(resp, http.StatusCreated)
	return e.Login(username, DefaultPassword)
}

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
