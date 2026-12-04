// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"context"
	"database/sql"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

func policySync(t *testing.T) (*sql.DB, *Service, context.Context) {
	t.Helper()
	database := openRunsDB(t)
	if _, err := database.Exec(`INSERT INTO users (id, username, password_hash) VALUES ('u-admin', 'admin', 'x')`); err != nil {
		t.Fatal(err)
	}
	svc := NewService(abacPolicyKind{svc: rbac.NewPolicyService(database), facts: sqlPolicyFacts{db: database}})
	ctx := context.WithValue(context.Background(), auth.UserContextKey, &auth.User{ID: "u-admin", Username: "admin"})
	return database, svc, ctx
}

func policyDoc(name string, spec map[string]any) Doc {
	return Doc{APIVersion: APIVersion, Kind: "AbacPolicy", Metadata: Metadata{Name: name}, Spec: spec}
}

func allowKeys(keys ...rbac.Permission) Authorizer {
	set := map[rbac.Permission]bool{}
	for _, k := range keys {
		set[k] = true
	}
	return func(_ context.Context, _ string, p rbac.Permission) (bool, error) { return set[p], nil }
}

func stepNamed(t *testing.T, plan Plan, name string) Step {
	t.Helper()
	for _, st := range plan.Steps {
		if st.Name == name {
			return st
		}
	}
	t.Fatalf("no step for %q in %+v", name, plan.Steps)
	return Step{}
}

func policyCount(t *testing.T, database *sql.DB) int {
	t.Helper()
	var n int
	if err := database.QueryRow(`SELECT COUNT(*) FROM rbac_policies`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAbacPolicyRoundTripIsANoOp(t *testing.T) {
	_, svc, ctx := policySync(t)
	docs, err := svc.Export(ctx, []string{"AbacPolicy"}, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) == 0 {
		t.Fatal("the seeded policies were not exported")
	}
	plan, err := svc.Plan(ctx, roundTrip(t, docs), true, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	s := plan.Summary
	if s.Create+s.Change+s.Delete+s.Invalid+s.Widening != 0 {
		t.Fatalf("re-importing the export is not a no-op: %+v %+v", s, plan.Steps)
	}
}

func TestAbacPolicyApplyWithoutPolicyManageIsRefused(t *testing.T) {
	database, svc, ctx := policySync(t)
	before := policyCount(t, database)
	docs := []Doc{policyDoc("block-prod-exec", map[string]any{
		"effect": "deny", "expression": `env.name == "prod"`, "permissions": []any{"containers.manage"}, "enabled": true,
	})}
	can := allowKeys(rbac.PermConfigSyncView, rbac.PermConfigSyncManage, rbac.PermRbacPoliciesView)
	plan, err := svc.Plan(ctx, docs, false, can)
	if err != nil {
		t.Fatal(err)
	}
	if st := stepNamed(t, plan, "block-prod-exec"); st.Allowed || st.Permission != string(rbac.PermRbacPoliciesManage) {
		t.Fatalf("step should need rbac.policies.manage and be denied: %+v", plan.Steps)
	}
	res, err := svc.Apply(ctx, docs, false, plan.Fingerprint, can, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Applied != 0 || res.Skipped != 1 || policyCount(t, database) != before {
		t.Fatalf("a caller without rbac.policies.manage changed policies: %+v", res)
	}
	plan, err = svc.Plan(ctx, docs, false, allowKeys())
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.SkippedKinds) != 1 || len(plan.Steps) != 0 {
		t.Fatalf("a caller without rbac.policies.view saw policy steps: %+v", plan)
	}
}

func TestAbacAllowPolicyWidensAndNeedsItsGrantedKeys(t *testing.T) {
	database, svc, ctx := policySync(t)
	docs := []Doc{policyDoc("ops-may-delete", map[string]any{
		"effect": "allow", "expression": `user.labels["team"] == "ops"`, "permissions": []any{"containers.delete"}, "enabled": true,
	})}
	policyAdmin := allowKeys(rbac.PermRbacPoliciesView, rbac.PermRbacPoliciesManage)
	plan, err := svc.Plan(ctx, docs, false, policyAdmin)
	if err != nil {
		t.Fatal(err)
	}
	st := stepNamed(t, plan, "ops-may-delete")
	if !st.Widens || st.Allowed || len(st.AlsoRequires) != 1 || st.AlsoRequires[0] != "containers.delete" {
		t.Fatalf("an enabled allow must widen and need containers.delete: %+v", st)
	}
	full := allowKeys(rbac.PermRbacPoliciesView, rbac.PermRbacPoliciesManage, rbac.PermContainersDelete)
	plan, err = svc.Plan(ctx, docs, false, full)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Apply(ctx, docs, false, plan.Fingerprint, full, nil); err == nil {
		t.Fatal("a widening apply went through without acceptance")
	}
	before := policyCount(t, database)
	if _, err := svc.ApplyAccepting(ctx, docs, false, plan.Fingerprint, true, full, nil); err != nil {
		t.Fatal(err)
	}
	if policyCount(t, database) != before+1 {
		t.Fatal("the accepted allow policy was not created")
	}
}

func TestAbacPruneKeepsDenyPoliciesAndEffectIsImmutable(t *testing.T) {
	_, svc, ctx := policySync(t)
	docs := []Doc{policyDoc("Production tier is read-only", map[string]any{
		"effect": "allow", "resourceType": "container", "expression": `resource.labels["mcharbor.tier"] == "prod"`,
		"priority": 10, "permissions": []any{"containers.manage"},
	})}
	plan, err := svc.Plan(ctx, docs, true, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	var flipInvalid bool
	deletes := map[string]bool{}
	for _, st := range plan.Steps {
		if st.Name == "Production tier is read-only" && st.Action == ActionInvalid && st.Field == "effect" {
			flipInvalid = true
		}
		if st.Action == ActionDelete {
			deletes[st.Name] = true
		}
	}
	if !flipInvalid {
		t.Fatalf("flipping deny to allow was not refused: %+v", plan.Steps)
	}
	for _, deny := range []string{"PII containers deny exec", "Read-only containers deny delete", "Defer risky actions outside business hours"} {
		if deletes[deny] {
			t.Fatalf("prune planned deleting deny policy %q", deny)
		}
	}
	if !deletes["Team ownership matches user label"] {
		t.Fatalf("prune should delete the unmentioned allow policy: %+v", plan.Steps)
	}
}

func TestAbacAssessReadsWideningConservatively(t *testing.T) {
	k := abacPolicyKind{}
	spec := func(effect string, enabled bool, expr string) map[string]any {
		return map[string]any{"effect": effect, "enabled": enabled, "expression": expr, "permissions": []any{"a.b"}, "priority": 10.0}
	}
	cases := []struct {
		name          string
		action        string
		before, after map[string]any
		widens        bool
	}{
		{"enable an allow", "change", spec("allow", false, "x"), spec("allow", true, "x"), true},
		{"disable an allow", "change", spec("allow", true, "x"), spec("allow", false, "x"), false},
		{"edit an enabled allow", "change", spec("allow", true, "x"), spec("allow", true, "y"), true},
		{"enable a deny", "change", spec("deny", false, "x"), spec("deny", true, "x"), false},
		{"disable a deny", "change", spec("deny", true, "x"), spec("deny", false, "x"), true},
		{"edit an enabled deny", "change", spec("deny", true, "x"), spec("deny", true, "y"), true},
		{"create a disabled allow", "create", nil, spec("allow", false, "x"), false},
		{"create an enabled deny", "create", nil, spec("deny", true, "x"), false},
		{"delete an allow", "delete", spec("allow", true, "x"), nil, false},
		{"delete an enabled deny", "delete", spec("deny", true, "x"), nil, true},
	}
	for _, c := range cases {
		if got, _ := k.Assess(c.action, c.before, c.after); got != c.widens {
			t.Errorf("%s: widens = %t, want %t", c.name, got, c.widens)
		}
	}
}

func TestAbacPluginPoliciesAreInvisibleAndProtected(t *testing.T) {
	database, svc, ctx := policySync(t)
	if _, err := database.Exec(`INSERT INTO rbac_policies (id, name, effect, expression, enabled, created_by, origin)
		VALUES ('plug1', 'plugin guard', 'deny', 'true', 1, 'u-admin', 'addon-x')`); err != nil {
		t.Fatal(err)
	}
	docs, err := svc.Export(ctx, []string{"AbacPolicy"}, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range docs {
		if d.Metadata.Name == "plugin guard" {
			t.Fatal("a plugin-owned policy was exported")
		}
	}
	plan, err := svc.Plan(ctx, []Doc{policyDoc("plugin guard", map[string]any{
		"effect": "deny", "expression": "false", "permissions": []any{"containers.manage"},
	})}, false, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	if st := stepNamed(t, plan, "plugin guard"); st.Action != ActionInvalid || st.Reason != ReasonProtected {
		t.Fatalf("a plugin policy's name was importable: %+v", plan.Steps)
	}
}
