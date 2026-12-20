// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"sort"
	"strconv"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// Host features in the facet tables.
//
// Builds, status pages, maintenance windows and stack Git backups are owned
// by the host, not by a platform plugin, so no provider can contribute them
// through the host's facet family. This plugin already reads their routes for
// the integration sources, so it answers for them itself, exactly as it does
// for Docker: a facetPlatform appended to its own facetData, built from the
// snapshot, in the row types every platform uses. Nothing in core/plugin is
// involved.
//
// Every platform here is Supplemental: it is listed and broken down, but it
// never enters a headline KPI, because "Protected" or "Up now" would otherwise
// change meaning for a report whose Docker and platform numbers did not move.

const (
	facetPlatformBuilds      = "builds"
	facetPlatformStatusPages = "status-pages"
	facetPlatformMaintenance = "maintenance"
	facetPlatformGitBackup   = "git-backup"
)

// facetIntegrationPlatform is one host feature's projection onto one facet.
type facetIntegrationPlatform struct {
	Platform string
	Label    string
	Source   string
	Project  func(d *integrationsData) plugin.ReportFacetResult
}

// facetIntegrationPlatforms lists, per facet, the host features that answer it.
// Capacity, exposure and cost have no host-feature row; the inventory row is
// the SBOM, whose package count and format ride in InventoryRow.Packages and Detail.
func facetIntegrationPlatforms() map[string][]facetIntegrationPlatform {
	return map[string][]facetIntegrationPlatform{
		plugin.ReportFacetHealth: {
			{facetPlatformStatusPages, "Status pages", srcStatusPages, statusPageHealth},
			{facetPlatformBuilds, "Builds", srcBuildRuns, buildHealth},
			{facetPlatformMaintenance, "Maintenance windows", srcMaintenance, maintenanceHealth},
		},
		plugin.ReportFacetProtection: {
			{facetPlatformGitBackup, "Stack Git backups", srcStackGitBackups, gitBackupProtection},
			{facetPlatformUpdatePosture, "Container update posture", srcUpdateHistory, updatePostureProtection},
		},
		plugin.ReportFacetCapacity: {
			{facetPlatformDataRoot, "Data root", srcDataRoot, dataRootCapacity},
		},
		plugin.ReportFacetInventory: {
			{facetPlatformSBOM, "Image SBOMs", srcImageSBOM, sbomInventory},
		},
	}
}

// facetIntegrationSources are the integration sources a facet's host-feature
// platforms read, so a report that takes the facet collects them.
func facetIntegrationSources(facet string) []string {
	var out []string
	for _, p := range facetIntegrationPlatforms()[facet] {
		out = append(out, p.Source)
	}
	return out
}

// integrationFacets projects every host feature that answers facet. A source
// that did not load is a not-OK platform carrying the collector's note, never
// a platform with zero rows.
func integrationFacets(snap *Snapshot, facet string) []facetPlatform {
	var out []facetPlatform
	for _, ip := range facetIntegrationPlatforms()[facet] {
		p := facetPlatform{Platform: ip.Platform, Label: ip.Label, OK: true, Supplemental: true}
		if !snap.available(ip.Source) {
			p.OK = false
			p.Note = orDash(snap.note(ip.Source), "unavailable")
			out = append(out, p)
			continue
		}
		p.Result = ip.Project(&snap.Integrations)
		stampPlatform(&p.Result, ip.Platform)
		out = append(out, p)
	}
	return out
}

func integrationIdentity(platform, kind, name, owner string) plugin.ReportFacetIdentity {
	return plugin.ReportFacetIdentity{Platform: platform, Kind: kind, ID: name, Name: name, Owner: owner}
}

func statusPageHealth(d *integrationsData) plugin.ReportFacetResult {
	var r plugin.ReportFacetResult
	for _, c := range d.StatusPages {
		status := "unknown"
		switch strings.ToLower(c.State) {
		case "operational":
			status = "up"
		case "degraded":
			status = "degraded"
		case "outage":
			status = "down"
		}
		detail := ""
		if c.Uptime != nil {
			detail = "uptime " + strconv.FormatFloat(*c.Uptime, 'f', 2, 64) + "%"
		}
		r.Health = append(r.Health, plugin.ReportHealthRow{
			FacetIdentity: integrationIdentity(facetPlatformStatusPages, "status page component", c.Component, c.Page),
			Status:        status, Detail: detail,
		})
	}
	return r
}

// buildHealth reports each definition by its most recent run: a build that
// failed last time is down until a later run succeeds.
func buildHealth(d *integrationsData) plugin.ReportFacetResult {
	latest := map[string]buildRunRow{}
	for _, b := range d.BuildRuns {
		if cur, ok := latest[b.Definition]; !ok || parseTS(b.StartedAt).After(parseTS(cur.StartedAt)) {
			latest[b.Definition] = b
		}
	}
	names := make([]string, 0, len(latest))
	for n := range latest {
		names = append(names, n)
	}
	sort.Strings(names)
	var r plugin.ReportFacetResult
	for _, n := range names {
		b := latest[n]
		status := "unknown"
		switch strings.ToLower(b.Status) {
		case "succeeded":
			status = "up"
		case "failed":
			status = "down"
		}
		r.Health = append(r.Health, plugin.ReportHealthRow{
			FacetIdentity: integrationIdentity(facetPlatformBuilds, "build definition", n, ""),
			Status:        status, Since: parseTS(b.StartedAt), Detail: strings.TrimSpace(b.Ref + " " + b.Commit),
		})
	}
	return r
}

// maintenanceHealth lists only windows still open: a closed window is history,
// which the maintenance section already prints, not a current state.
func maintenanceHealth(d *integrationsData) plugin.ReportFacetResult {
	var r plugin.ReportFacetResult
	for _, m := range d.Maintenance {
		if strings.TrimSpace(m.EndedAt) != "" {
			continue
		}
		r.Health = append(r.Health, plugin.ReportHealthRow{
			FacetIdentity: integrationIdentity(facetPlatformMaintenance, "environment", m.Environment, ""),
			Status:        "degraded", Since: parseTS(m.StartedAt), Detail: "in maintenance: " + orDash(m.Reason, "no reason given"),
		})
	}
	return r
}

// gitBackupProtection treats a plan as protected only when it is enabled and
// its last run succeeded; the repository is off the McHarbor host by design.
func gitBackupProtection(d *integrationsData) plugin.ReportFacetResult {
	var r plugin.ReportFacetResult
	for _, b := range d.StackBackups {
		good := b.Enabled && strings.EqualFold(b.LastStatus, "success")
		row := plugin.ReportProtectionRow{
			FacetIdentity: integrationIdentity(facetPlatformGitBackup, "stack backup plan", b.Plan, b.Branch),
			Protected:     good, Method: "git", OffHost: true,
			Note: strings.TrimSpace(b.LastStatus + " " + b.LastCommit),
		}
		if good {
			row.LastGood = parseTS(b.LastRunAt)
		}
		if !b.Enabled {
			row.Note = "plan disabled"
		}
		r.Protection = append(r.Protection, row)
	}
	return r
}
