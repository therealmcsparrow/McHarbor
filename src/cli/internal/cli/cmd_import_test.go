// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const importToken = "ptr_CliToken_9911"

// importsServer records what each import route received.
type importsServer struct {
	*fakeServer
	mu        sync.Mutex
	bodies    map[string]map[string]any
	fields    map[string]string
	discarded int
}

func newImportsServer(t *testing.T) *importsServer {
	t.Helper()
	s := &importsServer{bodies: map[string]map[string]any{}, fields: map[string]string{}}
	session := map[string]any{"id": "s1", "sourceKind": "portainer", "version": "2.21.0", "itemCount": 2}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		record := func() {
			var body map[string]any
			if err := json.Unmarshal(valueOr(io.ReadAll(r.Body)), &body); err == nil {
				s.mu.Lock()
				s.bodies[r.URL.Path] = body
				s.mu.Unlock()
			}
		}
		switch {
		case r.URL.Path == "/api/health":
			ok(w, map[string]string{"status": "ok"})
		case r.URL.Path == "/api/about":
			ok(w, map[string]any{"version": "2026.12.02", "build": "202612180000"})
		case r.URL.Path == "/api/imports/scan/portainer":
			record()
			ok(w, session)
		case r.URL.Path == "/api/imports/scan/portainer-backup":
			_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil {
				fail(w, http.StatusBadRequest, "err.invalid_body", "not multipart")
				return
			}
			mr := multipart.NewReader(r.Body, params["boundary"])
			for {
				part, err := mr.NextPart()
				if err != nil {
					break
				}
				b := valueOr(io.ReadAll(part))
				s.mu.Lock()
				s.fields[part.FormName()] = string(b)
				s.mu.Unlock()
			}
			ok(w, session)
		case r.URL.Path == "/api/imports/s1/apply":
			record()
			ok(w, map[string]any{"results": []map[string]any{
				{"name": "web", "kind": "stack", "ok": true, "secrets": []string{"WEB_DB_PASSWORD"}},
				{"name": "swarmy", "kind": "stack", "ok": true, "provider": "addon-fixture", "stack": "draft-1", "secrets": []string{}},
			}})
		case r.URL.Path == "/api/imports/s1" && r.Method == http.MethodDelete:
			s.mu.Lock()
			s.discarded++
			s.mu.Unlock()
			ok(w, map[string]any{})
		default:
			fail(w, http.StatusNotFound, "err.not_found", "no route "+r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	s.fakeServer = &fakeServer{Server: srv}
	return s
}

// TestImportScanPortainerReadsTheTokenFromStdin: the token travels in the body, never in an
// argument, and is never printed.
func TestImportScanPortainerReadsTheTokenFromStdin(t *testing.T) {
	s := newImportsServer(t)
	restore := stdin
	t.Cleanup(func() { stdin = restore })
	stdin = strings.NewReader(importToken + "\n")
	code, out, stderr := run(t, s.fakeServer, goodKey, "import", "scan", "portainer", "https://portainer.lan:9443", "--token-stdin")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	body := s.bodies["/api/imports/scan/portainer"]
	if body["token"] != importToken || body["url"] != "https://portainer.lan:9443" {
		t.Fatalf("body = %v", body)
	}
	if strings.Contains(out+stderr, importToken) {
		t.Fatal("the token was printed")
	}
	if !strings.Contains(out+stderr, "s1") {
		t.Fatalf("the session id must be shown: %s %s", out, stderr)
	}
}

// TestImportScanBackupStreamsFileAndPassword: the password and the secret key file go as form
// fields beside the file.
func TestImportScanBackupStreamsFileAndPassword(t *testing.T) {
	s := newImportsServer(t)
	dir := t.TempDir()
	backup := filepath.Join(dir, "backup.tar.gz.encrypted")
	key := filepath.Join(dir, "secret")
	if err := os.WriteFile(backup, []byte("AES256-GCMxxxx"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, []byte("portainer-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	restore := stdin
	t.Cleanup(func() { stdin = restore })
	stdin = strings.NewReader("pw-123\n")
	code, _, stderr := run(t, s.fakeServer, goodKey, "import", "scan", "portainer-backup", backup, "--password-stdin", "--secret-key-file", key)
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if s.fields["password"] != "pw-123" || s.fields["secretKey"] != "portainer-secret\n" || s.fields["file"] != "AES256-GCMxxxx" {
		t.Fatalf("fields = %v", s.fields)
	}
}

// TestImportApplyAndDiscard: --stack narrows the apply, and discard asks first unless --yes.
func TestImportApplyAndDiscard(t *testing.T) {
	s := newImportsServer(t)
	code, stdout, stderr := run(t, s.fakeServer, goodKey, "--yes", "import", "apply", "s1", "--stack", "web")
	if code != ExitOK {
		t.Fatalf("apply: exit %d: %s", code, stderr)
	}
	// A stack recorded in a plugin says where it waits; only a compose stack is pointed at stack up.
	out := stdout + stderr
	if !strings.Contains(out, "stack swarmy: recorded in addon-fixture as draft-1, not deployed") ||
		!strings.Contains(out, "stack web: created (vault: WEB_DB_PASSWORD)") || !strings.Contains(out, "mcharbor stack up") {
		t.Fatalf("apply output:\n%s", out)
	}
	items, _ := s.bodies["/api/imports/s1/apply"]["items"].([]any)
	if len(items) != 1 || items[0] != "web" {
		t.Fatalf("apply body = %v", s.bodies["/api/imports/s1/apply"])
	}
	if code, _, _ := run(t, s.fakeServer, goodKey, "import", "discard", "s1"); code == ExitOK || s.discarded != 0 {
		t.Fatalf("discard without confirmation must not run (exit %d, discarded %d)", code, s.discarded)
	}
	if code, _, stderr := run(t, s.fakeServer, goodKey, "--yes", "--confirm", "s1", "import", "discard", "s1"); code != ExitOK || s.discarded != 1 {
		t.Fatalf("discard: exit %d discarded %d: %s", code, s.discarded, stderr)
	}
}
