// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// GitOps rows of the shared `health` facet: each Argo CD application and Flux object is
// up, degraded (out of sync, progressing, suspended) or down. The detail is fixed text,
// because a report is circulated and Argo CD's or Flux's own messages can name internals.

// Source keys of the GitOps reads, for the annex.
const (
	srcArgoApplications = "kubernetes_argocd_applications"
	srcFluxObjects      = "kubernetes_flux_objects"
)

// gitopsHealthReader is optional on a facetReader, so a reader without GitOps (a test's)
// keeps contributing nodes, deployments and pods alone.
type gitopsHealthReader interface {
	gitopsHealth(ctx context.Context, c Cluster, f facetProjector) ([]plugin.ReportHealthRow, []plugin.ReportSourceStatus)
}

func (l liveFacetReader) gitopsHealth(ctx context.Context, c Cluster, f facetProjector) ([]plugin.ReportHealthRow, []plugin.ReportSourceStatus) {
	if l.plugin.gitops == nil {
		return nil, nil
	}
	return gitopsHealthRows(ctx, l.plugin.gitops.svc, c, f, l.logError)
}

// gitopsHealthRows reads both lists through the service (and its cache) and projects them.
// A cluster without Argo CD or Flux adds no row and no source.
func gitopsHealthRows(ctx context.Context, svc *gitopsService, c Cluster, f facetProjector,
	logError func(msg string, args ...any)) ([]plugin.ReportHealthRow, []plugin.ReportSourceStatus) {
	var rows []plugin.ReportHealthRow
	var sources []plugin.ReportSourceStatus
	label := func(base string) string { return base + " (" + orFirst(c.Name, c.ID) + ")" }

	started := time.Now()
	argo, err := svc.ArgoApplications(ctx, c.ID)
	switch {
	case err != nil:
		logError("kubernetes: facet argocd list failed", "cluster", c.ID, "error", err)
		sources = append(sources, failedFacetSource(srcArgoApplications, label("Argo CD applications"), "the list request failed or was refused"))
	case argo.Denied != nil:
		sources = append(sources, failedFacetSource(srcArgoApplications, label("Argo CD applications"), "the cluster credential may not list applications"))
	case argo.Installed:
		sources = append(sources, plugin.ReportSourceStatus{Key: srcArgoApplications, Label: label("Argo CD applications"),
			OK: true, DurationMS: time.Since(started).Milliseconds()})
		for _, app := range argo.Applications {
			status, detail := argoHealth(app)
			rows = append(rows, plugin.ReportHealthRow{
				FacetIdentity: f.ident("argocd-application", app.Namespace, app.Name, ""), Status: status, Detail: detail,
			})
		}
	}

	started = time.Now()
	flux, err := svc.Flux(ctx, c.ID)
	switch {
	case err != nil:
		logError("kubernetes: facet flux list failed", "cluster", c.ID, "error", err)
		sources = append(sources, failedFacetSource(srcFluxObjects, label("Flux objects"), "the list request failed or was refused"))
	case flux.Denied != nil:
		sources = append(sources, failedFacetSource(srcFluxObjects, label("Flux objects"), "the cluster credential may not list Flux objects"))
	case flux.Installed:
		sources = append(sources, plugin.ReportSourceStatus{Key: srcFluxObjects, Label: label("Flux objects"),
			OK: true, DurationMS: time.Since(started).Milliseconds()})
		for _, obj := range flux.Items {
			status, detail := fluxHealth(obj)
			kind := "flux-kustomization"
			if obj.Kind == "helmreleases" {
				kind = "flux-helmrelease"
			}
			rows = append(rows, plugin.ReportHealthRow{
				FacetIdentity: f.ident(kind, obj.Namespace, obj.Name, ""), Status: status, Detail: detail,
			})
		}
	}
	return rows, sources
}

// argoHealth maps sync and health status onto the facet's up / degraded / down.
func argoHealth(app ArgoApplication) (status, detail string) {
	switch app.HealthStatus {
	case "Degraded":
		return "down", "degraded"
	case "Missing":
		return "down", "missing"
	case "Progressing":
		return "degraded", "progressing"
	case "Suspended":
		return "degraded", "suspended"
	}
	if app.SyncStatus == "OutOfSync" {
		return "degraded", "out of sync"
	}
	if app.HealthStatus == "Healthy" && app.SyncStatus == "Synced" {
		return "up", ""
	}
	return "unknown", ""
}

// fluxHealth maps Ready, suspension and drift onto the facet's vocabulary.
func fluxHealth(obj FluxObject) (status, detail string) {
	switch {
	case obj.Ready == "False":
		return "down", "not ready"
	case obj.Suspended:
		return "degraded", "suspended"
	case obj.Drift:
		return "degraded", "out of sync"
	case obj.Ready == "True":
		return "up", ""
	}
	return "unknown", ""
}
