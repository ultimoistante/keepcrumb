package server_test

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"keepcrumb/backend/config"
	"keepcrumb/backend/internal/testenv"
)

func webDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "web")
	files := map[string]string{
		"web/index.html":              "<html>app shell</html>",
		"web/logo.svg":                "<svg/>",
		"web/_app/immutable/app.1.js": "console.log(1)",
		"secret.txt":                  "outside the web root",
	}
	for name, body := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func get(t *testing.T, e *testenv.Env, path string) (*http.Response, string) {
	t.Helper()
	res := e.Do(http.MethodGet, path, nil)
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, string(b)
}

func TestWebFrontendIsServed(t *testing.T) {
	dir := webDir(t)
	e := testenv.New(t, func(c *config.Config) { c.WebDir = dir })

	for _, p := range []string{"/", "/login", "/admin", "/index.html", "/_app"} {
		res, body := get(t, e, p)
		if res.StatusCode != 200 || !strings.Contains(body, "app shell") {
			t.Errorf("%s: got %d %q, want the app shell", p, res.StatusCode, body)
		}
		if cc := res.Header.Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("%s: Cache-Control %q", p, cc)
		}
		csp := res.Header.Get("Content-Security-Policy")
		if strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Errorf("%s: CSP %q", p, csp)
		}
	}

	res, body := get(t, e, "/_app/immutable/app.1.js")
	if res.StatusCode != 200 || body != "console.log(1)" {
		t.Fatalf("asset: got %d %q", res.StatusCode, body)
	}
	if !strings.Contains(res.Header.Get("Content-Type"), "javascript") {
		t.Errorf("asset Content-Type %q", res.Header.Get("Content-Type"))
	}
	if !strings.Contains(res.Header.Get("Cache-Control"), "immutable") {
		t.Errorf("asset Cache-Control %q", res.Header.Get("Cache-Control"))
	}

	// A missing build asset must not be answered with HTML.
	if res, _ := get(t, e, "/_app/immutable/gone.js"); res.StatusCode != 404 {
		t.Errorf("missing asset: got %d", res.StatusCode)
	}
}

func TestWebFrontendDoesNotShadowAPIOrEscapeRoot(t *testing.T) {
	dir := webDir(t)
	e := testenv.New(t, func(c *config.Config) { c.WebDir = dir })

	for _, p := range []string{"/api", "/api/nope", "/api/setup/nope"} {
		res, body := get(t, e, p)
		if res.StatusCode != 404 || strings.Contains(body, "app shell") {
			t.Errorf("%s: got %d %q, want a JSON 404", p, res.StatusCode, body)
		}
	}
	res, _ := get(t, e, "/api/health")
	if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") {
		t.Errorf("API CSP weakened: %q", csp)
	}
	for _, p := range []string{"/../secret.txt", "/%2e%2e/secret.txt", "/..%2fsecret.txt"} {
		if _, body := get(t, e, p); strings.Contains(body, "outside the web root") {
			t.Errorf("%s escaped the web root", p)
		}
	}
	if res := e.Do(http.MethodPost, "/login", nil); res.StatusCode != 404 && res.StatusCode != 405 {
		t.Errorf("POST /login: got %d", res.StatusCode)
	}
}

func TestWithoutWebDirOnlyTheAPIAnswers(t *testing.T) {
	e := testenv.New(t)
	if res, _ := get(t, e, "/login"); res.StatusCode != 404 {
		t.Errorf("got %d, want 404", res.StatusCode)
	}
}
