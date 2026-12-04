// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"context"
	"errors"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// guardedKind is a fakeKind whose specs say whether they grant access
// ("grant": true, guarded by "perm") and whether they must survive prune ("deny": true).
type guardedKind struct{ *fakeKind }

func (g guardedKind) Assess(_ string, _, after map[string]any) (bool, []rbac.Permission) {
	if after == nil {
		return false, nil
	}
	grant, _ := after["grant"].(bool)
	if !grant {
		return false, nil
	}
	perm, _ := after["perm"].(string)
	return true, []rbac.Permission{rbac.Permission(perm)}
}

func (g guardedKind) Preserve(r Resource) string {
	if deny, _ := r.Spec["deny"].(bool); deny {
		return ReasonDenyPreserved
	}
	return ""
}

func gdoc(kind, name string, spec map[string]any) Doc {
	return Doc{APIVersion: APIVersion, Kind: kind, Metadata: Metadata{Name: name}, Spec: mustCanonical(spec)}
}

func TestApplyRefusesWideningUnlessAccepted(t *testing.T) {
	k := guardedKind{newFakeKind("Policy", "pol")}
	svc := NewService(k)
	docs := []Doc{gdoc("Policy", "open", map[string]any{"grant": true, "perm": "things.delete"})}
	plan, err := svc.Plan(context.Background(), docs, false, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Summary.Widening != 1 || !plan.Steps[0].Widens {
		t.Fatalf("widening step not flagged: %+v", plan.Steps)
	}
	_, err = svc.Apply(context.Background(), docs, false, plan.Fingerprint, allowAll, nil)
	if !errors.Is(err, ErrWideningNotAccepted) {
		t.Fatalf("apply without acceptance: got %v, want ErrWideningNotAccepted", err)
	}
	if len(k.applied) != 0 {
		t.Fatalf("a refused apply changed %d resources", len(k.applied))
	}
	res, err := svc.ApplyAccepting(context.Background(), docs, false, plan.Fingerprint, true, allowAll, nil)
	if err != nil || res.Applied != 1 {
		t.Fatalf("accepted apply: res=%+v err=%v", res, err)
	}
}

func TestAlsoRequiresSkipsAStepGrantingAKeyTheCallerLacks(t *testing.T) {
	k := guardedKind{newFakeKind("Policy", "pol")}
	svc := NewService(k)
	docs := []Doc{gdoc("Policy", "open", map[string]any{"grant": true, "perm": "things.delete"})}
	can := allowOnly("pol.view", "pol.manage")
	plan, err := svc.Plan(context.Background(), docs, false, can)
	if err != nil {
		t.Fatal(err)
	}
	st := plan.Steps[0]
	if st.Allowed || len(st.AlsoRequires) != 1 || st.AlsoRequires[0] != "things.delete" {
		t.Fatalf("step should need things.delete and be denied: %+v", st)
	}
	res, err := svc.ApplyAccepting(context.Background(), docs, false, plan.Fingerprint, true, can, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Applied != 0 || res.Skipped != 1 || len(k.applied) != 0 {
		t.Fatalf("a step granting an unheld key was applied: %+v", res)
	}
}

func TestPruneNeverDeletesAPreservedResource(t *testing.T) {
	k := guardedKind{newFakeKind("Policy", "pol")}
	k.put("guard", map[string]any{"deny": true})
	k.put("loose", map[string]any{"deny": false})
	svc := NewService(k)
	docs := []Doc{gdoc("Policy", "other", map[string]any{"grant": false})}
	plan, err := svc.Plan(context.Background(), docs, true, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	var sawGuard, sawLooseDelete bool
	for _, st := range plan.Steps {
		if st.Name == "guard" {
			sawGuard = st.Action == ActionReadOnly && st.Reason == ReasonDenyPreserved
		}
		if st.Name == "loose" && st.Action == ActionDelete {
			sawLooseDelete = true
		}
	}
	if !sawGuard || !sawLooseDelete {
		t.Fatalf("prune should keep the deny and delete the other: %+v", plan.Steps)
	}
	if _, err := svc.Apply(context.Background(), docs, true, plan.Fingerprint, allowAll, nil); err != nil {
		t.Fatal(err)
	}
	for _, op := range k.applied {
		if op.Name == "guard" {
			t.Fatalf("the preserved resource was touched: %+v", op)
		}
	}
}

func TestNarrowingStepsApplyBeforeWideningOnes(t *testing.T) {
	k := guardedKind{newFakeKind("Policy", "pol")}
	svc := NewService(k)
	docs := []Doc{
		gdoc("Policy", "a-allow", map[string]any{"grant": true, "perm": "x.y"}),
		gdoc("Policy", "b-deny", map[string]any{"grant": false}),
	}
	plan, err := svc.Plan(context.Background(), docs, false, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplyAccepting(context.Background(), docs, false, plan.Fingerprint, true, allowAll, nil); err != nil {
		t.Fatal(err)
	}
	if len(k.applied) != 2 || k.applied[0].Name != "b-deny" || k.applied[1].Name != "a-allow" {
		t.Fatalf("order = %+v, want b-deny before a-allow", k.applied)
	}
}
