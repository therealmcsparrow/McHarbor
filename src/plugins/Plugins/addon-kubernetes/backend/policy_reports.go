// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// Policy gaps in the reports exposure facet: a namespace with no ingress default-deny, and
// one whose pods do not all meet the baseline Pod Security level.

// srcPolicies is the source key of the policy check in a report's annex.
const srcPolicies = "kubernetes_policies"

// The Via values of a policy-gap exposure row.
const (
	exposureNoIngressDeny = "no ingress default-deny"
	exposureBelowBaseline = "pss below baseline"
)

// policyExposureReader is optional on a facetReader, so a reader without the policy
// service (a test's) keeps contributing services and ingresses alone.
type policyExposureReader interface {
	policyExposure(ctx context.Context, c Cluster, f facetProjector) ([]plugin.ReportExposureRow, []plugin.ReportSourceStatus)
}

func (l liveFacetReader) policyExposure(ctx context.Context, c Cluster, f facetProjector) ([]plugin.ReportExposureRow, []plugin.ReportSourceStatus) {
	if l.plugin.policy == nil {
		return nil, nil
	}
	label := "Namespace policies (" + orFirst(c.Name, c.ID) + ")"
	started := time.Now()
	overview, err := l.plugin.policy.svc.Overview(ctx, c.ID, pssRestricted)
	if err != nil {
		l.logError("kubernetes: facet policy check failed", "cluster", c.ID, "error", err)
		return nil, []plugin.ReportSourceStatus{failedFacetSource(srcPolicies, label, "the policy check failed or was refused")}
	}
	return f.policyExposureRows(overview), []plugin.ReportSourceStatus{{
		Key: srcPolicies, Label: label, OK: true, DurationMS: time.Since(started).Milliseconds(),
	}}
}

// policyExposureRows is one row per gap per namespace.
func (f facetProjector) policyExposureRows(o PolicyOverview) []plugin.ReportExposureRow {
	var out []plugin.ReportExposureRow
	for _, ns := range o.Namespaces {
		id := f.ident("namespace", "", ns.Name, "")
		id.Owner = ns.Name
		if !ns.Coverage.IngressDefaultDeny {
			out = append(out, plugin.ReportExposureRow{FacetIdentity: id, Scope: "cluster", Via: exposureNoIngressDeny})
		}
		if ns.Pods > 0 && ns.Level == pssPrivileged {
			out = append(out, plugin.ReportExposureRow{FacetIdentity: id, Scope: "cluster", Via: exposureBelowBaseline, Address: ns.CurrentLevel})
		}
	}
	return out
}
