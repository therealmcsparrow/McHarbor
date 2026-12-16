// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"testing"
)

// TestLinkReferencesIgnoreDeletedRows proves a link whose row is gone no longer
// blocks the secret, and that Delete clears the dead reference with it.
func TestLinkReferencesIgnoreDeletedRows(t *testing.T) {
	svc, sec, ctx, count := linkedRegistry(t)
	database := svc.db

	refs, err := svc.LinkReferences(ctx, sec.ID)
	if err != nil || len(refs) != 1 {
		t.Fatalf("live LinkReferences = %v, %v; want one", refs, err)
	}
	if _, err := database.Exec("DELETE FROM registries WHERE id = 'reg1'"); err != nil {
		t.Fatalf("deleting registry row: %v", err)
	}

	refs, err = svc.LinkReferences(ctx, sec.ID)
	if err != nil {
		t.Fatalf("LinkReferences: %v", err)
	}
	if len(refs) != 0 {
		t.Fatalf("LinkReferences after the row is gone = %v, want none", refs)
	}
	if err := svc.Delete(ctx, sec.ID, false); err != nil {
		t.Fatalf("Delete with only an orphaned link: %v", err)
	}
	if n := count("resource_type = 'link:registries'"); n != 0 {
		t.Errorf("orphaned link rows after Delete = %d, want 0", n)
	}
}

// TestPruneOrphanedLinkReferences removes only the link references whose row is
// gone: a live link and a resolver reference stay.
func TestPruneOrphanedLinkReferences(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	seedRegistry(t, svc, database, "reg1", "ghcr", "own_pw")
	seedRegistry(t, svc, database, "reg2", "quay", "own_pw")
	sec := createSecret(t, svc, "REGISTRY_SHARED", ScopeGlobal, "", "vault_pw")
	for _, id := range []string{"reg1", "reg2"} {
		if err := svc.Link(ctx, "user1", registryTarget(id), sec.ID); err != nil {
			t.Fatalf("link %s: %v", id, err)
		}
	}
	if err := svc.TouchReference(ctx, SecretReference{
		SecretID: sec.ID, ResourceType: "container", ResourceID: "gone-container", AppliedVersion: 1,
	}); err != nil {
		t.Fatalf("touch: %v", err)
	}
	if _, err := database.Exec("DELETE FROM registries WHERE id = 'reg1'"); err != nil {
		t.Fatalf("deleting registry row: %v", err)
	}

	pruned, err := svc.PruneOrphanedLinkReferences(ctx)
	if err != nil {
		t.Fatalf("PruneOrphanedLinkReferences: %v", err)
	}
	if pruned != 1 {
		t.Errorf("pruned = %d, want 1", pruned)
	}
	if n := referenceCount(t, database, "resource_type = 'link:registries' AND resource_id = 'reg1'"); n != 0 {
		t.Errorf("orphaned reference kept: %d", n)
	}
	if n := referenceCount(t, database, "resource_type = 'link:registries' AND resource_id = 'reg2'"); n != 1 {
		t.Errorf("live link reference = %d, want 1", n)
	}
	if n := referenceCount(t, database, "resource_type = 'container'"); n != 1 {
		t.Errorf("non-link reference = %d, want 1", n)
	}
}

// TestPruneOrphanedLinkReferencesKeepsUnknownTables proves a link:<table> the
// catalogue does not know is left alone rather than guessed at.
func TestPruneOrphanedLinkReferencesKeepsUnknownTables(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	sec := createSecret(t, svc, "SOME_KEY", ScopeGlobal, "", "v")
	if err := svc.TouchReference(ctx, SecretReference{
		SecretID: sec.ID, ResourceType: "link:not_in_catalogue", ResourceID: "x", AppliedVersion: 1,
	}); err != nil {
		t.Fatalf("touch: %v", err)
	}

	if pruned, err := svc.PruneOrphanedLinkReferences(ctx); err != nil || pruned != 0 {
		t.Fatalf("prune = %d, %v; want 0, nil", pruned, err)
	}
	refs, err := svc.LinkReferences(ctx, sec.ID)
	if err != nil || len(refs) != 1 {
		t.Fatalf("LinkReferences = %v, %v; want the unknown-table link kept", refs, err)
	}
	if n := referenceCount(t, database, "resource_type = 'link:not_in_catalogue'"); n != 1 {
		t.Errorf("unknown-table rows = %d, want 1", n)
	}
}

// TestCascadeDeletedRowDoesNotBlockSecretDelete is the real-world path: deleting
// an environment cascades its git_repos away without touching the references.
func TestCascadeDeletedRowDoesNotBlockSecretDelete(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	seedEnvironment(t, database, "envGit", "Git Env")
	if _, err := database.Exec(
		"INSERT INTO git_repos (id, name, url, env_id) VALUES ('repo1', 'infra', 'https://git.test/x.git', 'envGit')",
	); err != nil {
		t.Fatalf("seeding git repo: %v", err)
	}
	sec := createSecret(t, svc, "GIT_TOKEN", ScopeGlobal, "", "vault_token")
	target := LinkTarget{Table: "git_repos", RowID: "repo1", Field: "credential_ref", RowName: "infra"}
	if err := svc.Link(ctx, "user1", target, sec.ID); err != nil {
		t.Fatalf("link: %v", err)
	}
	if _, err := database.Exec("DELETE FROM environments WHERE id = 'envGit'"); err != nil {
		t.Fatalf("deleting environment: %v", err)
	}
	var repos int
	if err := database.QueryRow("SELECT COUNT(*) FROM git_repos WHERE id = 'repo1'").Scan(&repos); err != nil {
		t.Fatalf("counting repos: %v", err)
	}
	if repos != 0 {
		t.Fatalf("git_repos row survived the environment delete (%d): foreign keys are off in the test database", repos)
	}

	if err := svc.Delete(ctx, sec.ID, false); err != nil {
		t.Fatalf("Delete after the cascade: %v", err)
	}
	if n := referenceCount(t, database, "resource_type = 'link:git_repos'"); n != 0 {
		t.Errorf("link:git_repos rows after Delete = %d, want 0", n)
	}
}
