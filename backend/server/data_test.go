package server_test

import (
	"net/http"
	"testing"

	"migajas/backend/internal/testenv"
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
