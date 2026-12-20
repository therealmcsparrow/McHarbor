// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// TestTemplateRoutesDeclared: every data root and template route is gated by a key this plugin
// owns; the reads and the preview ride on kubernetes.view, a create on kubernetes.deploy and the
// root on the global kubernetes.data_root.manage, with their audit actions, the new keys, the
// migration, the menu entry and the version agree between the manifest and the Go code.
func TestTemplateRoutesDeclared(t *testing.T) {
	m := readManifest(t)
	owned := map[string]plugin.PermissionDecl{}
	for _, p := range m.AddsPerms {
		owned[p.Key] = p
	}
	if decl := owned[permDeploy]; decl.Scope != "env" {
		t.Errorf("%s scope = %q, want env", permDeploy, decl.Scope)
	}
	if decl := owned[permDataRootManage]; decl.Scope != "global" {
		t.Errorf("%s scope = %q, want global", permDataRootManage, decl.Scope)
	}
	goKeys := map[string]string{}
	for _, p := range manifest.AddsPerms {
		goKeys[p.Key] = p.Scope
	}
	for _, key := range []string{permDeploy, permDataRootManage} {
		if goKeys[key] != owned[key].Scope || goKeys[key] == "" {
			t.Errorf("%s is %q in main.go and %q in plugin.yaml", key, goKeys[key], owned[key].Scope)
		}
	}
	want := map[string]struct{ perm, audit string }{
		"GET /api/kubernetes/data-root":                     {"kubernetes.view", ""},
		"PUT /api/kubernetes/data-root":                     {permDataRootManage, auditDataRootChanged},
		"POST /api/kubernetes/templates/deployment/preview": {"kubernetes.view", ""},
		"POST /api/kubernetes/templates/deployment":         {permDeploy, auditTemplateDeployed},
	}
	declared := map[string]bool{}
	for _, r := range m.Contribs.Routes {
		id := r.Method + " " + r.Path
		w, ours := want[id]
		if !ours {
			continue
		}
		declared[id] = true
		if r.Requires != w.perm {
			t.Errorf("%s is gated by %q, want %q", id, r.Requires, w.perm)
		}
		if w.audit == "" {
			if r.Method == http.MethodPost && (r.AuditRequired == nil || *r.AuditRequired) {
				t.Errorf("%s changes nothing and must not require an audit", id)
			}
			continue
		}
		if r.AuditAction != w.audit || r.AuditEntityType == "" || r.AuditRequired == nil || !*r.AuditRequired {
			t.Errorf("%s audit = %q/%q, want %q with an entity type", id, r.AuditAction, r.AuditEntityType, w.audit)
		}
	}
	for id := range want {
		if !declared[id] {
			t.Errorf("%s is not declared in plugin.yaml", id)
		}
	}
	foundMigration := false
	for _, mig := range m.Contribs.Migrations {
		foundMigration = foundMigration || mig == "migrations/0004_data_root.sql"
	}
	if !foundMigration {
		t.Error("migrations/0004_data_root.sql is not declared")
	}
	foundMenu := false
	for _, item := range m.Contribs.Menu {
		foundMenu = foundMenu || (item.Path == "/plugins/addon-kubernetes/deploy" && item.LabelKey == "nav.deploy")
	}
	if !foundMenu {
		t.Error("the Deploy sidebar entry is not declared")
	}
	if m.Version != manifest.Version {
		t.Errorf("plugin.yaml version %s differs from main.go %s", m.Version, manifest.Version)
	}
}

// TestManifestApplierAllowListIsUnchanged: the generator creates its objects through the typed
// client, so the applier's kinds, volume types and host paths stay as they were.
func TestManifestApplierAllowListIsUnchanged(t *testing.T) {
	kinds := make([]string, 0, len(applyKinds))
	for k := range applyKinds {
		kinds = append(kinds, k)
	}
	for _, banned := range []string{"PersistentVolume", "PersistentVolumeClaim", "Deployment", "StatefulSet"} {
		if _, ok := applyKinds[banned]; ok {
			t.Errorf("the applier allow-list gained %s: %s", banned, strings.Join(kinds, ", "))
		}
	}
	if got := strings.Join(allowedHostPaths, ","); got != "/var/log,/var/log/pods" {
		t.Errorf("allowed host paths = %s", got)
	}
	if got := strings.Join(volumeTypes, ","); got != "hostPath,configMap,secret,emptyDir,projected" {
		t.Errorf("allowed volume types = %s", got)
	}
}
