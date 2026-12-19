// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	discoveryfake "k8s.io/client-go/discovery/fake"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	clienttesting "k8s.io/client-go/testing"
)

// --- fixtures -----------------------------------------------------------------

var (
	gvrApplications   = schema.GroupVersionResource{Group: "argoproj.io", Version: "v1alpha1", Resource: "applications"}
	gvrKustomizations = schema.GroupVersionResource{Group: "kustomize.toolkit.fluxcd.io", Version: "v1", Resource: "kustomizations"}
	gvrHelmReleases   = schema.GroupVersionResource{Group: "helm.toolkit.fluxcd.io", Version: "v2", Resource: "helmreleases"}
	gvrGitRepos       = schema.GroupVersionResource{Group: "source.toolkit.fluxcd.io", Version: "v1", Resource: "gitrepositories"}
	gvrHelmCharts     = schema.GroupVersionResource{Group: "source.toolkit.fluxcd.io", Version: "v1", Resource: "helmcharts"}
)

func apiResources(gvr schema.GroupVersionResource, kind string) *metav1.APIResourceList {
	return &metav1.APIResourceList{
		GroupVersion: gvr.GroupVersion().String(),
		APIResources: []metav1.APIResource{{Name: gvr.Resource, Kind: kind, Namespaced: true}},
	}
}

var argoDiscovery = []*metav1.APIResourceList{apiResources(gvrApplications, "Application")}

var fluxDiscovery = []*metav1.APIResourceList{
	apiResources(gvrKustomizations, "Kustomization"),
	apiResources(gvrHelmReleases, "HelmRelease"),
	{
		GroupVersion: "source.toolkit.fluxcd.io/v1",
		APIResources: []metav1.APIResource{
			{Name: "gitrepositories", Kind: "GitRepository", Namespaced: true},
			{Name: "helmcharts", Kind: "HelmChart", Namespaced: true},
		},
	},
}

// fakeGitOps returns a service over client-go's fake dynamic client and fake discovery.
func fakeGitOps(t *testing.T, resources []*metav1.APIResourceList, objects ...runtime.Object) (*gitopsService, *dynamicfake.FakeDynamicClient, *discoveryfake.FakeDiscovery) {
	t.Helper()
	listKinds := map[schema.GroupVersionResource]string{
		gvrApplications:   "ApplicationList",
		gvrKustomizations: "KustomizationList",
		gvrHelmReleases:   "HelmReleaseList",
		gvrGitRepos:       "GitRepositoryList",
		gvrHelmCharts:     "HelmChartList",
		{Group: "source.toolkit.fluxcd.io", Version: "v1", Resource: "ocirepositories"}: "OCIRepositoryList",
		{Group: "source.toolkit.fluxcd.io", Version: "v1", Resource: "buckets"}:         "BucketList",
	}
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), listKinds, objects...)
	disc := &discoveryfake.FakeDiscovery{Fake: &clienttesting.Fake{Resources: resources}}
	svc := newGitOpsService(func(context.Context, string) (gitopsClient, string, error) {
		return gitopsClient{dyn: dyn, disc: disc}, "c1", nil
	})
	return svc, dyn, disc
}

func obj(apiVersion, kind, namespace, name string, fields map[string]any) *unstructured.Unstructured {
	o := map[string]any{
		"apiVersion": apiVersion,
		"kind":       kind,
		"metadata":   map[string]any{"namespace": namespace, "name": name, "resourceVersion": "100"},
	}
	for k, v := range fields {
		o[k] = v
	}
	return &unstructured.Unstructured{Object: o}
}

func argoApp(name string, extra map[string]any) *unstructured.Unstructured {
	fields := map[string]any{
		"spec": map[string]any{
			"project": "default",
			"source":  map[string]any{"repoURL": "https://git.example/apps.git", "path": "apps/" + name, "targetRevision": "main"},
		},
		"status": map[string]any{
			"sync":   map[string]any{"status": "OutOfSync", "revision": "abc123"},
			"health": map[string]any{"status": "Degraded", "message": "1 of 2 pods ready"},
			"operationState": map[string]any{
				"phase": "Failed", "message": "one or more objects failed to apply",
				"startedAt": "2026-12-18T10:00:00Z", "finishedAt": "2026-12-18T10:00:05Z",
			},
			"resources": []any{
				map[string]any{"group": "apps", "version": "v1", "kind": "Deployment", "namespace": "web", "name": "api",
					"status": "OutOfSync", "health": map[string]any{"status": "Degraded"}},
				map[string]any{"group": "", "version": "v1", "kind": "Service", "namespace": "web", "name": "api", "status": "Synced"},
				map[string]any{"group": "batch", "version": "v1", "kind": "Job", "namespace": "web", "name": "migrate",
					"status": "OutOfSync", "hook": true},
				map[string]any{"group": "", "version": "v1", "kind": "ConfigMap", "namespace": "web", "name": "old",
					"status": "OutOfSync", "requiresPruning": true},
			},
		},
	}
	for k, v := range extra {
		fields[k] = v
	}
	return obj("argoproj.io/v1alpha1", "Application", "argocd", name, fields)
}

// --- mapping ------------------------------------------------------------------

// TestArgoApplicationMapping: status, source and the drift split — hooks are never drift,
// and a live-only extra (requiresPruning) is counted apart from OutOfSync.
func TestArgoApplicationMapping(t *testing.T) {
	detail := argoApplicationOf(argoApp("shop", nil).Object)
	app := detail.ArgoApplication
	if app.SyncStatus != "OutOfSync" || app.HealthStatus != "Degraded" || app.Project != "default" {
		t.Fatalf("status mapped wrong: %+v", app)
	}
	if app.RepoURL != "https://git.example/apps.git" || app.Path != "apps/shop" || app.TargetRevision != "main" {
		t.Errorf("source mapped wrong: %+v", app)
	}
	if app.DriftCount != 1 || app.PruneCount != 1 {
		t.Errorf("drift = %d, prune = %d; want 1 and 1 (the hook is not drift)", app.DriftCount, app.PruneCount)
	}
	if len(detail.Drift) != 2 {
		t.Fatalf("drawer lists %d resources, want 2: %+v", len(detail.Drift), detail.Drift)
	}
	for _, r := range detail.Drift {
		if r.Hook {
			t.Errorf("a hook reached the drift list: %+v", r)
		}
	}
	if app.LastOperation == nil || app.LastOperation.Phase != "Failed" || app.LastOperation.Message == "" {
		t.Errorf("last operation mapped wrong: %+v", app.LastOperation)
	}
	if app.OperationRunning {
		t.Error("a finished operation reads as running")
	}

	running := argoApplicationOf(argoApp("shop", map[string]any{"operation": map[string]any{"sync": map[string]any{}}}).Object)
	if !running.OperationRunning {
		t.Error("a pending top-level operation does not read as running")
	}

	multi := argoApplicationOf(argoApp("multi", map[string]any{"spec": map[string]any{"sources": []any{
		map[string]any{"repoURL": "https://charts.example", "chart": "redis", "targetRevision": "19.0.1"},
		map[string]any{"repoURL": "https://git.example/values.git"},
	}}}).Object)
	if multi.SourceCount != 2 || multi.Chart != "redis" || multi.TargetRevision != "19.0.1" {
		t.Errorf("multi-source mapped wrong: %+v", multi.ArgoApplication)
	}
}

func kustomization(name, applied, ready string, suspend bool) *unstructured.Unstructured {
	return obj("kustomize.toolkit.fluxcd.io/v1", "Kustomization", "flux-system", name, map[string]any{
		"spec": map[string]any{"suspend": suspend, "sourceRef": map[string]any{"kind": "GitRepository", "name": "infra"}},
		"status": map[string]any{
			"lastAppliedRevision":   applied,
			"lastAttemptedRevision": applied,
			"conditions":            []any{map[string]any{"type": "Ready", "status": ready, "reason": "ReconciliationSucceeded"}},
		},
	})
}

// TestFluxKustomizationDrift: applied revision behind the source, or Ready=False, is
// drift; a suspended object in step is not, but is reported as suspended.
func TestFluxKustomizationDrift(t *testing.T) {
	sources := sourceRevisions{sourceKey("GitRepository", "flux-system", "infra"): "main@sha1:bbbb"}
	cases := []struct {
		name    string
		in      *unstructured.Unstructured
		drift   bool
		reasons []string
	}{
		{"in step", kustomization("a", "main@sha1:bbbb", "True", false), false, nil},
		{"behind", kustomization("b", "main@sha1:aaaa", "True", false), true, []string{driftRevisionBehind}},
		{"not ready", kustomization("c", "main@sha1:bbbb", "False", false), true, []string{driftNotReady}},
		{"suspended in step", kustomization("d", "main@sha1:bbbb", "True", true), false, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := fluxObjectOf("kustomizations", tc.in.Object, sources)
			if f.Drift != tc.drift || len(f.DriftReasons) != len(tc.reasons) {
				t.Fatalf("drift = %v %v, want %v %v", f.Drift, f.DriftReasons, tc.drift, tc.reasons)
			}
			for i, r := range tc.reasons {
				if f.DriftReasons[i] != r {
					t.Errorf("reason %d = %q, want %q", i, f.DriftReasons[i], r)
				}
			}
			if f.SourceRevision != "main@sha1:bbbb" || f.SourceNamespace != "flux-system" {
				t.Errorf("source not resolved: %+v", f)
			}
		})
	}
	if !fluxObjectOf("kustomizations", kustomization("d", "x", "True", true).Object, sources).Suspended {
		t.Error("suspend is not reported")
	}
}

func helmRelease(applied, drifted string) *unstructured.Unstructured {
	conditions := []any{map[string]any{"type": "Ready", "status": "True"}}
	if drifted != "" {
		conditions = append(conditions, map[string]any{"type": "Drifted", "status": drifted, "reason": "DriftDetected"})
	}
	return obj("helm.toolkit.fluxcd.io/v2", "HelmRelease", "apps", "redis", map[string]any{
		"status": map[string]any{"helmChart": "flux-system/apps-redis", "lastAppliedRevision": applied, "conditions": conditions},
	})
}

// TestFluxHelmReleaseDrift: the chart version is compared only when both sides read as a
// chart version (fact G5), and the Drifted condition shows when drift detection reports.
func TestFluxHelmReleaseDrift(t *testing.T) {
	chart := sourceKey("HelmChart", "flux-system", "apps-redis")
	behind := fluxObjectOf("helmreleases", helmRelease("19.0.0", "").Object, sourceRevisions{chart: "19.0.1"})
	if !behind.Drift || behind.DriftReasons[0] != driftRevisionBehind {
		t.Errorf("an older chart version is not drift: %+v", behind)
	}
	unknownFormat := fluxObjectOf("helmreleases", helmRelease("19.0.0", "").Object, sourceRevisions{chart: "main@sha1:abcd"})
	if unknownFormat.Drift {
		t.Errorf("an unverified revision format was compared: %+v", unknownFormat)
	}
	drifted := fluxObjectOf("helmreleases", helmRelease("19.0.1", "True").Object, sourceRevisions{chart: "19.0.1"})
	if !drifted.Drift || drifted.Drifted != "True" || drifted.DriftReasons[0] != driftHelmDrifted {
		t.Errorf("the Drifted condition is not drift: %+v", drifted)
	}
}

// --- reads through the fake client ----------------------------------------------

// TestGitOpsMissingCRDIsEmptyState: a cluster without Argo CD or Flux answers
// installed:false, never an error.
func TestGitOpsMissingCRDIsEmptyState(t *testing.T) {
	svc, _, _ := fakeGitOps(t, nil)
	argo, err := svc.ArgoApplications(context.Background(), "")
	if err != nil || argo.Installed || argo.Applications == nil || len(argo.Applications) != 0 {
		t.Errorf("argo = %+v, %v; want an empty, not-installed list", argo, err)
	}
	flux, err := svc.Flux(context.Background(), "")
	if err != nil || flux.Installed || flux.Items == nil || len(flux.Items) != 0 {
		t.Errorf("flux = %+v, %v; want an empty, not-installed list", flux, err)
	}
	if _, err := svc.FluxReconcile(context.Background(), "", "kustomizations", "flux-system", "apps"); !errors.Is(err, errGitOpsNotInstalled) {
		t.Errorf("an action on a missing CRD = %v, want errGitOpsNotInstalled", err)
	}
}

// TestGitOpsListsAndCaches: both tabs list through the dynamic client, Flux resolves its
// sources, and a second read inside the TTL is served from memory until an action.
func TestGitOpsListsAndCaches(t *testing.T) {
	resources := append(append([]*metav1.APIResourceList{}, argoDiscovery...), fluxDiscovery...)
	gitRepo := obj("source.toolkit.fluxcd.io/v1", "GitRepository", "flux-system", "infra", map[string]any{
		"status": map[string]any{"artifact": map[string]any{"revision": "main@sha1:bbbb"}},
	})
	svc, dyn, _ := fakeGitOps(t, resources, argoApp("shop", nil), kustomization("apps", "main@sha1:aaaa", "True", false), gitRepo)
	clock := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return clock }

	argo, err := svc.ArgoApplications(context.Background(), "")
	if err != nil || !argo.Installed || len(argo.Applications) != 1 || argo.Applications[0].DriftCount != 1 {
		t.Fatalf("argo list = %+v, %v", argo, err)
	}
	flux, err := svc.Flux(context.Background(), "")
	if err != nil || !flux.KustomizeInstalled || len(flux.Items) != 1 || !flux.Items[0].Drift {
		t.Fatalf("flux list = %+v, %v", flux, err)
	}

	lists := func() int {
		n := 0
		for _, a := range dyn.Actions() {
			if a.GetVerb() == "list" {
				n++
			}
		}
		return n
	}
	before := lists()
	if _, err := svc.ArgoApplications(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if lists() != before {
		t.Error("a read inside the TTL listed the cluster again")
	}
	if _, err := svc.ArgoRefresh(context.Background(), "", "argocd", "shop", false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ArgoApplications(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if lists() == before {
		t.Error("an action did not invalidate the cached list")
	}
}

// TestGitOpsForbiddenNamesVerbAndResource: a credential that may not list Applications
// gets a Denied payload naming the verb and resource, not an error and not a retry.
func TestGitOpsForbiddenNamesVerbAndResource(t *testing.T) {
	svc, dyn, _ := fakeGitOps(t, argoDiscovery)
	dyn.PrependReactor("list", "applications", func(clienttesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(schema.GroupResource{Group: "argoproj.io", Resource: "applications"}, "", errors.New("rbac"))
	})
	list, err := svc.ArgoApplications(context.Background(), "")
	if err != nil {
		t.Fatalf("a forbidden list returned an error: %v", err)
	}
	if list.Denied == nil || list.Denied.Verb != "list" || list.Denied.Resource != "applications.argoproj.io" {
		t.Errorf("denied = %+v, want list applications.argoproj.io", list.Denied)
	}
	listCalls := 0
	for _, a := range dyn.Actions() {
		if a.GetVerb() == "list" {
			listCalls++
		}
	}
	if listCalls != 1 {
		t.Errorf("the forbidden list was tried %d times, want once", listCalls)
	}
}

// --- patch bodies (golden) -------------------------------------------------------

func TestGitOpsPatchBodiesGolden(t *testing.T) {
	at := time.Date(2026, 12, 18, 14, 5, 6, 123456789, time.FixedZone("CET", 3600))
	cases := map[string]struct{ got, want string }{
		"refresh normal": {string(refreshPatch(false)), `{"metadata":{"annotations":{"argocd.argoproj.io/refresh":"normal"}}}`},
		"refresh hard":   {string(refreshPatch(true)), `{"metadata":{"annotations":{"argocd.argoproj.io/refresh":"hard"}}}`},
		"reconcile":      {string(reconcilePatch(at)), `{"metadata":{"annotations":{"reconcile.fluxcd.io/requestedAt":"2026-12-18T13:05:06.123456789Z"}}}`},
		"suspend":        {string(suspendPatch(true)), `{"spec":{"suspend":true}}`},
		"resume":         {string(suspendPatch(false)), `{"spec":{"suspend":false}}`},
		"sync multi-source": {string(syncPatch("9", "carol", "", []string{"v1.2.0", "main"}, false)),
			`[{"op":"test","path":"/metadata/resourceVersion","value":"9"},` +
				`{"op":"add","path":"/operation","value":{"initiatedBy":{"username":"carol"},` +
				`"info":[{"name":"Initiated from","value":"McHarbor"}],"sync":{"revisions":["v1.2.0","main"],"prune":false}}}]`},
		"sync": {string(syncPatch("100", "alice", "v1.2.0", nil, false)),
			`[{"op":"test","path":"/metadata/resourceVersion","value":"100"},` +
				`{"op":"add","path":"/operation","value":{"initiatedBy":{"username":"alice"},` +
				`"info":[{"name":"Initiated from","value":"McHarbor"}],"sync":{"revision":"v1.2.0","prune":false}}}]`},
		"sync prune no revision": {string(syncPatch("7", "bob", "", nil, true)),
			`[{"op":"test","path":"/metadata/resourceVersion","value":"7"},` +
				`{"op":"add","path":"/operation","value":{"initiatedBy":{"username":"bob"},` +
				`"info":[{"name":"Initiated from","value":"McHarbor"}],"sync":{"prune":true}}}]`},
	}
	for name, c := range cases {
		if c.got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, c.got, c.want)
		}
	}
}

// --- the Kubernetes-API sync path -------------------------------------------------

// TestArgoSyncKubernetesPath: a sync writes operation with initiatedBy, refuses while an
// operation runs without patching, and a stale resourceVersion is a conflict.
func TestArgoSyncKubernetesPath(t *testing.T) {
	ctx := context.Background()

	svc, dyn, _ := fakeGitOps(t, argoDiscovery, argoApp("shop", nil))
	if _, err := svc.ArgoSyncKubernetes(ctx, "", "argocd", "shop", "alice", "main", nil, false); err != nil {
		t.Fatalf("sync: %v", err)
	}
	got, err := dyn.Resource(gvrApplications).Namespace("argocd").Get(ctx, "shop", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if user, _, _ := unstructured.NestedString(got.Object, "operation", "initiatedBy", "username"); user != "alice" {
		t.Errorf("initiatedBy.username = %q, want alice", user)
	}
	if prune, _, _ := unstructured.NestedBool(got.Object, "operation", "sync", "prune"); prune {
		t.Error("prune is on by default")
	}

	busy, busyDyn, _ := fakeGitOps(t, argoDiscovery, argoApp("shop", map[string]any{"operation": map[string]any{"sync": map[string]any{}}}))
	if _, err := busy.ArgoSyncKubernetes(ctx, "", "argocd", "shop", "alice", "", nil, false); !errors.Is(err, errGitOpsOperationRunning) {
		t.Errorf("sync during an operation = %v, want errGitOpsOperationRunning", err)
	}
	for _, a := range busyDyn.Actions() {
		if a.GetVerb() == "patch" {
			t.Error("a sync was written while an operation was running")
		}
	}

	stale, staleDyn, _ := fakeGitOps(t, argoDiscovery, argoApp("shop", nil))
	staleDyn.PrependReactor("get", "applications", func(clienttesting.Action) (bool, runtime.Object, error) {
		old := argoApp("shop", nil)
		old.SetResourceVersion("99")
		return true, old, nil
	})
	if _, err := stale.ArgoSyncKubernetes(ctx, "", "argocd", "shop", "alice", "", nil, false); !errors.Is(err, errGitOpsConflict) {
		t.Errorf("sync on a stale resourceVersion = %v, want errGitOpsConflict", err)
	}
}

// TestGitOpsInputsAllowListed: an unknown kind, a bad name and a bad revision never reach
// the dynamic client.
func TestGitOpsInputsAllowListed(t *testing.T) {
	ctx := context.Background()
	svc, dyn, _ := fakeGitOps(t, fluxDiscovery)
	if _, err := svc.FluxSuspend(ctx, "", "secrets", "flux-system", "apps", true); !errors.Is(err, errGitOpsBadKind) {
		t.Errorf("kind secrets = %v, want errGitOpsBadKind", err)
	}
	if _, err := svc.FluxReconcile(ctx, "", "kustomizations", "../etc", "apps"); !errors.Is(err, errGitOpsBadName) {
		t.Errorf("namespace ../etc = %v, want errGitOpsBadName", err)
	}
	if _, err := svc.ArgoSyncKubernetes(ctx, "", "argocd", "shop", "alice", "main; rm -rf", nil, false); !errors.Is(err, errGitOpsBadRevision) {
		t.Errorf("revision with a space = %v, want errGitOpsBadRevision", err)
	}
	if n := len(dyn.Actions()); n != 0 {
		t.Errorf("%d calls reached the dynamic client", n)
	}
}
