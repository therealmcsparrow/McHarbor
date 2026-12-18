// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// TestArgoTokenStaysWithItsHost: moving the connection to another host drops the stored
// token (so it is never sent there), a path change keeps it, and a token supplied in the
// same save as the move is kept.
func TestArgoTokenStaysWithItsHost(t *testing.T) {
	ctx := context.Background()
	g := newGitOpsHarness(t, nil)
	put := func(in ArgoSettingsInput) ArgoSettings {
		t.Helper()
		s, err := g.settings.put(ctx, g.cluster, in)
		if err != nil {
			t.Fatalf("put %+v: %v", in, err)
		}
		return s
	}
	put(ArgoSettingsInput{ServerURL: strp("https://argocd.example"), APIToken: strp("tok-A"), DefaultSyncVia: strp(syncViaArgoCD)})

	if s := put(ArgoSettingsInput{ServerURL: strp("https://argocd.example/argo")}); !s.HasToken || s.DefaultSyncVia != syncViaArgoCD {
		t.Errorf("a path change dropped the token: %+v", s)
	}
	s := put(ArgoSettingsInput{ServerURL: strp("https://evil.example")})
	if s.HasToken || s.DefaultSyncVia != syncViaKubernetes {
		t.Errorf("a host change kept the token: %+v", s)
	}
	if _, found, _ := g.settings.connection(ctx, g.cluster); found {
		t.Error("a connection with the old token is still usable for the new host")
	}
	if s := put(ArgoSettingsInput{ServerURL: strp("https://argocd.example:8443"), APIToken: strp("tok-B")}); !s.HasToken {
		t.Errorf("a token supplied with the move was dropped: %+v", s)
	}
	conn, _, _ := g.settings.connection(ctx, g.cluster)
	if conn.token != "tok-B" {
		t.Errorf("stored token = %q, want the one saved with the move", conn.token)
	}
}

// TestArgoDiffRedactsHelmValues: Helm values in an Argo CD Application or a Flux
// HelmRelease are reported as changed and never shown; other fields still are.
func TestArgoDiffRedactsHelmValues(t *testing.T) {
	app := func(values, replicas string) string {
		return `{"kind":"Application","spec":{"project":"` + replicas + `","source":{"helm":{"values":"` + values +
			`","parameters":[{"name":"db.password","value":"` + values + `"}]}},` +
			`"sources":[{"helm":{"valuesObject":{"db":{"password":"` + values + `"}}}}]}}`
	}
	release := func(values string) string {
		return `{"kind":"HelmRelease","spec":{"interval":"1m","values":{"token":"` + values + `"},"valuesFrom":[{"name":"` + values + `"}]}}`
	}
	diff := diffManagedResources([]argoManagedResource{
		{Group: "argoproj.io", Kind: "Application", Name: "child", TargetState: app("new-pass", "a"), LiveState: app("old-pass", "b")},
		{Group: "helm.toolkit.fluxcd.io", Kind: "HelmRelease", Name: "redis", TargetState: release("new-tok"), LiveState: release("old-tok")},
	})
	out := manifestJSON(t, diff)
	for _, secret := range []string{"new-pass", "old-pass", "new-tok", "old-tok"} {
		if strings.Contains(out, secret) {
			t.Errorf("the diff carries the Helm value %q: %s", secret, out)
		}
	}
	redacted, shown := 0, 0
	for _, r := range diff.Resources {
		for _, f := range r.Fields {
			if f.Redacted {
				redacted++
			} else {
				shown++
			}
		}
	}
	if redacted < 5 {
		t.Errorf("%d redacted fields, want every values/parameters/valuesObject/valuesFrom leaf: %s", redacted, out)
	}
	if shown != 1 || !strings.Contains(out, `"path":"spec.project"`) {
		t.Errorf("a non-values field was hidden or lost (%d shown): %s", shown, out)
	}
}

func multiSourceApp() *unstructured.Unstructured {
	return argoApp("multi", map[string]any{"spec": map[string]any{"project": "default", "sources": []any{
		map[string]any{"repoURL": "https://charts.example", "chart": "redis", "targetRevision": "19.0.1"},
		map[string]any{"repoURL": "https://git.example/values.git", "targetRevision": "main"},
	}}})
}

// TestArgoSyncMultiSourceUsesRevisions: a multi-source application takes one revision per
// source in `revisions`; a single `revision` or a wrong count is refused before any write.
func TestArgoSyncMultiSourceUsesRevisions(t *testing.T) {
	ctx := context.Background()
	svc, dyn, _ := fakeGitOps(t, argoDiscovery, multiSourceApp())
	for name, tc := range map[string]struct {
		revision  string
		revisions []string
	}{
		"single revision": {revision: "v2"},
		"too few":         {revisions: []string{"v2"}},
		"empty entry":     {revisions: []string{"v2", ""}},
	} {
		if _, err := svc.ArgoSyncKubernetes(ctx, "", "argocd", "multi", "alice", tc.revision, tc.revisions, false); !errors.Is(err, errGitOpsBadRevisions) {
			t.Errorf("%s: %v, want errGitOpsBadRevisions", name, err)
		}
	}
	for _, a := range dyn.Actions() {
		if a.GetVerb() == "patch" {
			t.Fatal("a refused multi-source sync was written")
		}
	}
	if _, err := svc.ArgoSyncKubernetes(ctx, "", "argocd", "multi", "alice", "", []string{"19.0.2", "release-2"}, false); err != nil {
		t.Fatalf("multi-source sync: %v", err)
	}
	got, err := dyn.Resource(gvrApplications).Namespace("argocd").Get(ctx, "multi", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	revs, _, _ := unstructured.NestedStringSlice(got.Object, "operation", "sync", "revisions")
	if strings.Join(revs, ",") != "19.0.2,release-2" {
		t.Errorf("operation.sync.revisions = %v", revs)
	}
	if rev, found, _ := unstructured.NestedString(got.Object, "operation", "sync", "revision"); found {
		t.Errorf("a multi-source sync also wrote revision %q", rev)
	}

	single, _, _ := fakeGitOps(t, argoDiscovery, argoApp("shop", nil))
	if _, err := single.ArgoSyncKubernetes(ctx, "", "argocd", "shop", "alice", "", []string{"a"}, false); !errors.Is(err, errGitOpsBadRevisions) {
		t.Errorf("revisions on a single-source app = %v, want errGitOpsBadRevisions", err)
	}
}

// TestArgoRefusalTextOnlyForClusterManagers: Argo CD's own refusal text reaches only a
// caller with kubernetes.clusters.manage; everyone else gets the code, and Argo CD's
// "operation in progress" maps to its own code.
func TestArgoRefusalTextOnlyForClusterManagers(t *testing.T) {
	const remote = "sync window blocks syncs at this time (internal-ops-window)"
	for _, tc := range []struct {
		grants     []string
		wantDetail bool
	}{
		{grants: []string{"kubernetes.view"}, wantDetail: false},
		{grants: []string{"kubernetes.view", permClustersManage}, wantDetail: true},
	} {
		g := newGitOpsHarness(t, tc.grants)
		if _, err := g.settings.put(context.Background(), g.cluster, ArgoSettingsInput{
			ServerURL: strp("https://argocd.example"), APIToken: strp("tok"),
		}); err != nil {
			t.Fatal(err)
		}
		g.argo.err = &argoRefusedError{Status: 400, Message: remote}
		rec, env := g.call(t, http.MethodGet, "/argo/argocd/shop/diff", nil)
		if rec.Code != http.StatusConflict || env.Code != codeArgoRefused {
			t.Fatalf("refusal = %d %q", rec.Code, env.Code)
		}
		if got := strings.Contains(rec.Body.String(), "internal-ops-window"); got != tc.wantDetail {
			t.Errorf("grants %v: remote text in response = %v, want %v (%s)", tc.grants, got, tc.wantDetail, rec.Body.String())
		}
	}

	g := newGitOpsHarness(t, []string{"kubernetes.view"})
	if _, err := g.settings.put(context.Background(), g.cluster, ArgoSettingsInput{
		ServerURL: strp("https://argocd.example"), APIToken: strp("tok"),
	}); err != nil {
		t.Fatal(err)
	}
	g.argo.err = &argoRefusedError{Status: 400, Message: "another operation is already in progress"}
	if rec, env := g.call(t, http.MethodGet, "/argo/argocd/shop/diff", nil); rec.Code != http.StatusConflict || env.Code != codeGitOpsOperationRunning {
		t.Errorf("operation in progress = %d %q, want %q", rec.Code, env.Code, codeGitOpsOperationRunning)
	}
}
