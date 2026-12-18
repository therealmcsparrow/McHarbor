// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// gitopsFacetReader is the facet test reader plus GitOps over the fake dynamic client.
type gitopsFacetReader struct {
	*fakeFacetReader
	svc *gitopsService
}

func (g gitopsFacetReader) gitopsHealth(ctx context.Context, c Cluster, f facetProjector) ([]plugin.ReportHealthRow, []plugin.ReportSourceStatus) {
	return gitopsHealthRows(ctx, g.svc, c, f, func(string, ...any) {})
}

// TestGitOpsJoinsHealthFacet: an out-of-sync application and a suspended Kustomization land
// in the health facet as degraded, with a source per read, behind kubernetes.view.
func TestGitOpsJoinsHealthFacet(t *testing.T) {
	resources := append(append([]*metav1.APIResourceList{}, argoDiscovery...), fluxDiscovery...)
	synced := argoApp("billing", map[string]any{"status": map[string]any{
		"sync": map[string]any{"status": "Synced"}, "health": map[string]any{"status": "Healthy"},
	}})
	outOfSync := argoApp("shop", map[string]any{"status": map[string]any{
		"sync": map[string]any{"status": "OutOfSync"}, "health": map[string]any{"status": "Healthy"},
	}})
	svc, _, _ := fakeGitOps(t, resources, synced, outOfSync, kustomization("apps", "main@sha1:aaaa", "True", true))

	rd := gitopsFacetReader{fakeFacetReader: &fakeFacetReader{clusterList: []Cluster{testCluster()}}, svc: svc}
	p := &reportProvider{plugin: &KubernetesPlugin{host: plugin.HostContext{RBAC: &fakeRBAC{allow: true}}}, reader: rd}
	res, err := p.ContributeFacet(context.Background(), plugin.ReportFacetRequest{Facet: plugin.ReportFacetHealth, UserID: "u1"})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, row := range res.Health {
		got[row.Kind+"/"+row.Name] = row.Status + ":" + row.Detail
	}
	want := map[string]string{
		"argocd-application/billing": "up:",
		"argocd-application/shop":    "degraded:out of sync",
		"flux-kustomization/apps":    "degraded:suspended",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q (all rows: %v)", k, got[k], v, got)
		}
	}
	keys := map[string]bool{}
	for _, s := range res.Sources {
		keys[s.Key] = s.OK
	}
	if !keys[srcArgoApplications] || !keys[srcFluxObjects] {
		t.Errorf("sources = %v, want an OK source for each GitOps read", keys)
	}

	denied := &reportProvider{plugin: &KubernetesPlugin{host: plugin.HostContext{RBAC: &fakeRBAC{allow: false}}}, reader: rd}
	res, err = denied.ContributeFacet(context.Background(), plugin.ReportFacetRequest{Facet: plugin.ReportFacetHealth, UserID: "u1"})
	if err != nil || len(res.Health) != 0 {
		t.Errorf("a caller without kubernetes.view got %d rows (%v)", len(res.Health), err)
	}
}
