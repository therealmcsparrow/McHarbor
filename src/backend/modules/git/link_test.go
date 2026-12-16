// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package git

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

type allowAll struct{}

func (allowAll) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return true, nil
}

type denyAll struct{}

func (denyAll) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return false, nil
}

type linkFixture struct {
	sshFixture
	vault  *coresecrets.Service
	secret *coresecrets.Secret
	ctx    context.Context
}

func newLinkFixture(t *testing.T) *linkFixture {
	t.Helper()
	f := newSSHFixture(t)
	if _, err := f.svc.db.Exec("INSERT INTO users (id, username, password_hash) VALUES ('user1', 'user1', 'x')"); err != nil {
		t.Fatal(err)
	}
	f.svc.WithAuthorizer(allowAll{})
	vault := coresecrets.NewService(f.svc.db, f.svc.enc, allowAll{})
	sec, _, err := vault.Create(t.Context(), "user1", "", coresecrets.CreateRequest{
		Name: "GIT_TOKEN", Scope: coresecrets.ScopeGlobal, Value: "vault-v1",
	})
	if err != nil {
		t.Fatalf("creating secret: %v", err)
	}
	return &linkFixture{sshFixture: f, vault: vault, secret: sec, ctx: t.Context()}
}

func (f *linkFixture) linkedRepo(t *testing.T) *Repo {
	t.Helper()
	repo, err := f.svc.CreateRepo(f.ctx, "user1", CreateRepoInput{
		Name: "app", URL: "https://github.com/team/app.git", AuthType: "token", CredentialRefSecretID: f.secret.ID,
	})
	if err != nil {
		t.Fatalf("creating linked repository: %v", err)
	}
	return repo
}

func (f *linkFixture) sshRepo(t *testing.T, in CreateRepoInput) *Repo {
	t.Helper()
	key, _ := testKeyPEM(t)
	in.Name, in.URL, in.AuthType = "infra", "git@github.com:team/infra.git", "ssh_key"
	in.CredentialRef, in.HostKeys = key, hostPin(t)
	repo, err := f.svc.CreateRepo(f.ctx, "user1", in)
	if err != nil {
		t.Fatalf("creating ssh repository: %v", err)
	}
	return repo
}

func (f *linkFixture) secretVersion(t *testing.T) int {
	t.Helper()
	sec, err := f.vault.ByID(f.ctx, f.secret.ID)
	if err != nil {
		t.Fatal(err)
	}
	return sec.Version
}

func TestGitLinkThenUseSendsSecretValue(t *testing.T) {
	f := newLinkFixture(t)
	repo := f.linkedRepo(t)

	got, err := f.svc.credentialFor(f.ctx, repo.ID)
	if err != nil || got != "vault-v1" {
		t.Fatalf("credentialFor = %q %v, want vault-v1", got, err)
	}
	if _, _, err := f.vault.Rotate(f.ctx, "user1", "", f.secret.ID, coresecrets.RotateRequest{Value: "vault-v2"}); err != nil {
		t.Fatalf("rotating: %v", err)
	}
	auth, err := f.svc.authFor(f.ctx, repo)
	if err != nil {
		t.Fatalf("authFor: %v", err)
	}
	if basic, ok := auth.(interface{ String() string }); !ok || !strings.Contains(basic.String(), "git:*******") {
		t.Fatalf("authFor returned %T, want HTTP basic auth", auth)
	}
	got, err = f.svc.credentialFor(f.ctx, repo.ID)
	if err != nil || got != "vault-v2" {
		t.Fatalf("after rotate credentialFor = %q %v, want vault-v2", got, err)
	}
}

func TestGitSidecarLinksSendSecretValue(t *testing.T) {
	f := newLinkFixture(t)
	repo := f.sshRepo(t, CreateRepoInput{APITokenSecretID: f.secret.ID})

	got, err := f.svc.apiTokenFor(f.ctx, repo.ID)
	if err != nil || got != "vault-v1" {
		t.Fatalf("apiTokenFor = %q %v, want vault-v1", got, err)
	}
	_, _, token, err := f.svc.RemoteAccess(f.ctx, repo.ID)
	if err != nil || token != "vault-v1" {
		t.Fatalf("RemoteAccess token = %q %v, want vault-v1", token, err)
	}
	if !repo.APITokenSet || repo.APITokenLink == nil || repo.APITokenLink.SecretID != f.secret.ID {
		t.Fatalf("response does not show the token link: %+v", repo)
	}
}

func TestGitSaveWithoutFieldKeepsLink(t *testing.T) {
	f := newLinkFixture(t)
	repo := f.linkedRepo(t)

	name, empty, mask := "renamed", "", credentialMask
	for _, in := range []UpdateRepoInput{{Name: &name}, {CredentialRef: &empty}, {CredentialRef: &mask}} {
		if _, _, err := f.svc.UpdateRepo(f.ctx, "user1", repo.ID, in); err != nil {
			t.Fatalf("update %+v: %v", in, err)
		}
		got, err := f.svc.RepoByID(f.ctx, repo.ID)
		if err != nil || got.CredentialRefLink == nil || got.CredentialRefLink.SecretID != f.secret.ID {
			t.Fatalf("link lost after %+v: %+v %v", in, got, err)
		}
	}
	if cred, err := f.svc.credentialFor(f.ctx, repo.ID); err != nil || cred != "vault-v1" {
		t.Fatalf("credential = %q %v, want vault-v1", cred, err)
	}

	ssh := f.sshRepo(t, CreateRepoInput{APITokenSecretID: f.secret.ID})
	if _, _, err := f.svc.UpdateRepo(f.ctx, "user1", ssh.ID, UpdateRepoInput{APIToken: &empty}); err != nil {
		t.Fatalf("update with an empty token: %v", err)
	}
	if token, err := f.svc.apiTokenFor(f.ctx, ssh.ID); err != nil || token != "vault-v1" {
		t.Fatalf("an empty token on a linked field unlinked it: %q %v", token, err)
	}
}

func TestGitOwnValueOnLinkedFieldUnlinksAndLeavesSecret(t *testing.T) {
	f := newLinkFixture(t)
	repo := f.linkedRepo(t)
	before := f.secretVersion(t)

	own := "my-own"
	bad := "ext::sh -c x"
	if _, _, err := f.svc.UpdateRepo(f.ctx, "user1", repo.ID, UpdateRepoInput{CredentialRef: &own, URL: &bad}); err == nil {
		t.Fatal("an invalid URL was accepted")
	}
	got, err := f.svc.RepoByID(f.ctx, repo.ID)
	if err != nil || got.CredentialRefLink == nil {
		t.Fatalf("a refused update dropped the link: %+v %v", got, err)
	}

	_, changes, err := f.svc.UpdateRepo(f.ctx, "user1", repo.ID, UpdateRepoInput{CredentialRef: &own})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if !changes.Credential.Unlinked || changes.Credential.LinkedSecretID != "" {
		t.Fatalf("changes = %+v, want the implicit unlink reported", changes)
	}
	got, err = f.svc.RepoByID(f.ctx, repo.ID)
	if err != nil || got.CredentialRefLink != nil {
		t.Fatalf("link still present: %+v %v", got, err)
	}
	if cred, err := f.svc.credentialFor(f.ctx, repo.ID); err != nil || cred != "my-own" {
		t.Fatalf("credential = %q %v, want my-own", cred, err)
	}
	if after := f.secretVersion(t); after != before {
		t.Fatalf("the user secret version moved %d -> %d", before, after)
	}
	if err := f.vault.Delete(f.ctx, f.secret.ID, false); err != nil {
		t.Fatalf("the replaced link still pins the secret: %v", err)
	}
}

func TestGitResponseHasLinkNotValue(t *testing.T) {
	f := newLinkFixture(t)
	repo := f.linkedRepo(t)

	for _, path := range []string{"/git/" + repo.ID, "/git"} {
		status, body, _ := f.call(t, http.MethodGet, path, nil)
		if status != http.StatusOK {
			t.Fatalf("GET %s: %d %s", path, status, body)
		}
		if strings.Contains(body, "vault-v1") {
			t.Fatalf("GET %s carries the secret value: %s", path, body)
		}
		if !strings.Contains(body, `"credentialRefLink":{"secretId":"`+f.secret.ID+`"`) || !strings.Contains(body, `"name":"GIT_TOKEN"`) {
			t.Fatalf("GET %s has no link view: %s", path, body)
		}
	}
	status, body, env := f.call(t, http.MethodPut, "/git/"+repo.ID, map[string]any{"credentialRefUnlink": true})
	if status != http.StatusBadRequest || env["code"] != string(ErrGitUnlinkNeedsValue) {
		t.Fatalf("unlinking a token repository's only credential: %d %s", status, body)
	}
}

func TestGitMissingLinkedSecretErrorNamesIt(t *testing.T) {
	f := newLinkFixture(t)
	repo := f.linkedRepo(t)
	if _, err := f.svc.db.Exec("DELETE FROM secret_references WHERE secret_id = ?", f.secret.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.db.Exec("DELETE FROM secrets WHERE id = ?", f.secret.ID); err != nil {
		t.Fatal(err)
	}

	_, err := f.svc.credentialFor(f.ctx, repo.ID)
	if !errors.Is(err, coresecrets.ErrLinkedSecretMissing) || !strings.Contains(err.Error(), "app") {
		t.Fatalf("credentialFor error = %v, want ErrLinkedSecretMissing naming the repository", err)
	}
	status, body, env := f.call(t, http.MethodPost, "/git/"+repo.ID+"/sync", nil)
	if status != http.StatusConflict || env["code"] != string(ErrGitLinkedSecretMissing) {
		t.Fatalf("sync with a missing linked secret: %d %s", status, body)
	}
	_, getBody, _ := f.call(t, http.MethodGet, "/git/"+repo.ID, nil)
	if !strings.Contains(getBody, `"missing":true`) {
		t.Fatalf("the detail response does not mark the link missing: %s", getBody)
	}
}

func TestGitDeleteRowRemovesLinkReferences(t *testing.T) {
	f := newLinkFixture(t)
	repo := f.linkedRepo(t)
	if err := f.vault.Delete(f.ctx, f.secret.ID, true); !errors.Is(err, coresecrets.ErrLinkedInUse) {
		t.Fatalf("deleting a linked secret = %v, want ErrLinkedInUse", err)
	}
	if err := f.svc.DeleteRepo(f.ctx, repo.ID); err != nil {
		t.Fatalf("DeleteRepo: %v", err)
	}
	if err := f.vault.Delete(f.ctx, f.secret.ID, false); err != nil {
		t.Fatalf("the deleted repository still pins the secret: %v", err)
	}
}

func TestGitLinkRefusedLeavesNoRow(t *testing.T) {
	f := newLinkFixture(t)
	f.svc.WithAuthorizer(denyAll{})
	status, body, env := f.call(t, http.MethodPost, "/git", map[string]any{
		"name": "app", "url": "https://github.com/team/app.git", "authType": "token", "credentialRefSecretId": f.secret.ID,
	})
	if status != http.StatusForbidden || env["code"] != string(ErrGitLinkScopeDenied) {
		t.Fatalf("link without secrets.use: %d %s", status, body)
	}
	status, body, env = f.call(t, http.MethodPost, "/git", map[string]any{
		"name": "app", "url": "https://github.com/team/app.git", "authType": "token",
		"credentialRef": "x", "credentialRefSecretId": f.secret.ID,
	})
	if status != http.StatusBadRequest || env["code"] != string(ErrGitLinkAndValue) {
		t.Fatalf("value and secret together: %d %s", status, body)
	}
	var n int
	if err := f.svc.db.QueryRow("SELECT COUNT(*) FROM git_repos").Scan(&n); err != nil || n != 0 {
		t.Fatalf("a refused create left %d rows (%v)", n, err)
	}
}
