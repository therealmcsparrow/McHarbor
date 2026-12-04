// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"sort"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// fakeKind is an in-memory kind: resources keyed by id, a spec of plain values.
type fakeKind struct {
	name    string
	perms   Permissions
	items   map[string]Resource
	nextID  int
	applied []Operation
	failOn  string
}

func newFakeKind(name string, perm string) *fakeKind {
	return &fakeKind{name: name, items: map[string]Resource{}, perms: Permissions{
		View: rbac.Permission(perm + ".view"), Manage: rbac.Permission(perm + ".manage"), Delete: rbac.Permission(perm + ".delete"),
	}}
}

func (f *fakeKind) Name() string             { return f.name }
func (f *fakeKind) Dir() string              { return f.name + "s" }
func (f *fakeKind) AuditEntity() string      { return f.name }
func (f *fakeKind) ExportOnly() bool         { return false }
func (f *fakeKind) Permissions() Permissions { return f.perms }

func (f *fakeKind) Current(context.Context) ([]Resource, error) {
	out := make([]Resource, 0, len(f.items))
	for _, r := range f.items {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (f *fakeKind) Prepare(_ context.Context, _ string, spec map[string]any) (Prepared, error) {
	if v, ok := spec["password"].(string); ok && !IsSecretReference(v) {
		return Prepared{}, Invalid(ReasonSecretLiteral, "password", "")
	}
	return Prepared{Spec: spec}, nil
}

func (f *fakeKind) Apply(_ context.Context, op Operation) (string, error) {
	if op.Name == f.failOn {
		return "", errors.New("boom")
	}
	f.applied = append(f.applied, op)
	switch op.Action {
	case ActionCreate:
		f.nextID++
		id := fmt.Sprintf("%s-%d", f.name, f.nextID)
		f.items[id] = Resource{ID: id, Name: op.Name, Spec: op.Spec}
		return id, nil
	case ActionChange:
		f.items[op.ID] = Resource{ID: op.ID, Name: op.Name, Spec: op.Spec}
	case ActionDelete:
		delete(f.items, op.ID)
	}
	return op.ID, nil
}

func (f *fakeKind) put(name string, spec map[string]any) {
	f.nextID++
	id := fmt.Sprintf("%s-%d", f.name, f.nextID)
	s := mustCanonical(spec)
	f.items[id] = Resource{ID: id, Name: name, Spec: s}
}

func allowAll(context.Context, string, rbac.Permission) (bool, error) { return true, nil }

func allowOnly(keys ...string) Authorizer {
	set := map[rbac.Permission]bool{}
	for _, k := range keys {
		set[rbac.Permission(k)] = true
	}
	return func(_ context.Context, _ string, p rbac.Permission) (bool, error) { return set[p], nil }
}

func doc(kind, name string, spec map[string]any) Doc {
	s := mustCanonical(spec)
	return Doc{APIVersion: APIVersion, Kind: kind, Metadata: Metadata{Name: name}, Spec: s}
}

func roundTrip(t *testing.T, docs []Doc) []Doc {
	t.Helper()
	raw, err := EncodeStream(docs)
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodeStream(raw)
	if err != nil {
		t.Fatal(err)
	}
	return back
}

func randomSpec(r *rand.Rand) map[string]any {
	return map[string]any{
		"schedule": fmt.Sprintf("%d 3 * * *", r.Intn(60)),
		"hours":    r.Intn(720),
		"enabled":  r.Intn(2) == 1,
		"labels":   []any{fmt.Sprintf("l%d", r.Intn(5))},
		"nested":   map[string]any{"threshold": float64(r.Intn(100)) / 4, "unit": "%"},
	}
}

func TestExportThenImportIsANoOpPlan(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	for round := 0; round < 50; round++ {
		k := newFakeKind("Policy", "updates")
		for i := 0; i < r.Intn(8); i++ {
			k.put(fmt.Sprintf("p%d", i), randomSpec(r))
		}
		svc := NewService(k)
		docs, err := svc.Export(context.Background(), nil, allowAll)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := svc.Plan(context.Background(), roundTrip(t, docs), r.Intn(2) == 1, allowAll)
		if err != nil {
			t.Fatal(err)
		}
		if len(plan.Steps) != 0 || plan.Summary.Unchanged != len(k.items) {
			t.Fatalf("round %d: export then import planned %+v", round, plan.Steps)
		}
	}
}

func TestPlanNeverDeletesWithoutPrune(t *testing.T) {
	r := rand.New(rand.NewSource(11))
	for round := 0; round < 100; round++ {
		k := newFakeKind("Policy", "updates")
		for i := 0; i < r.Intn(10); i++ {
			k.put(fmt.Sprintf("p%d", r.Intn(12)), randomSpec(r))
		}
		var docs []Doc
		for i := 0; i < 1+r.Intn(6); i++ {
			docs = append(docs, doc("Policy", fmt.Sprintf("p%d", r.Intn(12)), randomSpec(r)))
		}
		svc := NewService(k)
		plan, err := svc.Plan(context.Background(), docs, false, allowAll)
		if err != nil {
			t.Fatal(err)
		}
		for _, st := range plan.Steps {
			if st.Action == ActionDelete {
				t.Fatalf("round %d: a delete without prune: %+v", round, st)
			}
		}
		pruned, err := svc.Plan(context.Background(), docs, true, allowAll)
		if err != nil {
			t.Fatal(err)
		}
		if pruned.Summary.Delete != plan.Summary.Unmanaged {
			t.Fatalf("round %d: prune deletes %d, unmanaged were %d", round, pruned.Summary.Delete, plan.Summary.Unmanaged)
		}
	}
}

func TestPlanScopesOnlyKindsInTheBundle(t *testing.T) {
	roles, policies := newFakeKind("Role", "roles"), newFakeKind("Policy", "updates")
	policies.put("nightly", map[string]any{"a": 1})
	svc := NewService(roles, policies)
	plan, err := svc.Plan(context.Background(), []Doc{doc("Role", "ops", map[string]any{"x": 1})}, true, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Summary.Delete != 0 || plan.Summary.Create != 1 {
		t.Fatalf("a roles-only bundle must not prune policies: %+v", plan.Summary)
	}
}

func TestApplyRefusesAStalePlan(t *testing.T) {
	k := newFakeKind("Policy", "updates")
	k.put("nightly", map[string]any{"a": 1})
	svc := NewService(k)
	docs := []Doc{doc("Policy", "nightly", map[string]any{"a": 2})}
	plan, err := svc.Plan(context.Background(), docs, false, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	k.put("weekly", map[string]any{"a": 3})
	if _, err := svc.Apply(context.Background(), docs, false, plan.Fingerprint, allowAll, nil); !errors.Is(err, ErrStalePlan) {
		t.Fatalf("want ErrStalePlan after the state moved, got %v", err)
	}
	if len(k.applied) != 0 {
		t.Fatalf("a stale plan applied %d steps", len(k.applied))
	}
	if _, err := svc.Apply(context.Background(), docs, true, plan.Fingerprint, allowAll, nil); !errors.Is(err, ErrStalePlan) {
		t.Fatal("switching prune on must invalidate the fingerprint")
	}
}

func TestApplyRefusesASecretLiteral(t *testing.T) {
	k := newFakeKind("Policy", "updates")
	svc := NewService(k)
	docs := []Doc{doc("Policy", "db", map[string]any{"password": "hunter2"})}
	plan, err := svc.Plan(context.Background(), docs, false, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Summary.Invalid != 1 || plan.Steps[0].Reason != ReasonSecretLiteral {
		t.Fatalf("a literal secret must be invalid: %+v", plan.Steps)
	}
	if _, err := svc.Apply(context.Background(), docs, false, plan.Fingerprint, allowAll, nil); !errors.Is(err, ErrPlanInvalid) {
		t.Fatalf("want ErrPlanInvalid, got %v", err)
	}
	ok := []Doc{doc("Policy", "db", map[string]any{"password": "${secret:DB_PASSWORD}"})}
	plan, err = svc.Plan(context.Background(), ok, false, allowAll)
	if err != nil || plan.Summary.Create != 1 {
		t.Fatalf("a reference must plan a create: %+v %v", plan.Summary, err)
	}
}

func TestApplySkipsStepsTheCallerMayNotTake(t *testing.T) {
	roles, policies := newFakeKind("Role", "roles"), newFakeKind("Policy", "updates")
	roles.put("old", map[string]any{"x": 1})
	svc := NewService(roles, policies)
	docs := []Doc{doc("Role", "new", map[string]any{"x": 2}), doc("Policy", "p", map[string]any{"a": 1})}
	can := allowOnly("roles.view", "updates.view", "updates.manage")
	plan, err := svc.Plan(context.Background(), docs, true, can)
	if err != nil {
		t.Fatal(err)
	}
	denied := map[string]string{}
	for _, st := range plan.Steps {
		if !st.Allowed {
			denied[st.Kind+"/"+st.Name] = st.Permission
		}
	}
	if denied["Role/new"] != "roles.manage" || denied["Role/old"] != "roles.delete" || len(denied) != 2 {
		t.Fatalf("denied steps must name their key: %v", denied)
	}
	res, err := svc.Apply(context.Background(), docs, true, plan.Fingerprint, can, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Applied != 1 || res.Skipped != 2 || len(roles.applied) != 0 {
		t.Fatalf("only the policy create may run: %+v, role ops %d", res, len(roles.applied))
	}
}

func TestPlanSkipsAKindTheCallerCannotView(t *testing.T) {
	roles := newFakeKind("Role", "roles")
	roles.put("secret-role", map[string]any{"x": 1})
	svc := NewService(roles)
	plan, err := svc.Plan(context.Background(), []Doc{doc("Role", "x", map[string]any{})}, true, allowOnly())
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) != 0 || len(plan.SkippedKinds) != 1 || plan.SkippedKinds[0].Permission != "roles.view" {
		t.Fatalf("an unviewable kind must be skipped whole: %+v", plan)
	}
	docs, err := svc.Export(context.Background(), nil, allowOnly())
	if err != nil || len(docs) != 0 {
		t.Fatalf("export leaked %d documents", len(docs))
	}
}

func TestApplyStopsAtTheFirstFailure(t *testing.T) {
	k := newFakeKind("Policy", "updates")
	k.failOn = "b"
	svc := NewService(k)
	docs := []Doc{doc("Policy", "a", nil), doc("Policy", "b", nil), doc("Policy", "c", nil)}
	plan, err := svc.Plan(context.Background(), docs, false, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	res, err := svc.Apply(context.Background(), docs, false, plan.Fingerprint, allowAll, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Applied != 1 || res.Failed != 1 || res.Results[2].Status != StatusPending {
		t.Fatalf("want a applied, b failed, c not run: %+v", res.Results)
	}
}

func TestZipAndStreamDecodeAlike(t *testing.T) {
	docs := []Doc{doc("Policy", "a/b", map[string]any{"x": 1}), doc("Policy", "a b", map[string]any{"x": 2})}
	z, err := EncodeZip(docs, func(string) string { return "policies" })
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodeZip(z)
	if err != nil {
		t.Fatal(err)
	}
	if len(back) != 2 || back[0].Metadata.Name != "a/b" || back[1].Metadata.Name != "a b" {
		t.Fatalf("zip lost a document or a name: %+v", back)
	}
	if _, err := DecodeStream([]byte("apiVersion: mcharbor.io/v1\nkind: Policy\nmetdata: {name: x}\n")); !errors.Is(err, ErrBundle) {
		t.Fatal("an unknown top-level field must be refused")
	}
}

func mustCanonical(spec map[string]any) map[string]any {
	s, err := canonicalSpec(spec)
	if err != nil {
		return map[string]any{"unencodable": err.Error()}
	}
	return s
}
