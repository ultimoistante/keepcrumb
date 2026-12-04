package server_test

import (
	"bytes"
	"io"
	"mime"
	"net/http"
	"os"
	"testing"

	"keepcrumb/backend/config"
	"keepcrumb/backend/internal/testenv"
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

func uploadOne(t *testing.T, env *testenv.Env, s testenv.Session, name, ct string, data []byte) attResp {
	t.Helper()
	note := env.CreateNote(s, "n")
	resp := env.Upload(s, note, name, ct, data)
	env.ExpectStatus(resp, http.StatusCreated)
	return testenv.Decode[attResp](t, resp)
}

func TestServeSupportsRange(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	att := uploadOne(t, env, s, "a.mp3", "audio/mpeg", []byte("0123456789"))

	resp := env.Do("GET", "/api/attachments/"+att.ID+"/content", nil,
		testenv.WithToken(s.AccessToken), testenv.WithHeader("Range", "bytes=2-5"))
	env.ExpectStatus(resp, http.StatusPartialContent)
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "2345" {
		t.Fatalf("range body=%q", body)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "audio/mpeg" {
		t.Fatalf("content-type=%q", ct)
	}
}

func TestServeNeutralisesActiveContentTypes(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	for _, ct := range []string{"image/svg+xml", "text/html", "application/javascript"} {
		att := uploadOne(t, env, s, "x", ct, []byte("<script>alert(1)</script>"))
		resp := env.Do("GET", "/api/attachments/"+att.ID+"/content", nil, testenv.WithToken(s.AccessToken))
		if got := resp.Header.Get("Content-Type"); got != "application/octet-stream" {
			t.Errorf("%s served as %q", ct, got)
		}
	}
}

func TestServeContentDispositionIsEscaped(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	name := `evil"; filename="x.html.txt`
	att := uploadOne(t, env, s, name, "text/plain", []byte("x"))

	resp := env.Do("GET", "/api/attachments/"+att.ID+"/content", nil, testenv.WithToken(s.AccessToken))
	disp, params, err := mime.ParseMediaType(resp.Header.Get("Content-Disposition"))
	if err != nil || disp != "attachment" || params["filename"] != name {
		t.Fatalf("disp=%q params=%v err=%v", disp, params, err)
	}
}

func TestForeignAttachmentIs404(t *testing.T) {
	env := testenv.New(t)
	admin := env.SetupAdmin()
	bob := env.CreateUser(admin, "bob")
	att := uploadOne(t, env, admin, "a.txt", "text/plain", []byte("x"))
	env.ExpectStatus(env.Do("GET", "/api/attachments/"+att.ID+"/content", nil, testenv.WithToken(bob.AccessToken)), http.StatusNotFound)
	env.ExpectStatus(env.Do("DELETE", "/api/attachments/"+att.ID, nil, testenv.WithToken(bob.AccessToken)), http.StatusNotFound)
}

func countFiles(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func TestDeletingNoteRemovesFiles(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	note := env.CreateNote(s, "n")
	env.ExpectStatus(env.Upload(s, note, "a.txt", "text/plain", []byte("a")), http.StatusCreated)
	if countFiles(t, env.Cfg.AttachmentsDir) != 1 {
		t.Fatal("expected 1 file")
	}
	env.ExpectStatus(env.Do("DELETE", "/api/notes/"+note, nil, testenv.WithToken(s.AccessToken)), http.StatusOK)
	if n := countFiles(t, env.Cfg.AttachmentsDir); n != 0 {
		t.Fatalf("%d orphan files", n)
	}
}

func TestDeletingUserRemovesFiles(t *testing.T) {
	env := testenv.New(t)
	admin := env.SetupAdmin()
	bob := env.CreateUser(admin, "bob")
	note := env.CreateNote(bob, "n")
	env.ExpectStatus(env.Upload(bob, note, "a.txt", "text/plain", []byte("a")), http.StatusCreated)
	env.ExpectStatus(env.Do("DELETE", "/api/admin/users/"+bob.UserID, nil, testenv.WithToken(admin.AccessToken)), http.StatusOK)
	if n := countFiles(t, env.Cfg.AttachmentsDir); n != 0 {
		t.Fatalf("%d orphan files", n)
	}
}
