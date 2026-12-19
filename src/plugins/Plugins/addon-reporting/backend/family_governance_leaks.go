// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"sort"
)

// srcLeakFindings is the host leak scanner's open findings. The host returns only the findings
// the report's user may see, and a finding never carries the text around a hit.
const srcLeakFindings = "leak_findings"

// govLeakRow is one open leak finding: the secret's name and where, never a value or snippet.
type govLeakRow struct {
	ID            string `json:"id"`
	SecretName    string `json:"secretName"`
	SecretVersion int    `json:"secretVersion"`
	Class         string `json:"class"`
	Kind          string `json:"kind"`
	EnvironmentID string `json:"environmentId"`
	ResourceName  string `json:"resourceName"`
	Status        string `json:"status"`
	FirstSeen     string `json:"firstSeen"`
	LastSeen      string `json:"lastSeen"`
}

// govCollectLeaks reads the open findings. A host without the leak scanner answers 404, which
// marks the source unavailable and the section says so instead of reporting a clean result.
func govCollectLeaks(ctx context.Context, api *hostAPI, g *governanceData) {
	api.getList(ctx, srcLeakFindings, "Leak scan findings", "/api/leakscan/findings",
		map[string]string{"status": "open", "per_page": "1000"}, &g.Leaks)
}

// leakSourceCatalog is the ad-hoc menu entry for the leak findings.
func leakSourceCatalog() []sourceDescriptor {
	return []sourceDescriptor{
		{srcLeakFindings, "Open secret leak findings: which vault secret's value was found where it should not be (stack variable, compose file, container environment or log, build log, stored logs), its class (leak, delivered by McHarbor, or an old version) and when it was first and last seen. Names only, never a value",
			[]string{"secret", "class", "kind", "where", "environment", "first_seen", "last_seen"}},
	}
}

// projectLeaks is projectSource's case for the leak findings; nil for any other key.
func projectLeaks(snap *Snapshot, key string, cap int) any {
	if key != srcLeakFindings {
		return nil
	}
	out := make([]map[string]any, 0, cap)
	for i, l := range snap.Governance.Leaks {
		if i >= cap {
			break
		}
		out = append(out, map[string]any{
			"secret": l.SecretName, "class": l.Class, "kind": l.Kind, "where": l.ResourceName,
			"environment": l.EnvironmentID, "first_seen": l.FirstSeen, "last_seen": l.LastSeen,
		})
	}
	return out
}

// leakKindLabel names a source kind for a reader.
func leakKindLabel(kind string) string {
	switch kind {
	case "stack_env":
		return "Stack variable"
	case "compose":
		return "Compose file"
	case "container_env":
		return "Container environment"
	case "container_logs":
		return "Container log"
	case "build_logs":
		return "Build log"
	case "stored_logs":
		return "Stored logs"
	}
	return orDash(kind)
}

// leakClassLabel names a finding class for a reader.
func leakClassLabel(class string) string {
	switch class {
	case "leak":
		return "Leak"
	case "delivered":
		return "Delivered (consider file mode)"
	case "old_value":
		return "Old value"
	}
	return orDash(class)
}

// leakSection is the secrets-hygiene report's "Leaks" section: the open findings, leaks first.
func leakSection(snap *Snapshot) Section {
	s := section(Tactical, "Leaks")
	if !snap.available(srcLeakFindings) {
		return withBlocks(s, govNotAssessed(snap, srcLeakFindings, "The leak scan"))
	}
	rows := append([]govLeakRow(nil), snap.Governance.Leaks...)
	sort.SliceStable(rows, func(i, j int) bool {
		if (rows[i].Class == "leak") != (rows[j].Class == "leak") {
			return rows[i].Class == "leak"
		}
		return rows[i].SecretName < rows[j].SecretName
	})
	leaks := 0
	for _, r := range rows {
		if r.Class == "leak" {
			leaks++
		}
	}
	s = withBlocks(s,
		para("The leak scan matches keyed fingerprints of each vault value against stack variables, compose files, "+
			"container environments, container and build logs. A finding names the secret and where it was seen; "+
			"the text around it is never stored, so it is not in this report either."),
		kpis(
			KPI{Label: "Open findings", Value: fmtInt(len(rows))},
			KPI{Label: "Leaks", Value: fmtInt(leaks), Status: countStatus(leaks, 0, 1)},
		))
	if len(rows) == 0 {
		return withBlocks(s, callout(StatusGood, "No open findings", "No vault value was found where it should not be."))
	}
	cells := make([][]Cell, 0, len(rows))
	for _, r := range rows {
		cells = append(cells, []Cell{
			mono(r.SecretName),
			cell(leakClassLabel(r.Class)),
			cell(leakKindLabel(r.Kind)),
			cell(orDash(r.ResourceName)),
			cell(fmtDate(parseTS(r.FirstSeen))),
		})
	}
	return withBlocks(s, table([]Column{
		{Label: "Secret", Width: 2.0},
		{Label: "Class", Width: 1.6},
		{Label: "Found in", Width: 1.6},
		{Label: "Where", Width: 1.8},
		{Label: "First seen", Width: 1.3},
	}, cells, "Open leak findings", "Rotate a leaked secret, then replace the pasted value with a vault reference."))
}

// withBlocks appends blocks to a section.
func withBlocks(s Section, blocks ...Block) Section {
	s.Blocks = append(s.Blocks, blocks...)
	return s
}
