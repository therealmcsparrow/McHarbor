// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"errors"
	"testing"
)

func linkedRegistry(t *testing.T) (*Service, *Secret, context.Context, func(string) int) {
	t.Helper()
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	seedRegistry(t, svc, database, "reg1", "ghcr", "own_pw")
	sec := createSecret(t, svc, "REGISTRY_GHCR", ScopeGlobal, "", "vault_pw")
	if err := svc.Link(ctx, "user1", registryTarget("reg1"), sec.ID); err != nil {
		t.Fatalf("link: %v", err)
	}
	count := func(where string) int { return referenceCount(t, database, where) }
	return svc, sec, ctx, count
}

// TestDeleteRefusesLinkedEvenWithForce proves force cannot orphan a credential
// field that reads its value from the secret.
func TestDeleteRefusesLinkedEvenWithForce(t *testing.T) {
	svc, sec, ctx, count := linkedRegistry(t)

	for _, force := range []bool{false, true} {
		if err := svc.Delete(ctx, sec.ID, force); !errors.Is(err, ErrLinkedInUse) {
			t.Fatalf("Delete(force=%v) = %v, want ErrLinkedInUse", force, err)
		}
	}
	if _, err := svc.ByID(ctx, sec.ID); err != nil {
		t.Errorf("secret vanished after a refused delete: %v", err)
	}
	if n := count("resource_type = 'link:registries'"); n != 1 {
		t.Errorf("link reference rows = %d, want 1", n)
	}
}

// TestDeleteForceStillWorksForResolverRefs keeps today's behaviour for the
// references a deploy-time resolver writes.
func TestDeleteForceStillWorksForResolverRefs(t *testing.T) {
	svc, _ := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	sec := createSecret(t, svc, "DB_PASSWORD", ScopeGlobal, "", "v")
	if err := svc.TouchReference(ctx, SecretReference{
		SecretID: sec.ID, ResourceType: "container", ResourceID: "c1", AppliedVersion: 1,
	}); err != nil {
		t.Fatalf("touch: %v", err)
	}

	if err := svc.Delete(ctx, sec.ID, false); !errors.Is(err, ErrInUse) {
		t.Fatalf("Delete without force = %v, want ErrInUse", err)
	}
	if err := svc.Delete(ctx, sec.ID, true); err != nil {
		t.Fatalf("Delete with force: %v", err)
	}
}

// goneProber reports every resource it is asked about as deleted, the worst
// case for a reference sweep.
type goneProber struct{}

func (goneProber) Apply(context.Context, ApplyTarget) error { return nil }

func (goneProber) Resolve(context.Context, ApplyTarget) (string, bool, error) {
	return "", false, nil
}

// TestPruneKeepsLinkRows proves a prune, named or not, keeps a link row even
// when a prober claims the resource it names is gone.
func TestPruneKeepsLinkRows(t *testing.T) {
	svc, sec, ctx, count := linkedRegistry(t)
	reg := NewApplierRegistry()
	reg.Register("link:registries", goneProber{})

	pruned, err := svc.PruneReferences(ctx, reg, sec.ID, []ApplyTargetRef{
		{ResourceType: "link:registries", ResourceID: "reg1"},
	})
	if err != nil {
		t.Fatalf("PruneReferences named: %v", err)
	}
	if pruned != 0 {
		t.Errorf("pruned %d rows, want 0", pruned)
	}
	if _, err := svc.PruneReferences(ctx, reg, sec.ID, nil); err != nil {
		t.Fatalf("PruneReferences all: %v", err)
	}
	if n := count("resource_type = 'link:registries'"); n != 1 {
		t.Errorf("link rows after prune = %d, want 1", n)
	}
}

// TestPruneOrphansIgnoresLinkedUserSecrets runs the real catalogue sweep: a
// user secret a field links must survive it, with its reference row.
func TestPruneOrphansIgnoresLinkedUserSecrets(t *testing.T) {
	svc, sec, ctx, count := linkedRegistry(t)

	if _, err := svc.PruneOrphanedSystemSecrets(ctx, LegacyCatalog()); err != nil {
		t.Fatalf("pruning: %v", err)
	}
	if _, err := svc.ByID(ctx, sec.ID); err != nil {
		t.Errorf("linked user secret was pruned: %v", err)
	}
	if n := count("resource_type = 'link:registries'"); n != 1 {
		t.Errorf("link rows after sweep = %d, want 1", n)
	}
}

// TestLinkReferenceNeverStaleAfterRotation: a link always reads the live value,
// so no rotation makes it stale in the impact, the detail or the list.
func TestLinkReferenceNeverStaleAfterRotation(t *testing.T) {
	svc, sec, ctx, _ := linkedRegistry(t)

	if _, _, err := svc.Rotate(ctx, "user1", "", sec.ID, RotateRequest{Value: "rotated"}); err != nil {
		t.Fatalf("rotate: %v", err)
	}

	impact, err := svc.Impact(ctx, NewApplierRegistry(), sec.ID)
	if err != nil {
		t.Fatalf("impact: %v", err)
	}
	if impact.StaleCount != 0 {
		t.Errorf("Impact.StaleCount = %d, want 0", impact.StaleCount)
	}
	for _, r := range impact.Resources {
		if r.Stale {
			t.Errorf("resource %s/%s marked stale", r.ResourceType, r.ResourceID)
		}
	}
	got, err := svc.ByID(ctx, sec.ID)
	if err != nil {
		t.Fatalf("ByID: %v", err)
	}
	if got.ReferenceCount != 1 || got.StaleCount != 0 {
		t.Errorf("ByID refs/stale = %d/%d, want 1/0", got.ReferenceCount, got.StaleCount)
	}
	items, _, err := svc.List(ctx, ListFilter{}, 1, 100)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	for _, item := range items {
		if item.ID == sec.ID && item.StaleCount != 0 {
			t.Errorf("list StaleCount = %d, want 0", item.StaleCount)
		}
	}
}

// TestLinkRefusesStackSecretOnEnvironmentRow: a stack secret is scoped to one
// stack, so no environment field may point at it.
func TestLinkRefusesStackSecretOnEnvironmentRow(t *testing.T) {
	withEnvironmentsLinkable(t)
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	env, stack := "envAAA", "web"
	sec, _, err := svc.Create(ctx, "user1", env, CreateRequest{
		Name: "STACK_KEY", Scope: ScopeStack, EnvironmentID: &env, StackName: &stack, Value: "s",
	})
	if err != nil {
		t.Fatalf("creating stack secret: %v", err)
	}

	err = svc.Link(ctx, "user1", envTarget("envAAA", "tls_key"), sec.ID)
	if !errors.Is(err, ErrLinkScopeDenied) {
		t.Fatalf("stack secret linked into an environment field: err = %v", err)
	}
	if got := envPointer(t, database, "envAAA", "tls_key_secret_id"); got.Valid && got.String != "" {
		t.Errorf("pointer written on a refused link: %q", got.String)
	}
}
