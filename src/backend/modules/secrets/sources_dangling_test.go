// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"testing"

	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

func danglingOf(t *testing.T, f *sourceFixture) []DanglingRef {
	t.Helper()
	rows, err := f.store.Dangling(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// TestRemovingASourceLeavesItsReferencesOnTheDanglingList: the approvals go with the source, so the
// list is the only place a deploy that is about to fail shows up, with the stack's name.
func TestRemovingASourceLeavesItsReferencesOnTheDanglingList(t *testing.T) {
	f := newSourceFixture(t)
	if _, err := f.db.ExecContext(t.Context(), `INSERT INTO stacks (id, name, project_path) VALUES ('stack-a', 'shop', '/srv/shop')`); err != nil {
		t.Fatal(err)
	}
	src := f.addSource(t, "bao", SourceModeCopy, 0)
	f.approve(t, "ext://bao/kv/db#password", stackA)
	if got := danglingOf(t, f); len(got) != 0 {
		t.Fatalf("a live source has dangling references: %+v", got)
	}
	if err := f.store.Delete(t.Context(), src.ID); err != nil {
		t.Fatal(err)
	}
	got := danglingOf(t, f)
	if len(got) != 1 || got[0].Source != "bao" || got[0].Reason != DanglingRemoved || got[0].ResourceName != "shop" ||
		got[0].Ref != "ext://bao/kv/db#password" || got[0].EnvironmentID != "env-a" || got[0].RemovedAt == "" {
		t.Fatalf("dangling = %+v", got)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM secret_source_approvals`); n != 0 {
		t.Fatalf("the approvals must still go with the source, %d left", n)
	}
}

// TestADanglingReferenceClearsWhenItIsApprovedAgainOrLetGo: recreating the source turns it into
// "approve again", approving clears it, and dropping the reference or the resource clears it too.
func TestADanglingReferenceClearsWhenItIsApprovedAgainOrLetGo(t *testing.T) {
	f := newSourceFixture(t)
	other := coresecretsResource("stack", "stack-b", "env-a")
	src := f.addSource(t, "bao", SourceModeCopy, 0)
	f.approve(t, "ext://bao/kv/db", stackA)
	f.approve(t, "ext://bao/kv/db", other)
	f.approve(t, "ext://bao/kv/api", other)
	if err := f.store.Delete(t.Context(), src.ID); err != nil {
		t.Fatal(err)
	}
	if got := danglingOf(t, f); len(got) != 3 {
		t.Fatalf("want 3, got %+v", got)
	}

	f.addSource(t, "bao", SourceModeCopy, 0)
	for _, d := range danglingOf(t, f) {
		if d.Reason != DanglingReapprove {
			t.Fatalf("a recreated source must read as approve again: %+v", d)
		}
	}
	f.approve(t, "ext://bao/kv/db", stackA)
	if got := danglingOf(t, f); len(got) != 2 {
		t.Fatalf("approving again must clear one row: %+v", got)
	}
	if err := f.fetcher.RevokeExternal(as(t.Context(), "alice"), parse(t, "ext://bao/kv/api"), other); err != nil {
		t.Fatal(err)
	}
	f.approve(t, "ext://bao/kv/db", stackA)
	if err := f.store.ForgetApprovals(t.Context(), "stack", "stack-b"); err != nil {
		t.Fatal(err)
	}
	if got := danglingOf(t, f); len(got) != 0 {
		t.Fatalf("everything was cleared, got %+v", got)
	}
}

// TestRevokingAReferenceToAMissingSourceClearsItFromTheList: an allow-list that drops a name whose
// source is gone is how an operator fixes the reference, and the list must follow.
func TestRevokingAReferenceToAMissingSourceClearsItFromTheList(t *testing.T) {
	f := newSourceFixture(t)
	src := f.addSource(t, "bao", SourceModeCopy, 0)
	f.approve(t, "ext://bao/kv/db", stackA)
	if err := f.store.Delete(t.Context(), src.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.fetcher.RevokeExternal(as(t.Context(), "alice"), parse(t, "ext://bao/kv/db"), stackA); err != nil {
		t.Fatal(err)
	}
	if got := danglingOf(t, f); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

// TestRenamingASourceMakesItsSavedReferencesDangle: a reference saved as ext://old/... keeps its
// approval under the source's id after a rename, but names a source that no longer exists.
func TestRenamingASourceMakesItsSavedReferencesDangle(t *testing.T) {
	f := newSourceFixture(t)
	src := f.addSource(t, "bao", SourceModeCopy, 0)
	f.approve(t, "ext://bao/kv/db", stackA)
	if _, err := f.store.Update(t.Context(), src.ID, SourceRequest{Name: "vault2", ProviderType: "demo_vault",
		Config: map[string]string{"address": "https://bao.test", "mount": "kv"}, CredentialsSecretID: f.credsID, Mode: SourceModeCopy}); err != nil {
		t.Fatal(err)
	}
	got := danglingOf(t, f)
	if len(got) != 1 || got[0].Source != "bao" || got[0].Reason != DanglingRenamed {
		t.Fatalf("dangling = %+v", got)
	}
}

func coresecretsResource(kind, id, env string) coresecrets.ExternalResource {
	return coresecrets.ExternalResource{Type: kind, ID: id, EnvironmentID: env}
}
