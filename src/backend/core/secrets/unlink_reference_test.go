// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"errors"
	"testing"
)

// TestUnlinkReferenceClearsOneLink: the named reference's field stops resolving the secret and its
// reference row goes; the other link to the same secret is untouched.
func TestUnlinkReferenceClearsOneLink(t *testing.T) {
	svc, sec, ctx, count := linkedRegistry(t)
	seedRegistry(t, svc, svc.db, "reg2", "docker-hub", "other_pw")
	if err := svc.Link(ctx, "user1", registryTarget("reg2"), sec.ID); err != nil {
		t.Fatal(err)
	}
	refs, err := svc.References(ctx, sec.ID)
	if err != nil || len(refs) != 2 {
		t.Fatalf("references = %v (%v), want 2", refs, err)
	}
	var first string
	for _, r := range refs {
		if r.ResourceID == "reg1" {
			first = r.ID
		}
	}

	got, err := svc.UnlinkReference(ctx, sec.ID, first)
	if err != nil || got.ResourceID != "reg1" {
		t.Fatalf("UnlinkReference = %+v, %v", got, err)
	}
	if n := count("resource_type = 'link:registries'"); n != 1 {
		t.Errorf("link reference rows = %d, want the other one only", n)
	}
	if info, err := svc.LinkOf(ctx, registryTarget("reg1")); err != nil || info != nil {
		t.Errorf("reg1 still links %+v (%v)", info, err)
	}
	if info, err := svc.LinkOf(ctx, registryTarget("reg2")); err != nil || info == nil {
		t.Errorf("reg2 lost its link: %+v (%v)", info, err)
	}
}

// TestUnlinkReferenceRefusesWhatIsNotACredentialLink: a stack using the secret by name is removed by
// editing the stack, and an id from another secret or none at all is not found.
func TestUnlinkReferenceRefusesWhatIsNotACredentialLink(t *testing.T) {
	svc, sec, ctx, _ := linkedRegistry(t)
	if err := svc.TouchReference(ctx, SecretReference{SecretID: sec.ID, ResourceType: "stack", ResourceID: "shop", AppliedVersion: 1}); err != nil {
		t.Fatal(err)
	}
	refs, err := svc.References(ctx, sec.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range refs {
		if r.ResourceType != "stack" {
			continue
		}
		if _, err := svc.UnlinkReference(ctx, sec.ID, r.ID); !errors.Is(err, ErrNotLinkable) {
			t.Fatalf("unlinking a stack reference = %v, want ErrNotLinkable", err)
		}
	}
	if _, err := svc.UnlinkReference(ctx, sec.ID, "no-such-reference"); !errors.Is(err, ErrReferenceNotFound) || !errors.Is(err, ErrNotFound) {
		t.Fatalf("unlinking a missing reference = %v, want ErrReferenceNotFound", err)
	}
	other := createSecret(t, svc, "OTHER", ScopeGlobal, "", "v")
	if _, err := svc.UnlinkReference(ctx, other.ID, refs[0].ID); !errors.Is(err, ErrReferenceNotFound) {
		t.Fatalf("a reference of another secret = %v, want ErrReferenceNotFound", err)
	}
}
