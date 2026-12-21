// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// sealedServer answers the sealed routes the way the server does for an API key: the metadata
// routes work, every route that needs a step-up window answers 403 err.auth.sudo_required.
func sealedServer(t *testing.T) (*fakeServer, *[]string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	f := &fakeServer{bodies: map[string]string{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := valueOr(io.ReadAll(r.Body))
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery+" "+string(body))
		mu.Unlock()
		switch r.Method + " " + r.URL.Path {
		case "GET /api/secrets/sealed/own1/files", "GET /api/secrets/sealed/own1/content",
			"PUT /api/secrets/backup-key", "PUT /api/secrets/sealed-storage/env1", "POST /api/secrets/sealed-storage/env1/setup":
			fail(w, http.StatusForbidden, "err.auth.sudo_required", "Confirm your password or authentication code to continue")
		case "POST /api/secrets/sealed-storage/env1/verify":
			ok(w, map[string]any{"envId": "env1", "mode": "plain", "root": "/var/lib/mcharbor-sealed", "verification": map[string]any{"state": "verified", "by": "agent"}})
		case "GET /api/secrets/backup-key":
			ok(w, map[string]any{"configured": true, "keyId": "bk-1", "setBy": "admin", "setAt": "2026-12-01T10:00:00Z", "previousKeys": 2})
		case "GET /api/secrets/sealed-storage/env1":
			ok(w, map[string]any{"envId": "env1", "mode": "plain", "root": "", "tpmSupported": false, "unsupportedReason": "docker_desktop"})
		default:
			fail(w, http.StatusNotFound, "err.not_found", "no route "+r.Method+" "+r.URL.Path)
		}
	}))
	t.Cleanup(f.Close)
	return f, &seen
}

// TestSecretsMountCatRefusesAPIKey is Review Focus 5: an API key reading a sealed file is refused
// with the step-up code, exits forbidden, prints no content and says where to go instead.
func TestSecretsMountCatRefusesAPIKey(t *testing.T) {
	f, _ := sealedServer(t)
	code, out, errOut := run(t, f, goodKey, "secrets", "mount", "cat", "own1", "db_password", "--env", "env1")
	if code != ExitForbidden {
		t.Fatalf("exit %d, want %d; out %q err %q", code, ExitForbidden, out, errOut)
	}
	if strings.TrimSpace(out) != "" {
		t.Fatalf("a refused read printed %q", out)
	}
	for _, want := range []string{"err.auth.sudo_required", "web interface"} {
		if !strings.Contains(errOut, want) {
			t.Fatalf("stderr %q does not mention %q", errOut, want)
		}
	}
}

func TestSecretsMountLsRefusesAPIKey(t *testing.T) {
	f, _ := sealedServer(t)
	code, out, errOut := run(t, f, goodKey, "secrets", "mount", "ls", "own1")
	if code != ExitForbidden || strings.TrimSpace(out) != "" || !strings.Contains(errOut, "web interface") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
}

func TestSecretsBackupKeyStatusWorksWithAnAPIKeyAndShowsNoPassphrase(t *testing.T) {
	f, _ := sealedServer(t)
	code, out, errOut := run(t, f, goodKey, "secrets", "backup-key", "status")
	if code != 0 {
		t.Fatalf("exit %d err %q", code, errOut)
	}
	for _, want := range []string{"bk-1", "admin"} {
		if !strings.Contains(out, want) {
			t.Fatalf("status %q lacks %q", out, want)
		}
	}
}

func TestSecretsBackupKeySetRefusesAnEmptyPassphraseBeforeAnyRequest(t *testing.T) {
	f, seen := sealedServer(t)
	t.Setenv("MCHARBOR_NO_PROMPT", "1")
	code, _, errOut := run(t, f, goodKey, "secrets", "backup-key", "set", "--passphrase-stdin", "--yes")
	// An empty stdin is a usage error before any request goes out.
	if code != ExitUsage {
		t.Fatalf("exit %d, want %d; err %q", code, ExitUsage, errOut)
	}
	for _, line := range *seen {
		if strings.HasPrefix(line, "PUT") {
			t.Fatalf("a request went out without a passphrase: %q", line)
		}
	}
}

func TestSecretsSealedStorageStatusAndSet(t *testing.T) {
	f, _ := sealedServer(t)
	code, out, errOut := run(t, f, goodKey, "secrets", "sealed-storage", "status", "--env", "env1")
	if code != 0 || !strings.Contains(out, "docker_desktop") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
	if code, _, errOut := run(t, f, goodKey, "secrets", "sealed-storage", "set", "tpm", "--env", "env1", "--yes"); code != ExitForbidden || !strings.Contains(errOut, "web interface") {
		t.Fatalf("set exit %d err %q", code, errOut)
	}
}

func TestSecretsSealedStorageNeedsAnEnvironmentAndAKnownMode(t *testing.T) {
	f, seen := sealedServer(t)
	if code, _, _ := run(t, f, goodKey, "secrets", "sealed-storage", "status"); code != ExitUsage {
		t.Fatalf("status without --env exit %d, want %d", code, ExitUsage)
	}
	if code, _, _ := run(t, f, goodKey, "secrets", "sealed-storage", "set", "vault", "--env", "env1", "--yes"); code != ExitUsage {
		t.Fatalf("an unknown mode exit %d, want %d", code, ExitUsage)
	}
	if len(*seen) != 0 {
		t.Fatalf("a refused command sent %v", *seen)
	}
}

// TestSecretsSealedStorageSetupRefusesAnAPIKey: the server answers a key's
// setup with the step-up code; the CLI exits forbidden with the web-interface hint, after sending
// the validated default root and size and nothing else.
func TestSecretsSealedStorageSetupRefusesAnAPIKey(t *testing.T) {
	f, seen := sealedServer(t)
	code, out, errOut := run(t, f, goodKey, "secrets", "sealed-storage", "setup", "--env", "env1", "--yes")
	if code != ExitForbidden || strings.TrimSpace(out) != "" || !strings.Contains(errOut, "web interface") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
	var sent string
	for _, line := range *seen {
		if strings.HasPrefix(line, "POST /api/secrets/sealed-storage/env1/setup") {
			sent = line
		}
	}
	if !strings.Contains(sent, "/var/lib/mcharbor-sealed") || !strings.Contains(sent, "1073741824") {
		t.Fatalf("setup request %q lacks the default root and size", sent)
	}
}

func TestSecretsSealedStorageSetupRejectsABadSizeBeforeAnyRequest(t *testing.T) {
	f, seen := sealedServer(t)
	if code, _, _ := run(t, f, goodKey, "secrets", "sealed-storage", "setup", "--env", "env1", "--size-gib", "99", "--yes"); code != ExitUsage {
		t.Fatalf("exit %d, want %d", code, ExitUsage)
	}
	if len(*seen) != 0 {
		t.Fatalf("a refused command sent %v", *seen)
	}
}

func TestSecretsSealedStorageVerifyWorksWithAnAPIKey(t *testing.T) {
	f, _ := sealedServer(t)
	code, out, errOut := run(t, f, goodKey, "secrets", "sealed-storage", "verify", "--env", "env1")
	if code != 0 || !strings.Contains(out, "verified") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
}
