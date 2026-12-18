// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"errors"
	"testing"
)

func newDeleteFixture(t *testing.T) (*Service, *Secret) {
	t.Helper()
	svc, _ := newTestService(t, fakeAuthorizer{global: true})
	sec, _, err := svc.Create(context.Background(), "user1", "", CreateRequest{
		Name: "DB_PASSWORD", Scope: ScopeGlobal, Value: "v1",
	})
	if err != nil {
		t.Fatalf("creating secret: %v", err)
	}
	return svc, sec
}

// TestDeleteCheckedBlocksALiveReference proves a normal delete of a secret a running stack still
// resolves is refused, names that stack, and leaves the secret in place.
func TestDeleteCheckedBlocksALiveReference(t *testing.T) {
	svc, sec := newDeleteFixture(t)
	ctx := context.Background()
	seedReference(t, svc, sec.ID, "stack", "web", "web", "DB_PASSWORD", 1)
	reg := NewApplierRegistry()
	reg.Register("stack", &recordingApplier{})

	_, err := svc.DeleteChecked(ctx, reg, sec.ID, false)
	var live *LiveReferencesError
	if !errors.As(err, &live) {
		t.Fatalf("err = %v, want a LiveReferencesError", err)
	}
	if !errors.Is(err, ErrInUse) {
		t.Error("a live-reference refusal must still match ErrInUse for older callers")
	}
	if len(live.Live) != 1 || live.Live[0].ResourceName != "web" {
		t.Fatalf("live = %+v, want the one stack", live.Live)
	}
	if _, err := svc.ByID(ctx, sec.ID); err != nil {
		t.Fatalf("secret deleted despite the refusal: %v", err)
	}
}

// TestDeleteCheckedTreatsAnUnprobedReferenceAsLive guards the safe default: a resource nobody
// can confirm is gone blocks the delete exactly like a running one.
func TestDeleteCheckedTreatsAnUnprobedReferenceAsLive(t *testing.T) {
	svc, sec := newDeleteFixture(t)
	seedReference(t, svc, sec.ID, "workflow", "wf1", "nightly", "TOKEN", 1)
	reg := NewApplierRegistry()
	reg.Register("workflow", blindApplier{})

	_, err := svc.DeleteChecked(context.Background(), reg, sec.ID, false)
	var live *LiveReferencesError
	if !errors.As(err, &live) || len(live.Live) != 1 {
		t.Fatalf("err = %v, want one live reference", err)
	}
}

// TestDeleteCheckedPrunesMissingReferences proves a reference to a resource that no longer exists
// does not block, and is pruned in the delete itself.
func TestDeleteCheckedPrunesMissingReferences(t *testing.T) {
	svc, sec := newDeleteFixture(t)
	ctx := context.Background()
	seedReference(t, svc, sec.ID, "stack", "old", "old", "DB_PASSWORD", 1)
	seedReference(t, svc, sec.ID, "stack", "old", "old", "DB_ROOT", 1)
	reg := NewApplierRegistry()
	reg.Register("stack", &recordingApplier{gone: map[string]bool{"old": true}})

	out, err := svc.DeleteChecked(ctx, reg, sec.ID, false)
	if err != nil {
		t.Fatalf("delete with only missing references: %v", err)
	}
	if out.Pruned != 2 || len(out.Broken) != 0 {
		t.Fatalf("outcome = %+v, want 2 pruned and nothing broken", out)
	}
	if _, err := svc.ByID(ctx, sec.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("secret still present: %v", err)
	}
}

// TestDeleteCheckedForceBreaksAndReportsLiveReferences is the administrator path: force deletes,
// and the outcome lists every live reference it broke so the handler can audit each one.
func TestDeleteCheckedForceBreaksAndReportsLiveReferences(t *testing.T) {
	svc, sec := newDeleteFixture(t)
	ctx := context.Background()
	seedReference(t, svc, sec.ID, "stack", "web", "web", "DB_PASSWORD", 1)
	seedReference(t, svc, sec.ID, "stack", "old", "old", "DB_PASSWORD", 1)
	reg := NewApplierRegistry()
	reg.Register("stack", &recordingApplier{gone: map[string]bool{"old": true}})

	out, err := svc.DeleteChecked(ctx, reg, sec.ID, true)
	if err != nil {
		t.Fatalf("forced delete: %v", err)
	}
	if out.Pruned != 1 {
		t.Errorf("pruned = %d, want 1", out.Pruned)
	}
	if len(out.Broken) != 1 || out.Broken[0].ResourceName != "web" {
		t.Fatalf("broken = %+v, want the live stack", out.Broken)
	}
	if _, err := svc.ByID(ctx, sec.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("secret still present: %v", err)
	}
}

// TestDeleteCheckedBrokenComesFromTheTransaction proves a reference written after the probe (a
// deploy landing mid-delete) is listed as broken by a forced delete and blocks a normal one.
func TestDeleteCheckedBrokenComesFromTheTransaction(t *testing.T) {
	svc, sec := newDeleteFixture(t)
	ctx := context.Background()
	seedReference(t, svc, sec.ID, "stack", "web", "web", "DB_PASSWORD", 1)
	reg := NewApplierRegistry()
	reg.Register("stack", &recordingApplier{})
	afterDeleteProbe = func() { seedReference(t, svc, sec.ID, "stack", "late", "late", "DB_PASSWORD", 1) }
	t.Cleanup(func() { afterDeleteProbe = nil })

	out, err := svc.DeleteChecked(ctx, reg, sec.ID, true)
	if err != nil {
		t.Fatalf("forced delete: %v", err)
	}
	names := map[string]bool{}
	for _, res := range out.Broken {
		names[res.ResourceName] = true
	}
	if len(out.Broken) != 2 || !names["web"] || !names["late"] {
		t.Fatalf("broken = %+v, want web and the late reference", out.Broken)
	}

	other, _, err := svc.Create(ctx, "user1", "", CreateRequest{Name: "OTHER", Scope: ScopeGlobal, Value: "v"})
	if err != nil {
		t.Fatal(err)
	}
	afterDeleteProbe = func() { seedReference(t, svc, other.ID, "stack", "late", "late", "X", 1) }
	_, err = svc.DeleteChecked(ctx, reg, other.ID, false)
	var live *LiveReferencesError
	if !errors.As(err, &live) || len(live.Live) != 1 || live.Live[0].ResourceName != "late" {
		t.Fatalf("err = %v, want the late reference to block a normal delete", err)
	}
}

// TestDeleteCheckedRefusesSystemSecrets keeps the host-owned rule in the new path.
func TestDeleteCheckedRefusesSystemSecrets(t *testing.T) {
	svc, db := newTestService(t, fakeAuthorizer{global: true})
	sec, _, err := svc.Create(context.Background(), "user1", "", CreateRequest{Name: "SYS_KEY", Scope: ScopeGlobal, Value: "v"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE secrets SET system = 1 WHERE id = ?", sec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DeleteChecked(context.Background(), NewApplierRegistry(), sec.ID, true); !errors.Is(err, ErrSystemImmutable) {
		t.Fatalf("err = %v, want ErrSystemImmutable", err)
	}
}
