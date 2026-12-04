package server_test

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"testing"

	"migajas/backend/config"
	"migajas/backend/internal/testenv"
)

type attResp struct {
	ID           string `json:"id"`
	OriginalName string `json:"original_name"`
	MimeType     string `json:"mime_type"`
	Size         int64  `json:"size"`
}

func TestUploadAndDownload(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	note := env.CreateNote(s, "n")
	data := bytes.Repeat([]byte("abc"), 1000)

	resp := env.Upload(s, note, "hello.txt", "text/plain", data)
	env.ExpectStatus(resp, http.StatusCreated)
	att := testenv.Decode[attResp](t, resp)
	if att.Size != int64(len(data)) || att.OriginalName != "hello.txt" {
		t.Fatalf("bad attachment: %+v", att)
	}

	get := env.Do("GET", "/api/attachments/"+att.ID+"/content", nil, testenv.WithToken(s.AccessToken))
	env.ExpectStatus(get, http.StatusOK)
	got, _ := io.ReadAll(get.Body)
	if !bytes.Equal(got, data) {
		t.Fatal("downloaded content differs")
	}
}

func TestUploadTooLargeIsRejectedAndLeavesNoFile(t *testing.T) {
	env := testenv.New(t, func(c *config.Config) { c.MaxUploadBytes = 1024 })
	s := env.SetupAdmin()
	note := env.CreateNote(s, "n")

	resp := env.Upload(s, note, "big.bin", "application/octet-stream", make([]byte, 4096))
	env.ExpectStatus(resp, http.StatusRequestEntityTooLarge)

	entries, _ := os.ReadDir(env.Cfg.AttachmentsDir)
	if len(entries) != 0 {
		t.Fatalf("leftover files: %v", entries)
	}
}

func TestUploadToForeignNoteIs404(t *testing.T) {
	env := testenv.New(t)
	admin := env.SetupAdmin()
	bob := env.CreateUser(admin, "bob")
	note := env.CreateNote(admin, "admin's")
	env.ExpectStatus(env.Upload(bob, note, "x.txt", "text/plain", []byte("x")), http.StatusNotFound)
}
