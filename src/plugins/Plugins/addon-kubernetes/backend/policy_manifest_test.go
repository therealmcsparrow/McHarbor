// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// TestPolicyRoutesDeclared: every policy route is gated by a key this plugin owns, the
// reads and the preview ride on kubernetes.view, apply and revert on kubernetes.policy.manage
// and name their audit action; the new key, the migration, the menu entry and the runbook
// step are declared in both the manifest and the Go code.
func TestPolicyRoutesDeclared(t *testing.T) {
	m := readManifest(t)
	owned := map[string]plugin.PermissionDecl{}
	for _, p := range m.AddsPerms {
		owned[p.Key] = p
	}
	if decl, ok := owned[permPolicyManage]; !ok || decl.Scope != "env" {
		t.Fatalf("%s is not declared env-scoped: %+v", permPolicyManage, decl)
	}
	wantAudit := map[string]string{
		"POST /api/kubernetes/policies/apply":  auditPolicyApplied,
		"POST /api/kubernetes/policies/revert": auditPolicyReverted,
	}
	declared := map[string]bool{}
	for _, r := range m.Contribs.Routes {
		if !strings.HasPrefix(r.Path, "/api/kubernetes/policies") {
			continue
		}
		id := r.Method + " " + r.Path
		declared[id] = true
		if _, ok := owned[r.Requires]; !ok {
			t.Errorf("%s is gated by %q, which the plugin does not own", id, r.Requires)
		}
		want, mutating := wantAudit[id]
		if !mutating {
			if r.Requires != "kubernetes.view" {
				t.Errorf("%s is gated by %q, want kubernetes.view", id, r.Requires)
			}
			if r.Method == http.MethodPost && (r.AuditRequired == nil || *r.AuditRequired) {
				t.Errorf("%s changes nothing and must not require an audit", id)
			}
			continue
		}
		if r.Requires != permPolicyManage {
			t.Errorf("%s is gated by %q, want %s", id, r.Requires, permPolicyManage)
		}
		if r.AuditAction != want || r.AuditEntityType == "" || r.AuditRequired == nil || !*r.AuditRequired {
			t.Errorf("%s audit = %q/%q, want %q with an entity type", id, r.AuditAction, r.AuditEntityType, want)
		}
	}
	for _, id := range []string{
		"GET /api/kubernetes/policies", "GET /api/kubernetes/policies/packs", "POST /api/kubernetes/policies/preview",
		"POST /api/kubernetes/policies/apply", "POST /api/kubernetes/policies/revert",
	} {
		if !declared[id] {
			t.Errorf("%s is not declared in plugin.yaml", id)
		}
	}
	foundMigration := false
	for _, mig := range m.Contribs.Migrations {
		foundMigration = foundMigration || mig == "migrations/0003_policy_packs.sql"
	}
	if !foundMigration {
		t.Error("migrations/0003_policy_packs.sql is not declared")
	}
	foundMenu := false
	for _, item := range m.Contribs.Menu {
		foundMenu = foundMenu || (item.Path == "/plugins/addon-kubernetes/policies" && item.LabelKey == "nav.policies")
	}
	if !foundMenu {
		t.Error("the Policies sidebar entry is not declared")
	}
	raw := string(mustReadManifestText(t))
	if !strings.Contains(raw, "key: k8s.policy.check") || !strings.Contains(raw, "description_key: runbook.steps.k8s_policy_check") {
		t.Error("the k8s.policy.check runbook step is not declared")
	}
	foundCondition := false
	for _, c := range kubernetesAlertSpec().Conditions {
		foundCondition = foundCondition || c.Key == alertNamespacePolicyDrift
	}
	if !foundCondition {
		t.Errorf("alert condition %s is not contributed", alertNamespacePolicyDrift)
	}
}

func mustReadManifestText(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("../plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
