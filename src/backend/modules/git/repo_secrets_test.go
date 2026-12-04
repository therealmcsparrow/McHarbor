// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package git

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"net/http"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/gitssh"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

const (
	testAPIToken   = "glpat-forge-api-token-0123456789" //nolint:gosec // G101: a test fixture, not a credential
	testPassphrase = "correct horse battery staple"     //nolint:gosec // G101: a test fixture, not a credential
)

func lockedKeyPEM(t *testing.T, passphrase string) string {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKeyWithPassphrase(priv, "", []byte(passphrase))
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(block))
}

// TestSSHRepositoryAPITokenAndPassphraseRoundTrip: an encrypted key opens with its stored
// passphrase, RemoteAccess hands the separate API token to the forge callers, neither secret is
// ever returned, both are ciphertext at rest, and both survive vault adoption.
func TestSSHRepositoryAPITokenAndPassphraseRoundTrip(t *testing.T) {
	f := newSSHFixture(t)
	ctx := context.Background()
	status, body, env := f.call(t, http.MethodPost, "/git", CreateRepoInput{
		Name: "infra", URL: "git@github.com:team/infra.git", AuthType: "ssh_key",
		CredentialRef: lockedKeyPEM(t, testPassphrase), HostKeys: hostPin(t),
		APIToken: testAPIToken, SSHPassphrase: testPassphrase,
	})
	if status != http.StatusCreated {
		t.Fatalf("create: %d %s", status, body)
	}
	data, _ := env["data"].(map[string]any)
	id, _ := data["id"].(string)
	if data["apiTokenSet"] != true || data["sshPassphraseSet"] != true {
		t.Fatalf("create response does not say both secrets are set: %s", body)
	}
	_, getBody, _ := f.call(t, http.MethodGet, "/git/"+id, nil)
	_, listBody, _ := f.call(t, http.MethodGet, "/git", nil)
	for name, text := range map[string]string{"create": body, "get": getBody, "list": listBody, "logs": f.logs.String()} {
		if strings.Contains(text, testAPIToken) || strings.Contains(text, testPassphrase) {
			t.Fatalf("%s carries a write-only secret: %s", name, text)
		}
	}

	var storedToken, storedPass string
	if err := f.svc.db.QueryRowContext(ctx, `SELECT api_token, ssh_passphrase FROM git_repos WHERE id = ?`, id).
		Scan(&storedToken, &storedPass); err != nil {
		t.Fatal(err)
	}
	if !encryption.IsEncrypted(storedToken) || !encryption.IsEncrypted(storedPass) {
		t.Fatalf("the token or passphrase is not ciphertext at rest: %q %q", storedToken, storedPass)
	}

	assertRemote := func(stage, wantToken string) {
		t.Helper()
		_, auth, token, err := f.svc.RemoteAccess(ctx, id)
		if err != nil {
			t.Fatalf("%s: RemoteAccess: %v", stage, err)
		}
		if _, ok := auth.(*gitssh.Auth); !ok {
			t.Fatalf("%s: the encrypted key did not open with its stored passphrase", stage)
		}
		if token != wantToken {
			t.Fatalf("%s: RemoteAccess token = %q, want %q", stage, token, wantToken)
		}
	}
	assertRemote("after create", testAPIToken)

	if err := secrets.NewService(f.svc.db, f.svc.enc, nil).AdoptAll(ctx); err != nil {
		t.Fatalf("adopt: %v", err)
	}
	var tokenSecret, passSecret *string
	if err := f.svc.db.QueryRowContext(ctx,
		`SELECT api_token_secret_id, ssh_passphrase_secret_id FROM git_repos WHERE id = ?`, id).
		Scan(&tokenSecret, &passSecret); err != nil {
		t.Fatal(err)
	}
	if tokenSecret == nil || passSecret == nil {
		t.Fatal("the vault did not adopt the API token and the passphrase")
	}
	assertRemote("after adoption", testAPIToken)

	status, body, env = f.call(t, http.MethodPut, "/git/"+id, map[string]any{"sshPassphrase": "wrong"})
	if status != http.StatusBadRequest || env["code"] != "err.git.ssh_key_passphrase" {
		t.Fatalf("a passphrase that does not open the stored key: %d %s", status, body)
	}
	assertRemote("after a refused passphrase", testAPIToken)

	status, body, env = f.call(t, http.MethodPut, "/git/"+id, map[string]any{"apiToken": ""})
	if status != http.StatusOK {
		t.Fatalf("clearing the token: %d %s", status, body)
	}
	if data, _ := env["data"].(map[string]any); data["apiTokenSet"] != false || data["sshPassphraseSet"] != true {
		t.Fatalf("clearing the token: %s", body)
	}
	assertRemote("after clearing the token", "")
}

// TestNonSSHRepositoryDropsTheSidecarSecrets: a token or basic repository has its own
// credential, so an API token or passphrase sent with it is not stored.
func TestNonSSHRepositoryDropsTheSidecarSecrets(t *testing.T) {
	f := newSSHFixture(t)
	status, body, env := f.call(t, http.MethodPost, "/git", CreateRepoInput{
		Name: "app", URL: "https://github.com/team/app.git", AuthType: "token", CredentialRef: "tok",
		APIToken: testAPIToken, SSHPassphrase: testPassphrase,
	})
	if status != http.StatusCreated {
		t.Fatalf("create: %d %s", status, body)
	}
	if data, _ := env["data"].(map[string]any); data["apiTokenSet"] != false || data["sshPassphraseSet"] != false {
		t.Fatalf("a token repository kept the SSH sidecar secrets: %s", body)
	}
}
