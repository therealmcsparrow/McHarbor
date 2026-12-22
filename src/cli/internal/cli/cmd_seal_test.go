// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func sealServer(t *testing.T) (*fakeServer, *[]string) {
	t.Helper()
	var seen []string
	f := &fakeServer{bodies: map[string]string{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			fail(w, http.StatusBadRequest, "err.invalid_body", err.Error())
			return
		}
		seen = append(seen, r.Method+" "+r.URL.Path+" "+string(body))
		switch {
		case r.URL.Path == "/api/seal/status":
			ok(w, map[string]any{"state": "sealed", "sealed": true, "enabled": true, "mode": "shamir", "nodeId": "node-1", "shares": map[string]any{"have": 1, "need": 3}})
		case strings.Contains(string(body), "wrong"):
			fail(w, http.StatusBadRequest, "err.seal.bad_credential", "The passphrase or recovery key is not correct")
		case strings.Contains(string(body), "MHS1"):
			ok(w, map[string]any{"state": "sealed", "shares": map[string]any{"have": 2, "need": 3}})
		default:
			ok(w, map[string]any{"state": "unsealed"})
		}
	}))
	t.Cleanup(f.Close)
	return f, &seen
}

func withStdin(t *testing.T, text string) {
	t.Helper()
	old, oldTTY := stdin, stdinIsTerminal
	t.Cleanup(func() { stdin, stdinIsTerminal = old, oldTTY })
	stdin, stdinIsTerminal = strings.NewReader(text), func() bool { return false }
}

// TestUnsealSendsOneCredentialWithoutAKey: no API key is needed, the credential goes in the body exactly
// as given and never into the output, and a refusal is a non-zero exit.
func TestUnsealSendsOneCredentialWithoutAKey(t *testing.T) {
	f, seen := sealServer(t)
	withStdin(t, " spaced passphrase \n")
	code, stdout, stderr := run(t, f, "", "unseal", "--stdin")
	if code != 0 || !strings.Contains(stdout, "unsealed") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got := (*seen)[len(*seen)-1]; got != `POST /api/seal/unseal {"passphrase":" spaced passphrase "}` {
		t.Fatalf("request = %s", got)
	}
	if strings.Contains(stdout+stderr, "spaced") {
		t.Fatal("the passphrase was printed")
	}
	withStdin(t, "MHS1-seal-2-ABC\n")
	if code, stdout, _ = run(t, f, "", "unseal", "--share"); code != 0 || !strings.Contains(stdout, "2 of 3") {
		t.Fatalf("a share: exit %d, stdout %q", code, stdout)
	}
	withStdin(t, "wrong\n")
	if code, _, stderr = run(t, f, "", "unseal"); code == 0 || !strings.Contains(stderr, "not correct") {
		t.Fatalf("a wrong passphrase: exit %d, stderr %q", code, stderr)
	}
	before := len(*seen)
	withStdin(t, "")
	if code, _, _ = run(t, f, "", "unseal"); code == 0 || len(*seen) != before {
		t.Fatal("an empty credential reached the server")
	}
	if code, _, _ = run(t, f, "", "unseal", "--share", "--recovery"); code == 0 {
		t.Fatal("--share with --recovery was accepted")
	}
}

func TestSealStatusNeedsNoKey(t *testing.T) {
	f, _ := sealServer(t)
	code, stdout, stderr := run(t, f, "", "seal", "status")
	if code != 0 || !strings.Contains(stdout, "sealed") || !strings.Contains(stdout, "1 of 3") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}
