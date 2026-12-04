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

const ingressPlatform = "ingress"

var errNoReportTypes = errors.New("ingress: this provider contributes facets only")

func ingressReportSpec() plugin.ReportProviderSpec {
	return plugin.ReportProviderSpec{
		Slug:        "addon-ingress",
		DisplayName: "Ingress and TLS",
		Facets: []plugin.ReportFacetDecl{{
			Facet: plugin.ReportFacetExposure, Platform: ingressPlatform, PlatformLabelKey: "reporting.platform.label",
		}},
	}
}

// reportProvider answers the exposure facet from the plugin's own routes.
type reportProvider struct{ plugin *IngressPlugin }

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

// ContributeFacet lists every public hostname with its target and TLS state.
// The caller's own ingress.view grant on the environment is re-checked here
// because Reporting's permission says nothing about this plugin's data.
func (r *reportProvider) ContributeFacet(ctx context.Context, req plugin.ReportFacetRequest) (plugin.ReportFacetResult, error) {
	if req.Facet != plugin.ReportFacetExposure {
		return plugin.ReportFacetResult{}, fmt.Errorf("ingress: facet %q is not contributed", req.Facet)
	}
	src := func(ok bool, note string) []plugin.ReportSourceStatus {
		return []plugin.ReportSourceStatus{{Key: "ingress.routes", Label: "Ingress routes", OK: ok, Note: note}}
	}
	host := r.plugin.host
	if r.plugin.svc == nil || host.RBAC == nil || strings.TrimSpace(req.UserID) == "" || strings.TrimSpace(req.EnvironmentID) == "" {
		return plugin.ReportFacetResult{Sources: src(false, "not available")}, nil
	}
	allowed, err := host.RBAC.HasPermission(req.UserID, req.EnvironmentID, "ingress.view")
	if err != nil || !allowed {
		return plugin.ReportFacetResult{Sources: src(false, "not permitted")}, nil
	}
	routes, err := r.plugin.svc.Routes(ctx, req.EnvironmentID)
	if err != nil {
		return plugin.ReportFacetResult{Sources: src(false, "could not be read")}, nil
	}
	return plugin.ReportFacetResult{Exposure: exposureRows(req, routes), Sources: src(true, "")}, nil
}

func exposureRows(req plugin.ReportFacetRequest, routes []Route) []plugin.ReportExposureRow {
	rows := make([]plugin.ReportExposureRow, 0, len(routes))
	for _, rt := range routes {
		tls := "no certificate yet"
		if rt.Cert != nil {
			tls = "TLS until " + rt.Cert.NotAfter[:10]
		}
		rows = append(rows, plugin.ReportExposureRow{
			FacetIdentity: plugin.ReportFacetIdentity{
				Platform: ingressPlatform, Kind: "route", ID: rt.ID, Name: rt.Host + rt.PathPrefix,
				EnvironmentID: req.EnvironmentID, Environment: req.Environment, Owner: rt.Target,
			},
			Protocol: "https", Port: 443, TargetPort: rt.Port, Address: rt.Host + rt.PathPrefix,
			Scope: "public", Via: "ingress (" + tls + ")",
		})
	}
	return rows
}
