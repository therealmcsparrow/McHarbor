// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"context"
	"testing"
)

// TestPolicyStoresTheValuesItCompares: a padded effect or resource type is stored trimmed, so
// the grant rule (which compares trimmed values) and the evaluator (which compares stored
// values) agree; " " as a resource type must not silently stop a deny from applying.
func TestPolicyStoresTheValuesItCompares(t *testing.T) {
	database, svc, policies := openAgreementDB(t)
	_ = database
	ctx := context.Background()
	p, err := policies.Create(ctx, CreateInput{Name: " block ", Effect: " deny ", ResourceType: " ", Expression: "true",
		Priority: 5, Enabled: true, Permissions: []string{" containers.manage "}, CreatedBy: "alice"})
	if err != nil {
		t.Fatalf("create with padded fields: %v", err)
	}
	if p.Effect != "deny" || p.ResourceType != "" || p.Name != "block" {
		t.Fatalf("stored effect %q resourceType %q name %q, want trimmed", p.Effect, p.ResourceType, p.Name)
	}
	if _, err := policies.Update(ctx, p.ID, UpdateInput{Name: "block", Effect: "deny", ResourceType: "  ", Expression: "true",
		Priority: 5, Enabled: true, Permissions: []string{"containers.manage"}, ActorID: "alice"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, err := policies.Get(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ResourceType != "" {
		t.Fatalf("updated resourceType %q, want empty", got.ResourceType)
	}
	ok, err := svc.AuthorizeContext(ctx, AuthzRequest{UserID: "carol", Permission: "containers.manage", EnvironmentID: "env-dev", ResourceType: "container"})
	if err != nil || ok {
		t.Fatalf("Authorize = %v, %v; the deny must still apply to every resource type", ok, err)
	}
	if _, err := policies.Create(ctx, CreateInput{Name: "x", Effect: "permit", Expression: "true", Permissions: []string{"containers.manage"}}); err == nil {
		t.Fatal("an unknown effect must still be refused")
	}
}

// TestEqualPriorityDenyIsEvaluatedFirst: at the same priority a deny decides before an allow
// whatever the names, so renaming an allow (a change the grant rule does not gate) cannot move
// it ahead of a deny. Order by name still breaks ties within one effect.
func TestEqualPriorityDenyIsEvaluatedFirst(t *testing.T) {
	database, svc, policies := openAgreementDB(t)
	ctx := context.Background()
	loadAgreementSet(t, database, "order", nil)
	for _, in := range []CreateInput{
		{Name: "a-allow", Effect: "allow", Expression: "true", Priority: 10},
		{Name: "z-deny", Effect: "deny", Expression: "true", Priority: 10},
		{Name: "b-allow", Effect: "allow", Expression: "true", Priority: 5},
		{Name: "c-allow", Effect: "allow", Expression: "true", Priority: 10},
	} {
		in.Enabled, in.Permissions, in.CreatedBy = true, []string{"containers.manage"}, "alice"
		if _, err := policies.Create(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	active, err := policies.LoadActiveForPermission(ctx, "containers.manage")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range active {
		names = append(names, p.Name)
	}
	want := []string{"b-allow", "z-deny", "a-allow", "c-allow"}
	if len(names) != len(want) {
		t.Fatalf("order %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("order %v, want %v", names, want)
		}
	}
	listed, err := policies.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for i := range want {
		if listed[i].Name != want[i] {
			t.Fatalf("List order differs from evaluation order at %d: %s", i, listed[i].Name)
		}
	}

	// The priority-5 allow still wins; remove it and the deny decides over both priority-10 allows.
	if _, err := database.Exec(`DELETE FROM rbac_policies WHERE name = 'b-allow'`); err != nil {
		t.Fatal(err)
	}
	ok, err := svc.AuthorizeContext(ctx, AuthzRequest{UserID: "bob", Permission: "containers.manage", EnvironmentID: "env-dev"})
	if err != nil || ok {
		t.Fatalf("Authorize = %v, %v; the equal-priority deny must decide", ok, err)
	}

	conflicts := policyConflicts(listed[1:])
	for _, c := range conflicts {
		if c.Kind == ConflictPolicyShadowed && c.RelatedName != "z-deny" {
			t.Fatalf("conflict detection orders differently: %+v", c)
		}
	}
}
