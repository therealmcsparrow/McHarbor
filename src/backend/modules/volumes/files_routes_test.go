// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package volumes

import (
	"archive/tar"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/moby/moby/api/types/volume"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/middleware"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// apiBodyCap mirrors the middleware.MaxBodySize(8 << 20) core/router applies to /api.
const apiBodyCap = 8 << 20

// Users of the route fixture: viewer holds volumes.view only (no grant migration rerun after
// the role was made), browser holds volumes.browse on e1, writer holds volumes.write on e1, and
// elsewhere holds both keys on e2 only.
const (
	uViewer    = "u-viewer"
	uBrowser   = "u-browser"
	uWriter    = "u-writer"
	uElsewhere = "u-elsewhere"
)

type filesFixture struct {
	db     *sql.DB
	mem    *memDocker
	files  *FileService
	router http.Handler
	logs   *syncBuffer
}

// syncBuffer is a log sink a handler goroutine and the test can share.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

func newFilesFixture(t *testing.T) *filesFixture {
	t.Helper()
	database := newMigratedDB(t)
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := database.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := rbac.UpsertCatalog(database); err != nil {
		t.Fatal(err)
	}
	for _, e := range []string{"e1", "e2"} {
		mustExec(`INSERT INTO environments (id, name) VALUES (?, ?)`, e, e)
	}
	mustExec(`INSERT INTO roles (id, name, permissions) VALUES ('r-view', 'r-view', '["volumes.view"]')`)
	mustExec(`INSERT INTO roles (id, name, permissions) VALUES ('r-browse', 'r-browse', '["volumes.view","volumes.browse"]')`)
	mustExec(`INSERT INTO roles (id, name, permissions) VALUES ('r-write', 'r-write', '["volumes.view","volumes.browse","volumes.write"]')`)
	for _, u := range []string{uViewer, uBrowser, uWriter, uElsewhere} {
		mustExec(`INSERT INTO users (id, username, password_hash) VALUES (?, ?, 'x')`, u, u)
	}
	mustExec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur1', ?, 'r-view', 'e1')`, uViewer)
	mustExec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur2', ?, 'r-browse', 'e1')`, uBrowser)
	mustExec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur3', ?, 'r-write', 'e1')`, uWriter)
	mustExec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur4', ?, 'r-write', 'e2')`, uElsewhere)

	logs := &syncBuffer{}
	logger := slog.New(slog.NewTextHandler(logs, nil))
	app := &router.AppDeps{DB: database, Logger: logger, RBACService: rbac.NewService(database), AuditLog: audit.NewLogger(database, "test-secret")}
	f := &filesFixture{db: database, mem: newMemDocker(), logs: logs}
	f.mem.put("a.txt", &memNode{typ: tar.TypeReg, body: []byte("secret-content")})
	f.files = newTestFiles(f.mem)
	h := &Handler{app: app, files: f.files}
	mountRoutes(app, h)
	root := chi.NewRouter()
	root.Route("/api", func(r chi.Router) {
		// The cap core/router puts on every /api body, so a route that forgets to lift it fails here.
		r.Use(middleware.MaxBodySize(apiBodyCap))
		app.MountProtectedRoutes(r)
	})
	f.router = root
	return f
}

func (f *filesFixture) do(t *testing.T, user, method, path string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/api/volumes/data/files"+path, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: user, Username: user}))
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func jsonReader(t *testing.T, v any) io.Reader {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(b)
}

func wantCode(t *testing.T, rec *httptest.ResponseRecorder, want int, what string) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("%s: HTTP %d, want %d: %s", what, rec.Code, want, strings.TrimSpace(rec.Body.String()))
	}
}

// TestBrowseNeedsVolumesBrowseOnThatEnvironment: volumes.view alone, or volumes.browse on
// another environment, is a 403 for listing, downloading and opening a file.
func TestBrowseNeedsVolumesBrowseOnThatEnvironment(t *testing.T) {
	f := newFilesFixture(t)
	for _, p := range []string{"?env=e1", "/download?env=e1&path=a.txt", "/content?env=e1&path=a.txt"} {
		wantCode(t, f.do(t, uViewer, http.MethodGet, p, nil, ""), http.StatusForbidden, "volumes.view alone "+p)
		wantCode(t, f.do(t, uElsewhere, http.MethodGet, p, nil, ""), http.StatusForbidden, "a grant on e2 "+p)
	}
	if len(f.mem.created) != 0 {
		t.Fatal("a refused browse reached the daemon")
	}
	wantCode(t, f.do(t, uBrowser, http.MethodGet, "?env=e1", nil, ""), http.StatusOK, "volumes.browse on e1")
	rec := f.do(t, uBrowser, http.MethodGet, "/download?env=e1&path=a.txt", nil, "")
	wantCode(t, rec, http.StatusOK, "download with volumes.browse")
	if rec.Body.String() != "secret-content" || !strings.Contains(rec.Header().Get("Content-Disposition"), "a.txt") {
		t.Fatalf("download = %q, %v", rec.Body.String(), rec.Header())
	}
}

// TestWritesNeedVolumesWriteOnThatEnvironment: every write route is a 403 with browse only or
// with write on another environment, and changes nothing.
func TestWritesNeedVolumesWriteOnThatEnvironment(t *testing.T) {
	f := newFilesFixture(t)
	writes := []struct {
		method, path string
		body         func() io.Reader
	}{
		{http.MethodPut, "/content?env=e1", func() io.Reader { return jsonReader(t, FileWriteRequest{Path: "a.txt", Content: "x"}) }},
		{http.MethodPost, "/folders?env=e1", func() io.Reader { return jsonReader(t, FilePathRequest{Path: "new"}) }},
		{http.MethodPost, "/rename?env=e1", func() io.Reader { return jsonReader(t, FileRenameRequest{Path: "a.txt", NewName: "b.txt"}) }},
		{http.MethodDelete, "?env=e1&path=a.txt", func() io.Reader { return nil }},
	}
	for _, w := range writes {
		wantCode(t, f.do(t, uBrowser, w.method, w.path, w.body(), "application/json"), http.StatusForbidden, "volumes.browse alone "+w.method+w.path)
		wantCode(t, f.do(t, uElsewhere, w.method, w.path, w.body(), "application/json"), http.StatusForbidden, "a grant on e2 "+w.method+w.path)
	}
	body, ct := multipartBody(t, map[string]string{"n.txt": "n"})
	wantCode(t, f.do(t, uBrowser, http.MethodPost, "/upload?env=e1", body, ct), http.StatusForbidden, "upload with volumes.browse")
	if len(f.mem.created) != 0 || string(f.mem.file("a.txt").body) != "secret-content" {
		t.Fatal("a refused write reached the daemon")
	}
	body, ct = multipartBody(t, map[string]string{"n.txt": "n"})
	wantCode(t, f.do(t, uWriter, http.MethodPost, "/upload?env=e1", body, ct), http.StatusOK, "upload with volumes.write")
	wantCode(t, f.do(t, uWriter, http.MethodDelete, "?env=e1&path=n.txt", nil, ""), http.StatusNoContent, "delete with volumes.write")
}

func multipartBody(t *testing.T, files map[string]string) (io.Reader, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for name, content := range files {
		w, err := mw.CreateFormFile("files", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf, mw.FormDataContentType()
}

// TestFileOperationsAreAuditedWithPathsOnly: a download, a write and a delete each leave their
// row naming the path, and no row carries the file's contents.
func TestFileOperationsAreAuditedWithPathsOnly(t *testing.T) {
	f := newFilesFixture(t)
	wantCode(t, f.do(t, uWriter, http.MethodGet, "/download?env=e1&path=.//a.txt", nil, ""), http.StatusOK, "download")
	wantCode(t, f.do(t, uWriter, http.MethodPut, "/content?env=e1", jsonReader(t, FileWriteRequest{Path: "a.txt", Content: "new-secret"}), "application/json"), http.StatusNoContent, "edit")
	wantCode(t, f.do(t, uWriter, http.MethodDelete, "?env=e1&path=a.txt", nil, ""), http.StatusNoContent, "delete")

	rows, err := f.db.Query(`SELECT action, COALESCE(details, ''), COALESCE(environment_id, '') FROM audit_logs WHERE entity_type = 'volume' ORDER BY created_at`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Error(err)
		}
	}()
	got := map[string]string{}
	for rows.Next() {
		var action, details, env string
		if err := rows.Scan(&action, &details, &env); err != nil {
			t.Fatal(err)
		}
		if env != "e1" {
			t.Errorf("%s row has environment %q", action, env)
		}
		if strings.Contains(details, "secret") {
			t.Errorf("%s row carries contents: %q", action, details)
		}
		got[action] = details
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{AuditFileDownload, AuditFileWrite, AuditFileDelete} {
		if !strings.Contains(got[action], "path=/a.txt") {
			t.Errorf("no %s row naming a.txt: %v", action, got)
		}
	}
}

// TestUploadPastItsCapIs413: more files than one request may hold is refused with the upload
// code, and nothing reaches the volume.
func TestUploadPastItsCapIs413(t *testing.T) {
	f := newFilesFixture(t)
	files := map[string]string{}
	for i := range maxUploadFiles + 1 {
		files[fmt.Sprintf("f%d", i)] = "x"
	}
	body, ct := multipartBody(t, files)
	rec := f.do(t, uWriter, http.MethodPost, "/upload?env=e1", body, ct)
	wantCode(t, rec, http.StatusRequestEntityTooLarge, "1,001 files")
	if !strings.Contains(rec.Body.String(), string(ErrVolumeUploadTooLarge)) || len(f.mem.created) != 0 {
		t.Fatalf("upload cap: %s, helpers %d", rec.Body.String(), len(f.mem.created))
	}
}

// TestOverCapFolderDownloadNeverEndsCleanly: past the cap a folder download is a 413 before any
// byte when the size is known, and an aborted connection, never a clean 200, when it is not.
func TestOverCapFolderDownloadNeverEndsCleanly(t *testing.T) {
	f := newFilesFixture(t)
	f.mem.put("d", &memNode{typ: tar.TypeDir})
	f.mem.put("d/a", &memNode{typ: tar.TypeReg, body: []byte("aaaa")})
	f.mem.put("d/b", &memNode{typ: tar.TypeReg, body: []byte("bbbb")})
	f.files.limits.download = 6

	func() {
		defer func() {
			if got := recover(); got != http.ErrAbortHandler { //nolint:errorlint // recover() yields the exact sentinel
				t.Fatalf("a folder that passed the cap mid-stream ended with %v, want the connection aborted", got)
			}
		}()
		f.do(t, uBrowser, http.MethodGet, "/download?env=e1&path=d", nil, "")
	}()
	logged := f.logs.String()
	if !strings.Contains(logged, "download aborted mid-stream") || !strings.Contains(logged, "path=/d") || !strings.Contains(logged, "bytes_sent=") {
		t.Fatalf("the abort left no trace with path and bytes sent: %s", logged)
	}

	f.mem.volumes["data"] = volume.Volume{Name: "data", Driver: "local", UsageData: &volume.UsageData{Size: 1 << 20}}
	rec := f.do(t, uBrowser, http.MethodGet, "/download?env=e1", nil, "")
	wantCode(t, rec, http.StatusRequestEntityTooLarge, "root over its known size")
	if !strings.Contains(rec.Body.String(), string(ErrVolumeFileTooLarge)) {
		t.Fatalf("root over cap: %s", rec.Body.String())
	}
}

// TestUploadPassesTheAPIBodyCap: an upload larger than the 8 MiB every /api body is held to
// arrives whole, because the upload route lifts that cap and bounds the size itself; the
// editor's save route keeps it.
func TestUploadPassesTheAPIBodyCap(t *testing.T) {
	f := newFilesFixture(t)
	big := strings.Repeat("u", apiBodyCap+(1<<20))
	body, ct := multipartBody(t, map[string]string{"big.bin": big})
	wantCode(t, f.do(t, uWriter, http.MethodPost, "/upload?env=e1", body, ct), http.StatusOK, "a 9 MiB upload")
	if n := f.mem.file("big.bin"); n == nil || len(n.body) != len(big) {
		t.Fatal("the 9 MiB upload did not arrive whole")
	}
	save := jsonReader(t, FileWriteRequest{Path: "a.txt", Content: strings.Repeat("s", apiBodyCap)})
	rec := f.do(t, uWriter, http.MethodPut, "/content?env=e1", save, "application/json")
	if rec.Code == http.StatusNoContent {
		t.Fatal("the editor's save route accepted a body past the /api cap")
	}
}

// deadlineWriter records the deadlines a handler sets through http.ResponseController.
type deadlineWriter struct {
	*httptest.ResponseRecorder
	read, write time.Time
}

func (d *deadlineWriter) SetReadDeadline(t time.Time) error  { d.read = t; return nil }
func (d *deadlineWriter) SetWriteDeadline(t time.Time) error { d.write = t; return nil }

// TestTransfersExtendTheServerDeadlines: the server's 30 s read and 120 s write timeouts would cut
// a large transfer, so a download extends its write deadline and an upload both deadlines.
func TestTransfersExtendTheServerDeadlines(t *testing.T) {
	f := newFilesFixture(t)
	serve := func(method, path string, body io.Reader, ct string) *deadlineWriter {
		req := httptest.NewRequest(method, "/api/volumes/data/files"+path, body)
		if ct != "" {
			req.Header.Set("Content-Type", ct)
		}
		req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: uWriter, Username: uWriter}))
		w := &deadlineWriter{ResponseRecorder: httptest.NewRecorder()}
		f.router.ServeHTTP(w, req)
		return w
	}
	floor := time.Now().Add(10 * time.Minute)
	w := serve(http.MethodGet, "/download?env=e1&path=a.txt", nil, "")
	if w.Code != http.StatusOK || w.write.Before(floor) {
		t.Fatalf("download: HTTP %d, write deadline %v; want it extended past %v", w.Code, w.write, floor)
	}
	body, ct := multipartBody(t, map[string]string{"n.txt": "n"})
	w = serve(http.MethodPost, "/upload?env=e1", body, ct)
	if w.Code != http.StatusOK || w.read.Before(floor) || w.write.Before(floor) {
		t.Fatalf("upload: HTTP %d, read %v, write %v; want both extended past %v", w.Code, w.read, w.write, floor)
	}
}

// TestListingIsRateLimitedPerUser: folder listings have their own per-user budget, like downloads.
func TestListingIsRateLimitedPerUser(t *testing.T) {
	f := newFilesFixture(t)
	for i := range listingsPerMinute {
		wantCode(t, f.do(t, uBrowser, http.MethodGet, "?env=e1", nil, ""), http.StatusOK, fmt.Sprintf("listing %d", i+1))
	}
	wantCode(t, f.do(t, uBrowser, http.MethodGet, "?env=e1", nil, ""), http.StatusTooManyRequests, "one listing past the budget")
	wantCode(t, f.do(t, uWriter, http.MethodGet, "?env=e1", nil, ""), http.StatusOK, "another user's first listing")
}

// TestRefusalsCarryTheirCodes: a path that climbs out is a 400 before any helper exists, and a
// write over a binary file is a 415 with the not-text code.
func TestRefusalsCarryTheirCodes(t *testing.T) {
	f := newFilesFixture(t)
	rec := f.do(t, uWriter, http.MethodGet, "?env=e1&path=../../etc", nil, "")
	wantCode(t, rec, http.StatusBadRequest, "traversal")
	if !strings.Contains(rec.Body.String(), string(ErrVolumeFilePathInvalid)) || len(f.mem.created) != 0 {
		t.Fatalf("traversal: %s, helpers %d", rec.Body.String(), len(f.mem.created))
	}
	f.mem.put("b.bin", &memNode{typ: tar.TypeReg, body: []byte{0, 1}})
	rec = f.do(t, uWriter, http.MethodGet, "/content?env=e1&path=b.bin", nil, "")
	wantCode(t, rec, http.StatusUnsupportedMediaType, "binary file in the editor")
	if !strings.Contains(rec.Body.String(), string(ErrVolumeFileNotText)) {
		t.Fatalf("binary: %s", rec.Body.String())
	}
	rec = f.do(t, uWriter, http.MethodGet, "?env=e1&path=a.txt", nil, "")
	wantCode(t, rec, http.StatusConflict, "listing a file")
}
