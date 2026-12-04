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

const (
	repoFP   = "SHA256:+DiY3wvvV6TuJJhbpZisF/zLDA0zPMSvHdkr4UvCOqU"
	repoLine = "github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
	repoKey  = "-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXktdjEAAAAAsecretmaterial\n-----END OPENSSH PRIVATE KEY-----\n"
)

type repoCall struct{ method, path, body string }

func gitRepoServer(t *testing.T, existingPins string) (*fakeServer, func() []repoCall) {
	t.Helper()
	var mu sync.Mutex
	var calls []repoCall
	f := &fakeServer{bodies: map[string]string{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		mu.Lock()
		calls = append(calls, repoCall{r.Method, r.URL.Path, string(raw)})
		mu.Unlock()
		switch r.Method + " " + r.URL.Path {
		case "POST /api/git/fetch-host-key":
			ok(w, map[string]any{"url": "git@github.com:t/a.git", "keys": []map[string]string{
				{"algorithm": "ssh-ed25519", "fingerprint": repoFP, "knownHostsLine": repoLine},
			}})
		case "GET /api/git/repo1":
			ok(w, map[string]any{"id": "repo1", "hostKeys": existingPins, "credentialRef": "••••••••"})
		case "PUT /api/git/repo1":
			ok(w, map[string]any{"id": "repo1"})
		case "POST /api/git":
			w.WriteHeader(http.StatusCreated)
			ok(w, map[string]any{"id": "repo2"})
		default:
			fail(w, http.StatusNotFound, "err.not_found", "no route")
		}
	}))
	t.Cleanup(f.Close)
	return f, func() []repoCall {
		mu.Lock()
		defer mu.Unlock()
		return append([]repoCall(nil), calls...)
	}
}

// TestFetchHostKeyPrintsAndStoresNothing: without --pin only the fetch is sent.
func TestFetchHostKeyPrintsAndStoresNothing(t *testing.T) {
	f, calls := gitRepoServer(t, "")
	code, stdout, stderr := run(t, f, goodKey, "gitops", "repo", "fetch-host-key", "git@github.com:t/a.git")
	if code != 0 || !strings.Contains(stdout, repoFP) || !strings.Contains(stderr, "Nothing was stored") {
		t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
	}
	if got := calls(); len(got) != 1 || got[0].path != "/api/git/fetch-host-key" {
		t.Fatalf("calls %v; want only the fetch", got)
	}
}

// TestFetchHostKeyPinAppendsTheConfirmedLine: --pin with the offered fingerprint adds that
// key's line to the repository's existing pins, and a fingerprint not offered pins nothing.
func TestFetchHostKeyPinAppendsTheConfirmedLine(t *testing.T) {
	f, calls := gitRepoServer(t, "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	code, _, stderr := run(t, f, goodKey, "--yes", "gitops", "repo", "fetch-host-key", "git@github.com:t/a.git", "--repo", "repo1", "--pin", repoFP)
	if code != 0 {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
	got := calls()
	last := got[len(got)-1]
	var body map[string]string
	if err := json.Unmarshal([]byte(last.body), &body); err != nil || last.method != http.MethodPut {
		t.Fatalf("last call %v: %v", last, err)
	}
	if body["hostKeys"] != "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA\n"+repoLine || len(body) != 1 {
		t.Fatalf("PUT body %v; want the existing pin plus the confirmed line only", body)
	}

	f2, calls2 := gitRepoServer(t, "")
	other := "SHA256:BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	code, _, stderr = run(t, f2, goodKey, "--yes", "gitops", "repo", "fetch-host-key", "git@github.com:t/a.git", "--repo", "repo1", "--pin", other)
	if code == 0 || !strings.Contains(stderr, "nothing was pinned") {
		t.Fatalf("exit %d stderr %q; want a refusal", code, stderr)
	}
	for _, c := range calls2() {
		if c.method == http.MethodPut {
			t.Fatalf("a fingerprint the server did not offer was pinned: %v", c)
		}
	}
}

// TestFetchHostKeyPinNeedsConfirmation: pinning is a trust decision, so it asks unless --yes.
func TestFetchHostKeyPinNeedsConfirmation(t *testing.T) {
	f, calls := gitRepoServer(t, "")
	code, _, _ := run(t, f, goodKey, "gitops", "repo", "fetch-host-key", "git@github.com:t/a.git", "--repo", "repo1", "--pin", repoFP)
	if code == 0 {
		t.Fatal("pinned without confirmation")
	}
	for _, c := range calls() {
		if c.method == http.MethodPut {
			t.Fatalf("PUT sent without confirmation: %v", c)
		}
	}
}

// TestRepoCreateReadsTheKeyFromAFile: the key travels from the file in the body, auth becomes
// ssh_key, the pins are joined one per line, and an SSH repository without a pin is refused
// before any request.
func TestRepoCreateReadsTheKeyFromAFile(t *testing.T) {
	dir := t.TempDir()
	keyFile := filepath.Join(dir, "deploy_key")
	if err := os.WriteFile(keyFile, []byte(repoKey), 0o600); err != nil {
		t.Fatal(err)
	}
	hostsFile := filepath.Join(dir, "pins")
	if err := os.WriteFile(hostsFile, []byte(repoLine+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, calls := gitRepoServer(t, "")
	code, stdout, stderr := run(t, f, goodKey, "gitops", "repo", "create", "--name", "infra", "--url", "git@github.com:t/a.git",
		"--ssh-key-file", keyFile, "--known-hosts-file", hostsFile, "--host-key", repoFP)
	if code != 0 {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
	if strings.Contains(stdout+stderr, "secretmaterial") {
		t.Fatal("the key was printed")
	}
	got := calls()
	var body map[string]any
	if err := json.Unmarshal([]byte(got[0].body), &body); err != nil {
		t.Fatal(err)
	}
	if body["authType"] != "ssh_key" || body["credentialRef"] != repoKey || body["hostKeys"] != repoLine+"\n"+repoFP {
		t.Fatalf("body %v", body)
	}

	f2, calls2 := gitRepoServer(t, "")
	code, _, stderr = run(t, f2, goodKey, "gitops", "repo", "create", "--name", "infra", "--url", "git@github.com:t/a.git", "--ssh-key-file", keyFile)
	if code == 0 || !strings.Contains(stderr, "pinned host key") || len(calls2()) != 0 {
		t.Fatalf("exit %d stderr %q calls %v; want a refusal before any request", code, stderr, calls2())
	}
}

// TestRepoSidecarSecretsComeFromFiles: the API token and passphrase are read from files with the
// trailing newline dropped, the clear flags send an empty value, and a file plus its clear flag
// is refused before any request.
func TestRepoSidecarSecretsComeFromFiles(t *testing.T) {
	dir := t.TempDir()
	tokenFile := filepath.Join(dir, "token")
	passFile := filepath.Join(dir, "pass")
	if err := os.WriteFile(tokenFile, []byte("forge-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(passFile, []byte("key passphrase\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, calls := gitRepoServer(t, "")
	code, stdout, stderr := run(t, f, goodKey, "--yes", "gitops", "repo", "update", "repo1",
		"--api-token-file", tokenFile, "--ssh-passphrase-file", passFile)
	if code != 0 {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
	if strings.Contains(stdout+stderr, "forge-token") || strings.Contains(stdout+stderr, "key passphrase") {
		t.Fatal("a secret was printed")
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(calls()[0].body), &body); err != nil {
		t.Fatal(err)
	}
	if body["apiToken"] != "forge-token" || body["sshPassphrase"] != "key passphrase" {
		t.Fatalf("body %v", body)
	}

	f2, calls2 := gitRepoServer(t, "")
	if code, _, stderr := run(t, f2, goodKey, "--yes", "gitops", "repo", "update", "repo1", "--clear-api-token"); code != 0 {
		t.Fatalf("clear: exit %d stderr %q", code, stderr)
	}
	body = nil
	if err := json.Unmarshal([]byte(calls2()[0].body), &body); err != nil {
		t.Fatal(err)
	}
	if v, ok := body["apiToken"]; !ok || v != "" || len(body) != 1 {
		t.Fatalf("clear body %v; want only an empty apiToken", body)
	}

	f3, calls3 := gitRepoServer(t, "")
	code, _, _ = run(t, f3, goodKey, "--yes", "gitops", "repo", "update", "repo1", "--api-token-file", tokenFile, "--clear-api-token")
	if code == 0 || len(calls3()) != 0 {
		t.Fatalf("a token file with --clear-api-token: exit %d calls %v; want a refusal before any request", code, calls3())
	}
}
