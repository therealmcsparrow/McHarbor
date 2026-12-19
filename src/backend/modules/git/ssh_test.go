// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package git

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"encoding/pem"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/ssh"
	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/config"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/egress"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/gitssh"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

type sshFixture struct {
	mux  *chi.Mux
	svc  *Service
	logs *bytes.Buffer
}

func newSSHFixture(t *testing.T) sshFixture {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "git.db")+"?_pragma=foreign_keys(0)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Log(err)
		}
	})
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	enc, err := encryption.New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	app := &router.AppDeps{
		DB:         database,
		Encryption: enc,
		Config:     &config.Config{DataDir: t.TempDir()},
		Logger:     slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		AuditLog:   audit.NewLogger(database, "test"),
	}
	h := NewHandler(app)
	mux := chi.NewRouter()
	// In production these routes sit behind the auth middleware, so a caller is always present; the
	// vault's link check refuses a request with none.
	mux.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := context.WithValue(r.Context(), auth.UserContextKey, &auth.User{ID: "user1", Username: "user1"})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	})
	mux.Get("/git", h.HandleListRepos)
	mux.Post("/git", h.HandleCreateRepo)
	mux.Post("/git/fetch-host-key", h.HandleFetchHostKey)
	mux.Get("/git/{id}", h.HandleGetRepo)
	mux.Put("/git/{id}", h.HandleUpdateRepo)
	mux.Post("/git/{id}/sync", h.HandleSync)
	return sshFixture{mux: mux, svc: h.service, logs: logs}
}

func (f sshFixture) call(t *testing.T, method, path string, body any) (int, string, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	var env map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil && rec.Body.Len() > 0 {
		t.Fatalf("decoding %s %s: %v (%s)", method, path, err, rec.Body.String())
	}
	return rec.Code, rec.Body.String(), env
}

func testKeyPEM(t *testing.T) (string, string) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	text := string(pem.EncodeToMemory(block))
	// The second line is base64 of the key itself: if it shows up anywhere, the key leaked.
	return text, strings.Split(text, "\n")[1]
}

func hostPin(t *testing.T) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return "169.254.169.254 " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
}

// TestSSHRepositoryRefusals: each misconfiguration is refused with its own code before
// anything is stored.
func TestSSHRepositoryRefusals(t *testing.T) {
	f := newSSHFixture(t)
	key, _ := testKeyPEM(t)
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	locked, err := ssh.MarshalPrivateKeyWithPassphrase(priv, "", []byte("passphrase"))
	if err != nil {
		t.Fatal(err)
	}
	pin := hostPin(t)
	cases := []struct {
		name string
		body CreateRepoInput
		code string
	}{
		{"no pin", CreateRepoInput{Name: "a", URL: "git@github.com:t/a.git", AuthType: "ssh_key", CredentialRef: key}, "err.git.ssh_host_key_not_pinned"},
		{"token on ssh", CreateRepoInput{Name: "a", URL: "git@github.com:t/a.git", AuthType: "token", CredentialRef: "tok"}, "err.git.ssh_auth_mismatch"},
		{"ssh key on https", CreateRepoInput{Name: "a", URL: "https://github.com/t/a.git", AuthType: "ssh_key", CredentialRef: key, HostKeys: pin}, "err.git.ssh_auth_mismatch"},
		{"option injection", CreateRepoInput{Name: "a", URL: "git@github.com:-oProxyCommand=x", AuthType: "ssh_key", CredentialRef: key, HostKeys: pin}, "err.git.ssh_invalid_url"},
		{"ext transport", CreateRepoInput{Name: "a", URL: "ext::sh -c x", AuthType: "none"}, "err.git.ssh_invalid_url"},
		{"wildcard pin", CreateRepoInput{Name: "a", URL: "git@github.com:t/a.git", AuthType: "ssh_key", CredentialRef: key, HostKeys: "*" + strings.TrimPrefix(pin, "169.254.169.254")}, "err.git.ssh_invalid_host_keys"},
		{"passphrase key", CreateRepoInput{Name: "a", URL: "git@github.com:t/a.git", AuthType: "ssh_key", CredentialRef: string(pem.EncodeToMemory(locked)), HostKeys: pin}, "err.git.ssh_key_passphrase"},
		{"no key", CreateRepoInput{Name: "a", URL: "git@github.com:t/a.git", AuthType: "ssh_key", HostKeys: pin}, "err.git.ssh_key_required"},
	}
	for _, tc := range cases {
		status, _, env := f.call(t, http.MethodPost, "/git", tc.body)
		if status != http.StatusBadRequest || env["code"] != tc.code {
			t.Errorf("%s: status %d code %v, want 400 %s", tc.name, status, env["code"], tc.code)
		}
	}
	items, total, err := f.svc.ListReposContext(context.Background(), 1, 25)
	if err != nil || total != 0 || len(items) != 0 {
		t.Fatalf("a refused repository was stored: %d rows, %v", total, err)
	}
}

// TestSSHKeyNeverLeavesTheServer: the key is absent from every response and every log line,
// survives an update that does not resend it, and an unreachable host is refused by egress.
func TestSSHKeyNeverLeavesTheServer(t *testing.T) {
	t.Setenv(egress.GitAllowEnv, "")
	f := newSSHFixture(t)
	key, keyBody := testKeyPEM(t)
	pin := hostPin(t)
	status, body, env := f.call(t, http.MethodPost, "/git", CreateRepoInput{
		Name: "infra", URL: "ssh://git@169.254.169.254/team/infra.git", AuthType: "ssh_key", CredentialRef: key, HostKeys: pin,
	})
	if status != http.StatusCreated {
		t.Fatalf("create: %d %s", status, body)
	}
	data, ok := env["data"].(map[string]any)
	if !ok {
		t.Fatalf("create returned no repository: %s", body)
	}
	id, _ := data["id"].(string)
	if data["credentialRef"] != credentialMask || data["hostKeys"] != pin {
		t.Fatalf("create response: credentialRef %v hostKeys %v", data["credentialRef"], data["hostKeys"])
	}
	putStatus, putBody, _ := f.call(t, http.MethodPut, "/git/"+id, map[string]any{"name": "infra-2"})
	if putStatus != http.StatusOK {
		t.Fatalf("an update that does not resend the key: %d %s", putStatus, putBody)
	}
	_, getBody, _ := f.call(t, http.MethodGet, "/git/"+id, nil)
	_, listBody, _ := f.call(t, http.MethodGet, "/git", nil)
	syncStatus, syncBody, syncEnv := f.call(t, http.MethodPost, "/git/"+id+"/sync", nil)
	if syncStatus != http.StatusBadRequest || syncEnv["code"] != "err.git.destination_refused" {
		t.Fatalf("sync to the metadata address: %d %s, want 400 err.git.destination_refused", syncStatus, syncBody)
	}
	for name, text := range map[string]string{
		"create": body, "update": putBody, "get": getBody, "list": listBody, "sync": syncBody, "logs": f.logs.String(),
	} {
		if strings.Contains(text, keyBody) || strings.Contains(text, "PRIVATE KEY") {
			t.Fatalf("%s carries the private key: %s", name, text)
		}
	}
	repo, err := f.svc.RepoByID(context.Background(), id)
	if err != nil || repo == nil {
		t.Fatal(err)
	}
	if _, err := f.svc.authFor(context.Background(), repo); err != nil {
		t.Fatalf("the key did not survive an update that did not resend it: %v", err)
	}
	if _, ok := mustAuth(t, f, repo).(*gitssh.Auth); !ok {
		t.Fatal("an ssh_key repository did not get pinned SSH auth")
	}
}

func mustAuth(t *testing.T, f sshFixture, repo *Repo) any {
	t.Helper()
	auth, err := f.svc.authFor(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	return auth
}

// TestFetchHostKeyRouteRefusesWithoutDialling: a bad URL and the metadata address are refused
// by the route with their own codes, and nothing is stored either way.
func TestFetchHostKeyRouteRefusesWithoutDialling(t *testing.T) {
	t.Setenv(egress.GitAllowEnv, "")
	f := newSSHFixture(t)
	for url, code := range map[string]string{
		"git@-oProxyCommand=x:r.git":        "err.git.ssh_invalid_url",
		"https://github.com/t/a.git":        "err.git.ssh_invalid_url",
		"ssh://git@169.254.169.254/t/a.git": "err.git.destination_refused",
		"git@169.254.169.254:t/a.git":       "err.git.destination_refused",
	} {
		status, body, env := f.call(t, http.MethodPost, "/git/fetch-host-key", FetchHostKeyInput{URL: url})
		if status != http.StatusBadRequest || env["code"] != code {
			t.Errorf("%s: %d %s, want 400 %s", url, status, body, code)
		}
	}
	if _, total, err := f.svc.ListReposContext(context.Background(), 1, 25); err != nil || total != 0 {
		t.Fatalf("the fetch stored something: %d, %v", total, err)
	}
}
