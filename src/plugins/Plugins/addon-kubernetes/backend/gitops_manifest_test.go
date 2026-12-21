// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

func readManifest(t *testing.T) plugin.Manifest {
	t.Helper()
	raw, err := os.ReadFile("../plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var m plugin.Manifest
	if err := yaml.Unmarshal(raw, &m); err != nil {
		t.Fatalf("plugin.yaml: %v", err)
	}
	return m
}

// TestGitOpsRoutesDeclared: every GitOps route is gated by a key this plugin owns, reads
// ride on kubernetes.view, and every action names its audit action; suspend is a warning.
func TestGitOpsRoutesDeclared(t *testing.T) {
	m := readManifest(t)
	owned := map[string]bool{}
	for _, p := range m.AddsPerms {
		owned[p.Key] = true
	}
	wantAudit := map[string]string{
		"POST /api/kubernetes/gitops/argocd/applications/{namespace}/{name}/sync":        auditArgoSynced,
		"POST /api/kubernetes/gitops/argocd/applications/{namespace}/{name}/refresh":     auditArgoRefreshed,
		"POST /api/kubernetes/gitops/argocd/applications/{namespace}/{name}/diff/reveal": auditArgoValuesRevealed,
		"PUT /api/kubernetes/gitops/argocd/settings":                                     auditArgoSettingsUpdated,
		"DELETE /api/kubernetes/gitops/argocd/settings":                                  auditArgoSettingsRemoved,
		"POST /api/kubernetes/gitops/flux/{kind}/{namespace}/{name}/reconcile":           auditFluxReconciled,
		"POST /api/kubernetes/gitops/flux/{kind}/{namespace}/{name}/suspend":             auditFluxSuspended,
		"POST /api/kubernetes/gitops/flux/{kind}/{namespace}/{name}/resume":              auditFluxResumed,
	}
	seen := 0
	for _, r := range m.Contribs.Routes {
		if !strings.HasPrefix(r.Path, "/api/kubernetes/gitops/") {
			continue
		}
		seen++
		id := r.Method + " " + r.Path
		if !owned[r.Requires] {
			t.Errorf("%s is gated by %q, which the plugin does not own", id, r.Requires)
		}
		if r.Method == http.MethodGet {
			if r.Requires != "kubernetes.view" {
				t.Errorf("%s reads under %q, want kubernetes.view", id, r.Requires)
			}
			continue
		}
		want, known := wantAudit[id]
		if !known {
			t.Errorf("%s is a mutating route the test does not know", id)
			continue
		}
		if r.AuditAction != want || r.AuditEntityType == "" || r.AuditRequired == nil || !*r.AuditRequired {
			t.Errorf("%s audit = %q/%q, want %q with an entity type", id, r.AuditAction, r.AuditEntityType, want)
		}
		if strings.HasSuffix(r.Path, "/suspend") != (r.AuditSeverity == "warning") {
			t.Errorf("%s audit severity = %q", id, r.AuditSeverity)
		}
		if strings.HasPrefix(r.Path, "/api/kubernetes/gitops/argocd/settings") {
			if r.Requires != "kubernetes.clusters.manage" {
				t.Errorf("%s is gated by %q, want kubernetes.clusters.manage", id, r.Requires)
			}
		} else if r.Requires != permGitOpsManage {
			t.Errorf("%s is gated by %q, want %s", id, r.Requires, permGitOpsManage)
		}
	}
	if seen != 13 {
		t.Errorf("%d GitOps routes declared, want 13", seen)
	}
}

// TestGitOpsPermissionAndVersionAgree: the Go manifest and plugin.yaml carry the same
// version and the same env-scoped gitops key, so RegisterPermissions offers it.
func TestGitOpsPermissionAndVersionAgree(t *testing.T) {
	m := readManifest(t)
	if m.Version != manifest.Version {
		t.Errorf("plugin.yaml version %q, Go manifest %q", m.Version, manifest.Version)
	}
	found := false
	for _, p := range manifest.AddsPerms {
		if p.Key == permGitOpsManage {
			found = p.Scope == "env"
		}
	}
	if !found {
		t.Errorf("%s is not declared env-scoped in the Go manifest", permGitOpsManage)
	}
	if len(m.AddsPerms) != len(manifest.AddsPerms) {
		t.Errorf("plugin.yaml declares %d keys, the Go manifest %d", len(m.AddsPerms), len(manifest.AddsPerms))
	}
}
