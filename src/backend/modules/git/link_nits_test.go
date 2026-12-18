// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package git

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// allowFirst grants the first n permission questions and refuses the rest, so a
// request can pass its checks and then fail in a later step.
type allowFirst struct {
	n     int64
	asked atomic.Int64
}

func (a *allowFirst) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return a.asked.Add(1) <= a.n, nil
}

func (f *linkFixture) secretNamed(t *testing.T, name, value string) *coresecrets.Secret {
	t.Helper()
	sec, _, err := f.vault.Create(f.ctx, "user1", "", coresecrets.CreateRequest{
		Name: name, Scope: coresecrets.ScopeGlobal, Value: value,
	})
	if err != nil {
		t.Fatalf("creating secret %s: %v", name, err)
	}
	return sec
}

// TestGitOwnKeyIsParsedAtSaveWithALinkedPassphrase pins that an own SSH key is
// opened with the secret its passphrase links, so a wrong passphrase is refused
// at save time instead of at the first sync.
func TestGitOwnKeyIsParsedAtSaveWithALinkedPassphrase(t *testing.T) {
	f := newLinkFixture(t)
	right := f.secretNamed(t, "KEY_PASS_RIGHT", "correct horse")
	wrong := f.secretNamed(t, "KEY_PASS_WRONG", "battery staple")
	key := lockedKeyPEM(t, "correct horse")
	pin := hostPin(t)
	create := func(secretID string) (int, map[string]any) {
		status, _, env := f.call(t, http.MethodPost, "/git", map[string]any{
			"name": "infra", "url": "git@github.com:team/infra.git", "authType": "ssh_key",
			"credentialRef": key, "hostKeys": pin, "sshPassphraseSecretId": secretID,
		})
		return status, env
	}

	if status, env := create(wrong.ID); status != http.StatusBadRequest || env["code"] != string(ErrGitSSHKeyPassphrase) {
		t.Fatalf("a key opened with the wrong linked passphrase: %d %v", status, env)
	}
	var n int
	if err := f.svc.db.QueryRow("SELECT COUNT(*) FROM git_repos").Scan(&n); err != nil || n != 0 {
		t.Fatalf("the refused create left %d rows (%v)", n, err)
	}
	if status, env := create(right.ID); status != http.StatusCreated {
		t.Fatalf("a key opened with the right linked passphrase: %d %v", status, env)
	}
}

// TestGitUpdateLinkingAPassphraseChecksTheStoredKey pins the same check on update:
// linking a wrong passphrase beside a stored key is refused and changes nothing.
func TestGitUpdateLinkingAPassphraseChecksTheStoredKey(t *testing.T) {
	f := newLinkFixture(t)
	wrong := f.secretNamed(t, "KEY_PASS_WRONG", "battery staple")
	repo := f.sshRepo(t, CreateRepoInput{SSHPassphrase: ""})
	// The stored key is unlocked, so any passphrase parses; replace it with a locked one first.
	key := lockedKeyPEM(t, "correct horse")
	if status, body, _ := f.call(t, http.MethodPut, "/git/"+repo.ID, map[string]any{
		"credentialRef": key, "sshPassphrase": "correct horse",
	}); status != http.StatusOK {
		t.Fatalf("storing the locked key: %d %s", status, body)
	}

	status, _, env := f.call(t, http.MethodPut, "/git/"+repo.ID, map[string]any{"sshPassphraseSecretId": wrong.ID})
	if status != http.StatusBadRequest || env["code"] != string(ErrGitSSHKeyPassphrase) {
		t.Fatalf("linking a passphrase that does not open the stored key: %d %v", status, env)
	}
	if refs, err := f.vault.LinkReferences(f.ctx, wrong.ID); err != nil || len(refs) != 0 {
		t.Errorf("the refused update linked the secret: %v %v", refs, err)
	}
}

// TestGitUpdateWithoutSecretsUseIs403 is the HTTP side of the update refusal.
func TestGitUpdateWithoutSecretsUseIs403(t *testing.T) {
	f := newLinkFixture(t)
	repo := f.sshRepo(t, CreateRepoInput{})
	f.svc.WithAuthorizer(denyAll{})

	status, body, env := f.call(t, http.MethodPut, "/git/"+repo.ID, map[string]any{"apiTokenSecretId": f.secret.ID})
	if status != http.StatusForbidden || env["code"] != string(ErrGitLinkScopeDenied) {
		t.Fatalf("update linking without secrets.use: %d %s", status, body)
	}
}

// TestGitUpdateAuditsLinksDoneBeforeALaterLinkFails pins that a link that
// committed is audited even though a later step of the same update failed.
func TestGitUpdateAuditsLinksDoneBeforeALaterLinkFails(t *testing.T) {
	f := newLinkFixture(t)
	repo := f.sshRepo(t, CreateRepoInput{})
	token := f.secretNamed(t, "FORGE_TOKEN", "t")
	// Two checks in the plan, the first Link, then the second Link is refused.
	f.svc.WithAuthorizer(&allowFirst{n: 3})

	status, body, _ := f.call(t, http.MethodPut, "/git/"+repo.ID, map[string]any{
		"credentialRefSecretId": f.secret.ID, "apiTokenSecretId": token.ID,
	})
	if status != http.StatusForbidden {
		t.Fatalf("status %d (%s), want 403 from the refused second link", status, body)
	}
	var n int
	if err := f.svc.db.QueryRow(
		`SELECT COUNT(*) FROM audit_logs WHERE action = 'link_git_credential' AND entity_id = ?`, repo.ID,
	).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("link audit rows = %d, want 1 for the link that committed", n)
	}
}
