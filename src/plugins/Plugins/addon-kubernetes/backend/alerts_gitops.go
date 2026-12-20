// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// isGitOpsCondition reports whether key is one of the Argo CD or Flux conditions.
func isGitOpsCondition(key string) bool {
	switch key {
	case alertArgoOutOfSync, alertArgoDegraded, alertFluxNotReady, alertFluxSuspended:
		return true
	}
	return false
}

// gitopsObservations answers a GitOps condition for one cluster through gitopsService, so
// the engine's poll reuses its 15 s cache instead of adding list calls. A cluster without
// Argo CD or Flux, or whose credential may not read them, has no subjects.
func (a *alertSource) gitopsObservations(ctx context.Context, cluster Cluster, key string) ([]plugin.AlertObservation, error) {
	if a.plugin.gitops == nil {
		return nil, nil
	}
	svc := a.plugin.gitops.svc
	switch key {
	case alertArgoOutOfSync, alertArgoDegraded:
		list, err := svc.ArgoApplications(ctx, cluster.ID)
		if err != nil {
			return nil, err
		}
		return argoObservations(cluster, list, key), nil
	default:
		list, err := svc.Flux(ctx, cluster.ID)
		if err != nil {
			return nil, err
		}
		return fluxObservations(cluster, list, key), nil
	}
}

// argoObservations turns an Application list into one observation per application.
func argoObservations(cluster Cluster, list ArgoList, key string) []plugin.AlertObservation {
	out := make([]plugin.AlertObservation, 0, len(list.Applications))
	for _, app := range list.Applications {
		o := plugin.AlertObservation{
			SubjectID:   cluster.ID + "/argocd/" + app.Namespace + "/" + app.Name,
			SubjectName: cluster.Name + "/" + app.Namespace + "/" + app.Name,
			Context:     map[string]string{"cluster": cluster.Name, "namespace": app.Namespace, "application": app.Name},
		}
		switch key {
		case alertArgoOutOfSync:
			o.Active = app.SyncStatus == "OutOfSync"
			o.ValueLabel = app.SyncStatus
		case alertArgoDegraded:
			o.Active = app.HealthStatus == "Degraded" || app.HealthStatus == "Missing"
			o.ValueLabel = app.HealthStatus
		}
		out = append(out, o)
	}
	return out
}

// fluxObservations turns a Flux list into one observation per object. A suspended object is
// not reported as not ready: its own condition covers it, and Flux leaves the old Ready value.
func fluxObservations(cluster Cluster, list FluxList, key string) []plugin.AlertObservation {
	out := make([]plugin.AlertObservation, 0, len(list.Items))
	for _, item := range list.Items {
		o := plugin.AlertObservation{
			SubjectID:   cluster.ID + "/flux/" + item.Kind + "/" + item.Namespace + "/" + item.Name,
			SubjectName: cluster.Name + "/" + item.Namespace + "/" + item.Name,
			Context:     map[string]string{"cluster": cluster.Name, "namespace": item.Namespace, "kind": item.Kind, "object": item.Name},
		}
		switch key {
		case alertFluxNotReady:
			o.Active = item.Ready == "False" && !item.Suspended
			if o.Active {
				o.ValueLabel = item.ReadyReason
			}
		case alertFluxSuspended:
			o.Active = item.Suspended
			if o.Active {
				o.ValueLabel = "suspended"
			}
		}
		out = append(out, o)
	}
	return out
}
