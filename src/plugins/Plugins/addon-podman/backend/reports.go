// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// podmanPlatform is the platform token pods carry in the shared facet tables.
const podmanPlatform = "podman"

var errNoReportTypes = errors.New("podman: this provider contributes facets only")

// rbacChecker is the host RBAC call the facet needs, narrowed so tests can fake it.
type rbacChecker interface {
	HasPermission(userID, environmentID, permission string) (bool, error)
}

func podmanReportSpec() plugin.ReportProviderSpec {
	return plugin.ReportProviderSpec{
		Slug:        "addon-podman",
		DisplayName: "Podman",
		Facets: []plugin.ReportFacetDecl{{
			Facet: plugin.ReportFacetInventory, Platform: podmanPlatform, PlatformLabelKey: "reporting.platform.label",
		}},
	}
}

// reportProvider answers the inventory facet with one row per pod.
type reportProvider struct {
	plugin *PodmanPlugin
	rbac   rbacChecker // nil means the host's, read at call time
}

var (
	_ plugin.ReportProviderClient   = (*reportProvider)(nil)
	_ plugin.ReportFacetContributor = (*reportProvider)(nil)
)

// Build is never asked for a type: the provider declares none.
func (r *reportProvider) Build(_ context.Context, _ plugin.ReportRequest) (plugin.ReportResult, error) {
	return plugin.ReportResult{}, errNoReportTypes
}

// Subjects lists nothing; the provider owns no subject kind.
func (r *reportProvider) Subjects(_ context.Context, _ string, _ plugin.ReportRequest) ([]plugin.ReportSubjectOption, error) {
	return nil, nil
}

// ContributeFacet lists the environment's pods. The caller's podman.pods.view
// grant is re-checked because Reporting's own permission says nothing about pods,
// and a Docker environment answers with no rows and a not-OK source.
func (r *reportProvider) ContributeFacet(ctx context.Context, req plugin.ReportFacetRequest) (plugin.ReportFacetResult, error) {
	if req.Facet != plugin.ReportFacetInventory {
		return plugin.ReportFacetResult{}, fmt.Errorf("podman: facet %q is not contributed", req.Facet)
	}
	src := func(ok bool, note string) []plugin.ReportSourceStatus {
		return []plugin.ReportSourceStatus{{Key: "podman.pods", Label: "Podman pods", OK: ok, Note: note}}
	}
	checker := r.rbac
	if checker == nil && r.plugin.host.RBAC != nil {
		checker = r.plugin.host.RBAC
	}
	if r.plugin.svc == nil || checker == nil || strings.TrimSpace(req.UserID) == "" || strings.TrimSpace(req.EnvironmentID) == "" {
		return plugin.ReportFacetResult{Sources: src(false, "not available")}, nil
	}
	allowed, err := checker.HasPermission(req.UserID, req.EnvironmentID, "podman.pods.view")
	if err != nil || !allowed {
		return plugin.ReportFacetResult{Sources: src(false, "not permitted")}, nil
	}
	pods, err := r.plugin.svc.Pods(ctx, req.EnvironmentID)
	if err != nil {
		if _, refused := refusalCode(err); refused {
			return plugin.ReportFacetResult{Sources: src(false, "not a Podman environment")}, nil
		}
		return plugin.ReportFacetResult{Sources: src(false, "could not be read")}, nil
	}
	rows := make([]plugin.ReportInventoryRow, 0, len(pods))
	for _, p := range pods {
		rows = append(rows, plugin.ReportInventoryRow{
			FacetIdentity: plugin.ReportFacetIdentity{
				Platform: podmanPlatform, Kind: "pod", ID: p.ID, Name: p.Name,
				EnvironmentID: req.EnvironmentID, Environment: req.Environment,
			},
			State: p.Status, Created: p.Created,
			Detail: fmt.Sprintf("%d/%d containers running", p.RunningCount, p.ContainerCount),
		})
	}
	return plugin.ReportFacetResult{Inventory: rows, Sources: src(true, "")}, nil
}
