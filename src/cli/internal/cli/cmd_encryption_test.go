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

// encryptionServer answers the encryption routes and records each request with its body.
func encryptionServer(t *testing.T) (*fakeServer, *[]string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	f := &fakeServer{bodies: map[string]string{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			fail(w, http.StatusBadRequest, "err.invalid_body", err.Error())
			return
		}
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.Path+" "+string(body))
		mu.Unlock()
		switch r.Method + " " + r.URL.Path {
		case "GET /api/encryption/status":
			ok(w, map[string]any{
				"ringLoaded": true, "pendingSwitch": false, "activeKid": "kid-active", "masterSource": "env",
				"runActive": false, "failedCount": 0, "pluginUnconverted": 0,
				"legacyFingerprints": map[string]int{"environments.agent_token_hash": 2},
				"previousMaster":     map[string]any{"configured": false, "needed": false, "reasons": []string{}},
				"keys":               []map[string]any{{"kid": "kid-active", "kind": "data", "state": "active", "createdAt": "2026-12-17T09:00:00Z"}},
				"switch": map[string]any{"id": "job-1", "status": "done", "withBackup": true, "backupId": "exp-1", "copies": []map[string]any{
					{"locationId": "loc-nas", "name": "Office NAS", "ok": true},
					{"locationId": "loc-s3", "name": "Offsite bucket", "ok": false, "error": "403 Forbidden"},
				}},
			})
		case "POST /api/encryption/rotate":
			ok(w, map[string]any{"kid": "kid-new", "complete": true})
		case "POST /api/encryption/reencrypt":
			ok(w, map[string]any{"id": "run-1", "status": "running", "reason": "manual"})
		case "POST /api/encryption/switch":
			ok(w, map[string]any{"id": "job-1", "status": "running", "withBackup": strings.Contains(string(body), `"withBackup":true`)})
		default:
			fail(w, http.StatusNotFound, "err.not_found", "no route "+r.Method+" "+r.URL.Path)
		}
	}))
	t.Cleanup(f.Close)
	return f, &seen
}

// TestEncryptionStatusShowsTheRing: the status command reads the status route and prints the
// active key, the master source and the legacy fingerprint count.
func TestEncryptionStatusShowsTheRing(t *testing.T) {
	f, _ := encryptionServer(t)
	code, stdout, stderr := run(t, f, goodKey, "encryption", "status")
	if code != 0 {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
	for _, want := range []string{"kid-active", "env", "2", "copied to Office NAS", "failed for Offsite bucket: 403 Forbidden"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

// TestBackupCopiesColumn renders the switch job's off-site copy step in one cell.
func TestBackupCopiesColumn(t *testing.T) {
	cases := map[string]any{
		"":                       nil,
		"copying":                map[string]any{"status": "copying", "backupId": "exp-1"},
		"kept on this host only": map[string]any{"status": "done", "backupId": "exp-1", "keptLocal": true},
		"copied to A; failed for B: refused": map[string]any{"status": "done", "backupId": "exp-1", "copies": []any{
			map[string]any{"name": "A", "ok": true}, map[string]any{"name": "B", "ok": false, "error": "refused"},
		}},
	}
	for want, job := range cases {
		if got := backupCopies(job); got != want {
			t.Errorf("backupCopies(%v) = %q, want %q", job, got, want)
		}
	}
}

// TestEncryptionRotateNeedsConfirmation: rotation is disruptive, so without --yes nothing is sent.
func TestEncryptionRotateNeedsConfirmation(t *testing.T) {
	f, seen := encryptionServer(t)
	if code, _, _ := run(t, f, goodKey, "encryption", "rotate"); code == 0 {
		t.Fatal("rotate without --yes should be refused off a terminal")
	}
	if len(*seen) != 0 {
		t.Fatalf("a refused rotate sent %v", *seen)
	}
	code, stdout, stderr := run(t, f, goodKey, "encryption", "rotate", "--yes", "-o", "json")
	if code != 0 || !strings.Contains(stdout, "kid-new") {
		t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
	}
}

// TestEncryptionReencryptStartsARun: re-encryption is a plain POST and prints the run.
func TestEncryptionReencryptStartsARun(t *testing.T) {
	f, seen := encryptionServer(t)
	code, stdout, stderr := run(t, f, goodKey, "encryption", "reencrypt", "-o", "json")
	if code != 0 || !strings.Contains(stdout, "run-1") || len(*seen) != 1 || !strings.HasPrefix((*seen)[0], "POST /api/encryption/reencrypt") {
		t.Fatalf("exit %d stdout %q stderr %q requests %v", code, stdout, stderr, *seen)
	}
}

// switchBody decodes the body of the one switch request a test made.
func switchBody(t *testing.T, seen []string) map[string]any {
	t.Helper()
	if len(seen) != 1 {
		t.Fatalf("requests %v; want one switch", seen)
	}
	_, raw, _ := strings.Cut(strings.TrimPrefix(seen[0], "POST /api/encryption/switch"), " ")
	var body map[string]any
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		t.Fatalf("switch body %q: %v", raw, err)
	}
	return body
}

// TestEncryptionSwitchSendsTheBackupChoice: by default the switch backs up first, with the
// passphrase read from --passphrase-file; --no-backup is irreversible and needs --confirm.
func TestEncryptionSwitchSendsTheBackupChoice(t *testing.T) {
	f, seen := encryptionServer(t)
	pass := filepath.Join(t.TempDir(), "pass.txt")
	if err := os.WriteFile(pass, []byte("operator chosen passphrase\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, f, goodKey, "encryption", "switch", "--passphrase-file", pass, "--yes", "-o", "json")
	if code != 0 || !strings.Contains(stdout, "job-1") {
		t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
	}
	body := switchBody(t, *seen)
	if body["withBackup"] != true || body["passphrase"] != "operator chosen passphrase" {
		t.Fatalf("switch body %v", body)
	}

	*seen = nil
	if code, _, stderr := run(t, f, goodKey, "encryption", "switch", "--no-backup", "--yes"); code == 0 || !strings.Contains(stderr, "--confirm") {
		t.Fatalf("--no-backup with only --yes: exit %d stderr %q; want a refusal asking for --confirm", code, stderr)
	}
	if len(*seen) != 0 {
		t.Fatalf("a refused switch sent %v", *seen)
	}
	if code, _, stderr := run(t, f, goodKey, "encryption", "switch", "--no-backup", "--confirm", "key-ring"); code != 0 {
		t.Fatalf("--no-backup --confirm key-ring: exit %d stderr %q", code, stderr)
	}
	if body := switchBody(t, *seen); body["withBackup"] != false {
		t.Fatalf("switch body %v", body)
	}

	*seen = nil
	if code, _, _ := run(t, f, goodKey, "encryption", "switch", "--no-backup", "--passphrase-file", pass, "--confirm", "key-ring"); code == 0 || len(*seen) != 0 {
		t.Fatalf("--no-backup with a passphrase file should be a usage error; exit %d, requests %v", code, *seen)
	}
}
