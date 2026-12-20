// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import "testing"

func TestGitOpsConditionsAreContributed(t *testing.T) {
	want := map[string]bool{alertArgoOutOfSync: false, alertArgoDegraded: false, alertFluxNotReady: false, alertFluxSuspended: false}
	for _, c := range kubernetesAlertSpec().Conditions {
		if _, ok := want[c.Key]; ok {
			want[c.Key] = true
			if !isGitOpsCondition(c.Key) {
				t.Errorf("%s is not routed to the GitOps evaluator", c.Key)
			}
		}
	}
	for key, found := range want {
		if !found {
			t.Errorf("alert condition %s is not contributed", key)
		}
	}
}

func TestArgoObservations(t *testing.T) {
	cluster := Cluster{ID: "c1", Name: "prod"}
	list := ArgoList{Applications: []ArgoApplication{
		{Namespace: "argocd", Name: "web", SyncStatus: "OutOfSync", HealthStatus: "Healthy"},
		{Namespace: "argocd", Name: "api", SyncStatus: "Synced", HealthStatus: "Degraded"},
		{Namespace: "argocd", Name: "gone", SyncStatus: "Synced", HealthStatus: "Missing"},
		{Namespace: "argocd", Name: "ok", SyncStatus: "Synced", HealthStatus: "Healthy"},
	}}
	active := func(key string) map[string]bool {
		got := map[string]bool{}
		for _, o := range argoObservations(cluster, list, key) {
			got[o.SubjectID] = o.Active
		}
		return got
	}
	oos := active(alertArgoOutOfSync)
	if !oos["c1/argocd/argocd/web"] || oos["c1/argocd/argocd/api"] || oos["c1/argocd/argocd/ok"] {
		t.Errorf("out-of-sync observations = %v", oos)
	}
	deg := active(alertArgoDegraded)
	if !deg["c1/argocd/argocd/api"] || !deg["c1/argocd/argocd/gone"] || deg["c1/argocd/argocd/web"] || deg["c1/argocd/argocd/ok"] {
		t.Errorf("degraded observations = %v", deg)
	}
}

func TestFluxObservations(t *testing.T) {
	cluster := Cluster{ID: "c1", Name: "prod"}
	list := FluxList{Items: []FluxObject{
		{Kind: "kustomizations", Namespace: "flux-system", Name: "apps", Ready: "False", ReadyReason: "BuildFailed"},
		{Kind: "helmreleases", Namespace: "web", Name: "paused", Ready: "False", Suspended: true},
		{Kind: "helmreleases", Namespace: "web", Name: "fine", Ready: "True"},
	}}
	notReady, suspended := map[string]bool{}, map[string]bool{}
	for _, o := range fluxObservations(cluster, list, alertFluxNotReady) {
		notReady[o.SubjectName] = o.Active
	}
	for _, o := range fluxObservations(cluster, list, alertFluxSuspended) {
		suspended[o.SubjectName] = o.Active
	}
	if !notReady["prod/flux-system/apps"] || notReady["prod/web/paused"] || notReady["prod/web/fine"] {
		t.Errorf("not-ready observations = %v", notReady)
	}
	if !suspended["prod/web/paused"] || suspended["prod/flux-system/apps"] {
		t.Errorf("suspended observations = %v", suspended)
	}
}
