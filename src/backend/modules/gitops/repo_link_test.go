// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

type allowAllLinks struct{}

func (allowAllLinks) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return true, nil
}

// TestForgeCredentialFollowsRepositoryLinks: the forge token a gitops comment or probe sends is
// the linked secret's current value, a rotation reaches the next call, and a linked secret that
// is gone is an error naming the repository rather than an empty token.
func TestForgeCredentialFollowsRepositoryLinks(t *testing.T) {
	database := newTestDB(t)
	enc, err := encryption.New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, database, `INSERT INTO users (id, username, password_hash) VALUES ('user1', 'user1', 'x')`)
	mustExec(t, database, `INSERT INTO git_repos (id, name, url, branch, auth_type, credential_ref, api_token, created_at, updated_at)
		VALUES ('tok', 'app', 'https://github.com/team/app.git', 'main', 'token', '', '', '2026-01-01', '2026-01-01'),
		       ('ssh', 'infra', 'git@github.com:team/infra.git', 'main', 'ssh_key', '', '', '2026-01-01', '2026-01-01')`)
	vault := coresecrets.NewService(database, enc, allowAllLinks{})
	sec, _, err := vault.Create(t.Context(), "user1", "", coresecrets.CreateRequest{
		Name: "FORGE_TOKEN", Scope: coresecrets.ScopeGlobal, Value: "forge-v1",
	})
	if err != nil {
		t.Fatal(err)
	}
	for repo, field := range map[string]string{"tok": "credential_ref", "ssh": "api_token"} {
		target := coresecrets.LinkTarget{Table: "git_repos", RowID: repo, Field: field}
		if err := vault.Link(t.Context(), "user1", target, sec.ID); err != nil {
			t.Fatalf("link %s.%s: %v", repo, field, err)
		}
	}
	svc := NewService(database, enc)

	for _, repo := range []string{"tok", "ssh"} {
		if _, got, err := svc.forgeCredential(t.Context(), repo); err != nil || got != "forge-v1" {
			t.Fatalf("forgeCredential(%s) = %q %v, want forge-v1", repo, got, err)
		}
	}
	if _, _, err := vault.Rotate(t.Context(), "user1", "", sec.ID, coresecrets.RotateRequest{Value: "forge-v2"}); err != nil {
		t.Fatal(err)
	}
	if _, got, err := svc.forgeCredential(t.Context(), "tok"); err != nil || got != "forge-v2" {
		t.Fatalf("after rotate forgeCredential = %q %v, want forge-v2", got, err)
	}

	mustExec(t, database, `DELETE FROM secret_references WHERE secret_id = ?`, sec.ID)
	mustExec(t, database, `DELETE FROM secrets WHERE id = ?`, sec.ID)
	_, got, err := svc.forgeCredential(t.Context(), "tok")
	if !errors.Is(err, coresecrets.ErrLinkedSecretMissing) || got != "" || !strings.Contains(err.Error(), "app") {
		t.Fatalf("a missing linked secret: token %q err %v, want ErrLinkedSecretMissing naming the repository", got, err)
	}
}
