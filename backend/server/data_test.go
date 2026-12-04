package server_test

import (
	"net/http"
	"strings"
	"testing"

	"keepcrumb/backend/internal/testenv"
)

type tagResp struct {
	ID string `json:"id"`
}

type noteWithTags struct {
	ID   string    `json:"id"`
	Tags []tagResp `json:"tags"`
}

func TestCannotAttachForeignTags(t *testing.T) {
	env := testenv.New(t)
	admin := env.SetupAdmin()
	bob := env.CreateUser(admin, "bob")

	resp := env.Do("POST", "/api/tags", map[string]string{"name": "private-admin-tag"}, testenv.WithToken(admin.AccessToken))
	env.ExpectStatus(resp, http.StatusCreated)
	adminTag := testenv.Decode[tagResp](t, resp)

	resp = env.Do("POST", "/api/notes", map[string]any{
		"title": "bob", "body": "", "tags": []string{adminTag.ID},
	}, testenv.WithToken(bob.AccessToken))
	env.ExpectStatus(resp, http.StatusCreated)
	if n := testenv.Decode[noteWithTags](t, resp); len(n.Tags) != 0 {
		t.Fatalf("foreign tag attached: %+v", n.Tags)
	}
}

func TestNoteAndTagInputLimits(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	tok := testenv.WithToken(s.AccessToken)

	cases := []struct {
		name   string
		method string
		path   string
		body   map[string]any
		want   int
	}{
		{"css injection in color", "POST", "/api/notes", map[string]any{"title": "t", "color": "#000; background:url(//evil)"}, 422},
		{"unknown color", "POST", "/api/notes", map[string]any{"title": "t", "color": "red"}, 422},
		{"title too long", "POST", "/api/notes", map[string]any{"title": strings.Repeat("a", 501)}, 422},
		{"palette color ok", "POST", "/api/notes", map[string]any{"title": "t", "color": "yellow"}, 201},
		{"hex color ok", "POST", "/api/notes", map[string]any{"title": "t", "color": "#a1B2c3"}, 201},
		{"tag name too long", "POST", "/api/tags", map[string]any{"name": strings.Repeat("a", 65)}, 422},
		{"tag emoji too long", "POST", "/api/tags", map[string]any{"name": "x", "emoji": strings.Repeat("😀", 10)}, 422},
		{"tag ok", "POST", "/api/tags", map[string]any{"name": "ok", "emoji": "😀"}, 201},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			env.ExpectStatus(env.Do(c.method, c.path, c.body, tok), c.want)
		})
	}

	id := env.CreateNote(s, "n")
	env.ExpectStatus(env.Do("PUT", "/api/notes/"+id, map[string]any{"color": "url(x)"}, tok), 422)
}
