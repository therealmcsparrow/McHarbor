// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"errors"
	"testing"
)

// TestPatchRefusesAScopeChangeOfALinkedSecret: config links refuse a non-global secret while
// column links keep reading it, so a linked secret keeps its scope until it is unlinked.
// Metadata that is not the scope still changes.
func TestPatchRefusesAScopeChangeOfALinkedSecret(t *testing.T) {
	svc, sec, ctx, _ := linkedRegistry(t)
	seedEnvironment(t, svc.db, "envS", "Staging")
	envScope, env := ScopeEnvironment, "envS"
	_, err := svc.Patch(ctx, "user1", "envS", sec.ID, PatchRequest{Scope: &envScope, EnvironmentID: &env})
	if !errors.Is(err, ErrLinkedScopeChange) {
		t.Fatalf("Patch(scope=environment) = %v, want ErrLinkedScopeChange", err)
	}
	got, err := svc.ByID(ctx, sec.ID)
	if err != nil || got.Scope != ScopeGlobal {
		t.Fatalf("scope after a refused change = %v (%v), want global", got, err)
	}
	desc := "rotated quarterly"
	if _, err := svc.Patch(ctx, "user1", "", sec.ID, PatchRequest{Description: &desc}); err != nil {
		t.Fatalf("a description change of a linked secret was refused: %v", err)
	}
	if err := svc.Unlink(ctx, registryTarget("reg1")); err != nil {
		t.Fatalf("unlink: %v", err)
	}
	if _, err := svc.Patch(ctx, "user1", "envS", sec.ID, PatchRequest{Scope: &envScope, EnvironmentID: &env}); err != nil {
		t.Fatalf("an unlinked secret could not change scope: %v", err)
	}
}

// TestLinkReferencesShowTheRowsCurrentName: "Used by" names the row as it is called now,
// not as it was called when the field was linked.
func TestLinkReferencesShowTheRowsCurrentName(t *testing.T) {
	svc, sec, ctx, _ := linkedRegistry(t)
	if _, err := svc.db.Exec("UPDATE registries SET name = 'ghcr-renamed' WHERE id = 'reg1'"); err != nil {
		t.Fatal(err)
	}
	links, err := svc.LinkReferences(ctx, sec.ID)
	if err != nil || len(links) != 1 || links[0].ResourceName == nil || *links[0].ResourceName != "ghcr-renamed" {
		t.Fatalf("LinkReferences = %+v (%v), want the renamed registry", links, err)
	}
	refs, err := svc.References(ctx, sec.ID)
	if err != nil || len(refs) != 1 || refs[0].ResourceName == nil || *refs[0].ResourceName != "ghcr-renamed" {
		t.Fatalf("References = %+v (%v), want the renamed registry", refs, err)
	}
}
