// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func secretSourcesServer(t *testing.T, testOK bool) (*fakeServer, *[]string, *map[string]any) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	created := map[string]any{}
	f := &fakeServer{bodies: map[string]string{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("reading body: %v", err)
		}
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.Path)
		mu.Unlock()
		switch r.Method + " " + strings.TrimSuffix(r.URL.Path, "/") {
		case "GET /api/secrets":
			ok(w, map[string]any{"items": []map[string]any{{"id": "cred1", "name": "BAO_TOKEN", "scope": "global"}}, "total": 1})
		case "GET /api/secrets/sources":
			ok(w, []map[string]any{{"id": "src1", "name": "bao", "providerType": "vault", "environmentId": "env-a", "mode": "copy", "available": true}})
		case "POST /api/secrets/sources":
			if err := json.Unmarshal(body, &created); err != nil {
				t.Errorf("decoding create body: %v", err)
			}
			ok(w, map[string]any{"id": "src2", "name": "bao"})
		case "POST /api/secrets/sources/src1/test":
			// The route gate must see the source's own environment, not whichever one is current.
			if got := r.URL.Query().Get("env"); got != "env-a" {
				t.Errorf("source test sent env=%q, want the source's env-a", got)
			}
			if testOK {
				ok(w, map[string]any{"ok": true})
			} else {
				ok(w, map[string]any{"ok": false, "reason": "denied"})
			}
		case "DELETE /api/secrets/sources/src1":
			ok(w, nil)
		case "POST /api/secrets/sources/sync":
			ok(w, map[string]any{"ref": "ext://bao/app#pw"})
		default:
			fail(w, http.StatusNotFound, "err.not_found", "no route "+r.Method+" "+r.URL.Path)
		}
	}))
	t.Cleanup(f.Close)
	return f, &seen, &created
}

// TestSecretSourceAddSendsAVaultReference: the login is resolved to a vault secret id and the
// settings travel as config; no plaintext credential leaves the CLI.
func TestSecretSourceAddSendsAVaultReference(t *testing.T) {
	f, _, created := secretSourcesServer(t, true)
	code, _, stderr := run(t, f, goodKey, "secrets", "source", "add", "bao", "--provider", "vault",
		"--credentials", "BAO_TOKEN", "--set", "address=https://bao.test", "--set", "mount=kv")
	if code != 0 {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
	c := *created
	if c["credentialsSecretId"] != "cred1" || c["providerType"] != "vault" || c["mode"] != "copy" {
		t.Errorf("create body %v", c)
	}
	cfg, _ := c["config"].(map[string]any)
	if cfg["address"] != "https://bao.test" || cfg["mount"] != "kv" {
		t.Errorf("config %v", cfg)
	}
	if code, _, _ := run(t, f, goodKey, "secrets", "source", "add", "bao", "--provider", "vault"); code == 0 {
		t.Error("add without a credentials secret was accepted")
	}
}

// TestSecretSourceTestFailsOnARefusal: a refused test is a non-zero exit naming the reason.
func TestSecretSourceTestFailsOnARefusal(t *testing.T) {
	f, _, _ := secretSourcesServer(t, false)
	code, _, stderr := run(t, f, goodKey, "secrets", "source", "test", "bao")
	if code == 0 || !strings.Contains(stderr, "denied") {
		t.Fatalf("exit %d stderr %q; want a failure naming the reason", code, stderr)
	}
	f2, _, _ := secretSourcesServer(t, true)
	if code, _, stderr := run(t, f2, goodKey, "secrets", "source", "test", "bao"); code != 0 {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
}

// TestSecretSourceRemoveNeedsConfirm: removal is irreversible and refuses without --confirm.
func TestSecretSourceRemoveNeedsConfirm(t *testing.T) {
	f, seen, _ := secretSourcesServer(t, true)
	if code, _, _ := run(t, f, goodKey, "secrets", "source", "remove", "bao"); code == 0 {
		t.Fatal("remove without --confirm succeeded")
	}
	for _, s := range *seen {
		if strings.HasPrefix(s, "DELETE") {
			t.Fatalf("a DELETE was sent without confirmation: %v", *seen)
		}
	}
	if code, _, stderr := run(t, f, goodKey, "secrets", "source", "remove", "bao", "--confirm", "bao"); code != 0 {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
	if !strings.Contains(strings.Join(*seen, "\n"), "DELETE /api/secrets/sources/src1") {
		t.Errorf("requests %v; want the source deleted by id", *seen)
	}
}

// TestSecretSyncPostsTheReference: sync strips the ${secret:...} wrapper and refuses a vault name.
func TestSecretSyncPostsTheReference(t *testing.T) {
	f, seen, _ := secretSourcesServer(t, true)
	if code, _, stderr := run(t, f, goodKey, "secrets", "sync", "${secret:ext://bao/app#pw}"); code != 0 {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
	if !strings.Contains(strings.Join(*seen, "\n"), "POST /api/secrets/sources/sync") {
		t.Errorf("requests %v", *seen)
	}
	if code, _, _ := run(t, f, goodKey, "secrets", "sync", "DB_PASSWORD"); code == 0 {
		t.Error("sync of a vault name was accepted")
	}
}

// TestSecretSourceDanglingListsTheReferencesThatWillFail: the resource, its reference and why it no
// longer resolves are printed.
func TestSecretSourceDanglingListsTheReferencesThatWillFail(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/secrets/sources/dangling": func(w http.ResponseWriter, _ string) {
			ok(w, []map[string]any{{"source": "bao", "ref": "ext://bao/kv/db", "reason": "removed", "resourceType": "stack", "resourceId": "s1", "resourceName": "shop"}})
		},
	})
	code, out, stderr := run(t, f, goodKey, "secrets", "source", "dangling")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"shop", "ext://bao/kv/db", "removed"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}
