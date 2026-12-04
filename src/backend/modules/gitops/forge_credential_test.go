// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// TestForgeCredentialForSSHKeyRepository: an ssh_key repository reaches the forge API with
// the separate token stored beside its key, never with the key itself, and is refused when no
// token is stored.
func TestForgeCredentialForSSHKeyRepository(t *testing.T) {
	database := newTestDB(t)
	enc, err := encryption.New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	key, err := enc.Encrypt("-----BEGIN OPENSSH PRIVATE KEY-----\nkey-body\n-----END OPENSSH PRIVATE KEY-----\n")
	if err != nil {
		t.Fatal(err)
	}
	token, err := enc.Encrypt("forge-api-token")
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, database, `INSERT INTO git_repos (id, name, url, branch, auth_type, credential_ref, api_token, created_at, updated_at)
		VALUES ('with-token', 'a', 'git@github.com:team/a.git', 'main', 'ssh_key', ?, ?, '2026-01-01', '2026-01-01'),
		       ('no-token', 'b', 'git@github.com:team/b.git', 'main', 'ssh_key', ?, '', '2026-01-01', '2026-01-01')`,
		key, token, key)
	svc := NewService(database, enc)

	repoURL, got, err := svc.forgeCredential(t.Context(), "with-token")
	if err != nil {
		t.Fatalf("forgeCredential: %v", err)
	}
	if got != "forge-api-token" || repoURL != "git@github.com:team/a.git" {
		t.Fatalf("forgeCredential = %q %q, want the stored API token", repoURL, got)
	}
	if _, got, err := svc.forgeCredential(t.Context(), "no-token"); err == nil || strings.Contains(got, "PRIVATE KEY") {
		t.Fatalf("an ssh_key repository without a token: token %q err %v, want a refusal", got, err)
	}
}
