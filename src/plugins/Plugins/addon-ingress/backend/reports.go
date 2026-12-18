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
	sources := src(true, "")
	// Blocked counts are firewall events, which ingress.waf.view guards; without it the rows keep the mode only.
	var blocked map[string]int
	if ok, err := host.RBAC.HasPermission(req.UserID, req.EnvironmentID, "ingress.waf.view"); err == nil && ok {
		from, to := req.PeriodStart.UTC().Format(wafEventTimeLayout), req.PeriodEnd.UTC().Format(wafEventTimeLayout)
		if blocked, err = r.plugin.svc.st.blockedCounts(ctx, req.EnvironmentID, from, to); err != nil {
			blocked = nil
			sources = append(sources, plugin.ReportSourceStatus{Key: "ingress.waf.events", Label: "Ingress firewall events", OK: false, Note: "could not be read"})
		} else {
			sources = append(sources, plugin.ReportSourceStatus{Key: "ingress.waf.events", Label: "Ingress firewall events", OK: true})
		}
	}
	return plugin.ReportFacetResult{Exposure: exposureRows(req, routes, blocked), Sources: sources}, nil
}

// wafVia is the firewall part of an exposure row: the mode, and in the period's blocked count when the
// reader may see firewall events (blocked is nil when they may not).
func wafVia(rt Route, blocked map[string]int) string {
	mode := rt.WAFMode
	if mode == "" {
		mode = WAFOff
	}
	out := "WAF " + string(mode)
	if blocked != nil && mode != WAFOff {
		out += fmt.Sprintf(", %d blocked", blocked[rt.ID])
	}
	return out
}

func exposureRows(req plugin.ReportFacetRequest, routes []Route, blocked map[string]int) []plugin.ReportExposureRow {
	rows := make([]plugin.ReportExposureRow, 0, len(routes))
	for _, rt := range routes {
		tls := "no certificate yet"
		if rt.Cert != nil {
			tls = "TLS until " + rt.Cert.NotAfter[:10]
		}
		tls += "; " + wafVia(rt, blocked)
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
