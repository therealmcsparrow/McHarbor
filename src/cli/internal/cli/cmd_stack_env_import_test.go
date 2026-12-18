// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const importCLISecret = "cli-secret-value-4411"

// importServer answers the two import routes the way McHarbor does: the preview carries no
// secret-looking value, and the apply is recorded for the test to read.
type importServer struct {
	*fakeServer
	mu       sync.Mutex
	preview  map[string]any
	imports  []map[string]any
	previews int
}

func newImportServer(t *testing.T, preview map[string]any) *importServer {
	t.Helper()
	s := &importServer{preview: preview}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/health":
			ok(w, map[string]string{"status": "ok"})
		case r.URL.Path == "/api/about":
			ok(w, map[string]any{"version": "2026.09.01", "build": "202609250000"})
		case r.URL.Path == "/api/stacks/web/env-vars/import/preview" && r.Method == http.MethodPost:
			s.mu.Lock()
			s.previews++
			s.mu.Unlock()
			ok(w, s.preview)
		case r.URL.Path == "/api/stacks/web/env-vars/import" && r.Method == http.MethodPost:
			var body map[string]any
			if err := json.Unmarshal(valueOr(io.ReadAll(r.Body)), &body); err != nil {
				fail(w, http.StatusBadRequest, "err.invalid_body", "bad body")
				return
			}
			s.mu.Lock()
			s.imports = append(s.imports, body)
			s.mu.Unlock()
			ok(w, map[string]any{"added": 2, "changed": 0, "unchanged": 0, "removed": 0, "vaulted": []string{"WEB_DB_PASSWORD"}, "linked": []string{}})
		default:
			fail(w, http.StatusNotFound, "err.not_found", "no route "+r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	s.fakeServer = &fakeServer{Server: srv}
	return s
}

func importPreview(vaultAllowed bool, exists bool, errs ...map[string]any) map[string]any {
	if errs == nil {
		errs = []map[string]any{}
	}
	return map[string]any{
		"vaultAllowed": vaultAllowed,
		"errors":       errs,
		"warnings":     []any{},
		"removed":      []any{},
		"rows": []map[string]any{
			{"key": "DB_PASSWORD", "status": "new", "secret": true, "masked": true, "value": stackEnvMask, "suggestedName": "WEB_DB_PASSWORD", "vaultExists": exists, "vaultExistsLinkable": exists},
			{"key": "PLAIN", "status": "new", "secret": false, "value": "hello", "suggestedName": "WEB_PLAIN"},
		},
	}
}

func writeEnvFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("DB_PASSWORD="+importCLISecret+"\nPLAIN=hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func (s *importServer) lastImport(t *testing.T) map[string]any {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.imports) == 0 {
		t.Fatal("no import was sent")
	}
	return s.imports[len(s.imports)-1]
}

func vaultRowsOf(body map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	rows, _ := body["vault"].([]any)
	for _, r := range rows {
		m, _ := r.(map[string]any)
		out[m["key"].(string)] = m
	}
	return out
}

func TestStackEnvImportVaultsCredentialLookingKeysByDefault(t *testing.T) {
	s := newImportServer(t, importPreview(true, false))
	code, out, stderr := run(t, s.fakeServer, goodKey, "--yes", "stack", "env", "import", "web", "--file", writeEnvFile(t))
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	body := s.lastImport(t)
	rows := vaultRowsOf(body)
	if len(rows) != 1 || rows["DB_PASSWORD"]["name"] != "WEB_DB_PASSWORD" || rows["DB_PASSWORD"]["link"] != false {
		t.Fatalf("vault rows = %v", rows)
	}
	if body["mode"] != "merge" {
		t.Fatalf("mode = %v, want merge", body["mode"])
	}
	if strings.Contains(out+stderr, importCLISecret) {
		t.Fatalf("a value was printed:\n%s\n%s", out, stderr)
	}
}

func TestStackEnvImportNoVaultAndExplicitVault(t *testing.T) {
	s := newImportServer(t, importPreview(true, false))
	file := writeEnvFile(t)
	if code, _, stderr := run(t, s.fakeServer, goodKey, "--yes", "stack", "env", "import", "web", "--file", file, "--no-vault"); code != ExitOK {
		t.Fatalf("--no-vault: exit %d: %s", code, stderr)
	}
	if rows := vaultRowsOf(s.lastImport(t)); len(rows) != 0 {
		t.Fatalf("--no-vault still vaulted %v", rows)
	}

	if code, _, stderr := run(t, s.fakeServer, goodKey, "--yes", "stack", "env", "import", "web", "--file", file, "--vault", "PLAIN=WEB_CUSTOM", "--vault", "DB_PASSWORD"); code != ExitOK {
		t.Fatalf("--vault: exit %d: %s", code, stderr)
	}
	rows := vaultRowsOf(s.lastImport(t))
	if rows["PLAIN"]["name"] != "WEB_CUSTOM" || rows["DB_PASSWORD"]["name"] != "WEB_DB_PASSWORD" {
		t.Fatalf("vault rows = %v", rows)
	}

	if code, _, _ := run(t, s.fakeServer, goodKey, "--yes", "stack", "env", "import", "web", "--file", file, "--no-vault", "--vault", "PLAIN"); code != ExitUsage {
		t.Fatalf("--no-vault with --vault: exit %d, want usage", code)
	}
}

func TestStackEnvImportReplaceFlag(t *testing.T) {
	s := newImportServer(t, importPreview(true, false))
	if code, _, stderr := run(t, s.fakeServer, goodKey, "--yes", "stack", "env", "import", "web", "--file", writeEnvFile(t), "--replace"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if mode := s.lastImport(t)["mode"]; mode != "replace" {
		t.Fatalf("mode = %v, want replace", mode)
	}
}

func TestStackEnvImportAsksFirstUnlessYes(t *testing.T) {
	s := newImportServer(t, importPreview(true, false))
	file := writeEnvFile(t)
	code, _, stderr := run(t, s.fakeServer, goodKey, "stack", "env", "import", "web", "--file", file)
	if code != ExitUsage || !strings.Contains(stderr, "--yes") {
		t.Fatalf("without --yes: exit %d, %q; want a usage refusal naming --yes", code, stderr)
	}
	s.mu.Lock()
	sent, previews := len(s.imports), s.previews
	s.mu.Unlock()
	if sent != 0 || previews != 1 {
		t.Fatalf("a refused import sent %d applies after %d previews, want 0 and 1", sent, previews)
	}
}

func TestStackEnvImportReplaceConfirmationListsTheKeysItRemoves(t *testing.T) {
	pv := importPreview(true, false)
	pv["removed"] = []any{"OLD_ONE", "OLD_TWO"}
	s := newImportServer(t, pv)
	code, _, stderr := run(t, s.fakeServer, goodKey, "stack", "env", "import", "web", "--file", writeEnvFile(t), "--replace")
	if code != ExitUsage || !strings.Contains(stderr, "removes OLD_ONE, OLD_TWO") {
		t.Fatalf("exit %d, %q; want the confirmation to name the removed keys", code, stderr)
	}
	// A merge removes nothing, so it does not say so.
	code, _, stderr = run(t, s.fakeServer, goodKey, "stack", "env", "import", "web", "--file", writeEnvFile(t))
	if code != ExitUsage || strings.Contains(stderr, "removes") {
		t.Fatalf("merge: exit %d, %q", code, stderr)
	}
}

func TestStackEnvImportRefusesAFileOverOneMiBBeforeSendingAnything(t *testing.T) {
	s := newImportServer(t, importPreview(true, false))
	path := filepath.Join(t.TempDir(), "big.env")
	if err := os.WriteFile(path, []byte(strings.Repeat("A", envImportMaxBytes+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := run(t, s.fakeServer, goodKey, "--yes", "stack", "env", "import", "web", "--file", path)
	if code != ExitUsage || !strings.Contains(stderr, "1 MiB") {
		t.Fatalf("exit %d, %q", code, stderr)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.previews != 0 || len(s.imports) != 0 {
		t.Fatalf("an oversized file reached the server: %d previews, %d imports", s.previews, len(s.imports))
	}
}

func TestStackEnvImportSendsNothingWhenTheFileHasBadLines(t *testing.T) {
	bad := importPreview(true, false, map[string]any{"line": 2, "code": "invalid_name"})
	s := newImportServer(t, bad)
	code, _, stderr := run(t, s.fakeServer, goodKey, "--yes", "stack", "env", "import", "web", "--file", writeEnvFile(t))
	if code != ExitUsage || !strings.Contains(stderr, "line 2") {
		t.Fatalf("exit %d, %q; want a usage error naming line 2", code, stderr)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.imports) != 0 {
		t.Fatal("a file with bad lines was applied")
	}
}

func TestStackEnvImportExistingVaultNameNeedsAnAnswer(t *testing.T) {
	s := newImportServer(t, importPreview(true, true))
	file := writeEnvFile(t)
	code, _, stderr := run(t, s.fakeServer, goodKey, "--yes", "stack", "env", "import", "web", "--file", file)
	if code != ExitUsage || !strings.Contains(stderr, "already exists") {
		t.Fatalf("exit %d, %q; want a refusal that says the secret exists", code, stderr)
	}
	s.mu.Lock()
	sent := len(s.imports)
	s.mu.Unlock()
	if sent != 0 {
		t.Fatal("an existing vault name was sent for overwrite")
	}
	if code, _, stderr := run(t, s.fakeServer, goodKey, "--yes", "stack", "env", "import", "web", "--file", file, "--vault", "DB_PASSWORD=WEB_OTHER"); code != ExitOK {
		t.Fatalf("rename: exit %d: %s", code, stderr)
	}
	if r := vaultRowsOf(s.lastImport(t))["DB_PASSWORD"]; r["name"] != "WEB_OTHER" || r["link"] != false {
		t.Fatalf("renamed row = %v", r)
	}
	if code, _, stderr := run(t, s.fakeServer, goodKey, "--yes", "stack", "env", "import", "web", "--file", file, "--link-existing"); code != ExitOK {
		t.Fatalf("--link-existing: exit %d: %s", code, stderr)
	}
	if r := vaultRowsOf(s.lastImport(t))["DB_PASSWORD"]; r["name"] != "WEB_DB_PASSWORD" || r["link"] != true {
		t.Fatalf("linked row = %v", r)
	}
}

func TestStackEnvImportWithoutVaultPermission(t *testing.T) {
	s := newImportServer(t, importPreview(false, false))
	file := writeEnvFile(t)
	if code, _, stderr := run(t, s.fakeServer, goodKey, "--yes", "stack", "env", "import", "web", "--file", file); code != ExitOK {
		t.Fatalf("default without the vault permission: exit %d: %s", code, stderr)
	}
	if rows := vaultRowsOf(s.lastImport(t)); len(rows) != 0 {
		t.Fatalf("vault rows sent without the permission: %v", rows)
	}
	code, _, stderr := run(t, s.fakeServer, goodKey, "--yes", "stack", "env", "import", "web", "--file", file, "--vault", "DB_PASSWORD")
	if code != ExitForbidden || !strings.Contains(stderr, "secrets.use") {
		t.Fatalf("explicit --vault: exit %d, %q; want forbidden naming secrets.use", code, stderr)
	}
}
