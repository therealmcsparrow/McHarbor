// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"net/url"
	"sort"
	"strconv"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// Lifecycle source keys: environment migrations, sign-in history, external secret
// sources and the data-root reading. Each reads a host route gated by the
// feature's own key, so a collector never shows a caller more than that feature's page.
const (
	srcEnvMigrations = "int_env_migrations"
	srcSignIns       = "int_sign_ins"
	srcSecretSources = "int_secret_sources"
	srcSecretRefs    = "int_secret_source_refs"
	srcDataRoot      = "int_data_root"
)

const facetPlatformDataRoot = "data-root"

// signInPageSize is how many of the newest sign-in attempts one read keeps.
const signInPageSize = 1000

type envMigrationRow struct {
	Source              string
	Target              string
	Mode                string
	Status              string
	StartedBy           string
	StartedAt           string
	FinishedAt          string
	StacksMoved         int
	StacksRolledBack    int
	ContainersMoved     int
	BytesCopied         int64
	CommittedContainers string
	CommittedVolumes    string
}

type signInRow struct {
	User    string
	At      string
	IP      string
	Browser string
	Result  string
	Reason  string
}

type secretSourceRow struct {
	Source       string
	Provider     string
	Mode         string
	CacheTTL     int
	Environment  string
	LastTestAt   string
	LastTest     string
	Available    bool
	Copies       int
	LastSyncedAt string
	Approvals    int
}

// danglingRefRow is one resource holding a reference its external source can no longer serve.
type danglingRefRow struct {
	Source       string
	Ref          string
	Reason       string
	ResourceType string
	Resource     string
	Environment  string
	RemovedAt    string
}

type dataRootRow struct {
	Environment string
	Root        string
	FsType      string
	FreeBytes   int64
	Workloads   int
	CheckedAt   string
}

// lifecycleJobs are merged into integrationJobs.
func lifecycleJobs(ctx context.Context, api *hostAPI, d *integrationsData, period Period) map[string]func() {
	return map[string]func(){
		srcEnvMigrations: func() { collectEnvMigrations(ctx, api, d, period) },
		srcSignIns:       func() { collectSignIns(ctx, api, d, period) },
		srcSecretSources: func() { collectSecretSources(ctx, api, d) },
		srcSecretRefs:    func() { collectDanglingRefs(ctx, api, d) },
		srcDataRoot:      func() { collectDataRoots(ctx, api, d) },
	}
}

// lifecycleSourceCatalog is the planner's menu entry for each lifecycle source.
func lifecycleSourceCatalog() []sourceDescriptor {
	return []sourceDescriptor{
		{srcEnvMigrations, "Environment migrations that finished inside the period: which environment moved to which, in what mode, who started it and how it ended, how many stacks and containers moved or were rolled back, the bytes copied and whether the old containers and volumes were committed away", []string{"source", "target", "mode", "status", "started_by", "started_at", "finished_at", "stacks_moved", "stacks_rolled_back", "containers_moved", "bytes_copied", "committed_containers", "committed_volumes"}},
		{srcSignIns, "Sign-in attempts per user inside the period: when, from which IP address and browser, whether it succeeded and why it failed. Kept for the instance's sign-in history retention (security.signin_history_days, 7 to 365 days); the newest 1000 attempts", []string{"user", "at", "ip", "browser", "result", "reason"}},
		{srcSecretSources, "External secret sources (vault managers McHarbor reads from): provider, mode, cache lifetime, last connection test, whether the plugin serving it is installed, how many values it copied into the vault's copy table, when it last synced and how many resource approvals name it", []string{"source", "provider", "mode", "cache_ttl_seconds", "environment", "last_test_at", "last_test_result", "plugin_available", "copies", "last_synced_at", "approvals"}},
		{srcSecretRefs, "References to an external secret source that was removed or renamed: the source name, the reference text, why it no longer resolves (removed, renamed or approve again), the resource that saved it, its environment and when the source was removed. Names and ids only, never a value; these are the deploys that will fail", []string{"source", "ref", "reason", "resource_type", "resource", "environment", "removed_at"}},
		{srcDataRoot, "Data root per environment: the configured root, the filesystem type and free bytes at the last check, when that check ran and how many workload folders sit under the root", []string{"environment", "root", "fs_type", "free_bytes", "workloads", "checked_at"}},
	}
}

// projectLifecycle projects one lifecycle source as an explicit allowlist, or returns nil
// when key is not one of them.
func projectLifecycle(d *integrationsData, key string, cap int) any {
	out := []map[string]any{}
	add := func(m map[string]any) bool {
		if len(out) >= cap {
			return false
		}
		out = append(out, m)
		return true
	}
	switch key {
	case srcEnvMigrations:
		for _, r := range d.EnvMigrations {
			if !add(map[string]any{
				"source": r.Source, "target": r.Target, "mode": r.Mode, "status": r.Status,
				"started_by": r.StartedBy, "started_at": r.StartedAt, "finished_at": r.FinishedAt,
				"stacks_moved": r.StacksMoved, "stacks_rolled_back": r.StacksRolledBack,
				"containers_moved": r.ContainersMoved, "bytes_copied": r.BytesCopied,
				"committed_containers": r.CommittedContainers, "committed_volumes": r.CommittedVolumes,
			}) {
				break
			}
		}
	case srcSignIns:
		for _, r := range d.SignIns {
			if !add(map[string]any{
				"user": r.User, "at": r.At, "ip": r.IP, "browser": r.Browser, "result": r.Result, "reason": r.Reason,
			}) {
				break
			}
		}
	case srcSecretSources:
		for _, r := range d.SecretSources {
			if !add(map[string]any{
				"source": r.Source, "provider": r.Provider, "mode": r.Mode, "cache_ttl_seconds": r.CacheTTL,
				"environment": r.Environment, "last_test_at": r.LastTestAt, "last_test_result": r.LastTest,
				"plugin_available": r.Available, "copies": r.Copies, "last_synced_at": r.LastSyncedAt, "approvals": r.Approvals,
			}) {
				break
			}
		}
	case srcSecretRefs:
		for _, r := range d.DanglingRefs {
			if !add(map[string]any{
				"source": r.Source, "ref": r.Ref, "reason": r.Reason, "resource_type": r.ResourceType,
				"resource": r.Resource, "environment": r.Environment, "removed_at": r.RemovedAt,
			}) {
				break
			}
		}
	case srcDataRoot:
		for _, r := range d.DataRoots {
			if !add(map[string]any{
				"environment": r.Environment, "root": r.Root, "fs_type": r.FsType, "free_bytes": r.FreeBytes,
				"workloads": r.Workloads, "checked_at": r.CheckedAt,
			}) {
				break
			}
		}
	default:
		return nil
	}
	return out
}

// collectEnvMigrations reads the migration list (environments.migrate) and keeps the ones that
// finished inside the period; a migration still running has no finish time and is not history yet.
func collectEnvMigrations(ctx context.Context, api *hostAPI, d *integrationsData, period Period) {
	started := time.Now()
	const label = "Environment migrations"
	var rows []struct {
		SourceEnv           string `json:"sourceEnv"`
		TargetEnv           string `json:"targetEnv"`
		Mode                string `json:"mode"`
		Status              string `json:"status"`
		CreatedByName       string `json:"createdByName"`
		StartedBy           string `json:"startedBy"`
		StartedByName       string `json:"startedByName"`
		StartedAt           string `json:"startedAt"`
		FinishedAt          string `json:"finishedAt"`
		CommittedContainers string `json:"committedContainers"`
		CommittedVolumes    string `json:"committedVolumes"`
		Plan                struct {
			SourceName string `json:"sourceName"`
			TargetName string `json:"targetName"`
		} `json:"plan"`
		Items []struct {
			Kind      string `json:"kind"`
			Status    string `json:"status"`
			BytesDone int64  `json:"bytesDone"`
		} `json:"items"`
	}
	if ok, note := api.doGet(ctx, "/api/envmigrate", nil, &rows); !ok {
		api.record(srcEnvMigrations, label, false, note, started)
		return
	}
	d.EnvMigrations = nil
	for _, m := range rows {
		if m.FinishedAt == "" {
			continue
		}
		if len(inPeriod([]string{m.FinishedAt}, period, func(s string) string { return s })) == 0 {
			continue
		}
		r := envMigrationRow{
			Source: firstNonEmpty(m.Plan.SourceName, m.SourceEnv), Target: firstNonEmpty(m.Plan.TargetName, m.TargetEnv),
			Mode: m.Mode, Status: m.Status, StartedBy: firstNonEmpty(m.StartedByName, m.StartedBy, m.CreatedByName),
			StartedAt: m.StartedAt, FinishedAt: m.FinishedAt,
			CommittedContainers: m.CommittedContainers, CommittedVolumes: m.CommittedVolumes,
		}
		for _, it := range m.Items {
			r.BytesCopied += it.BytesDone
			switch {
			case it.Kind == "stack" && it.Status == "done":
				r.StacksMoved++
			case it.Kind == "stack" && it.Status == "rolled_back":
				r.StacksRolledBack++
			case it.Kind == "container" && it.Status == "done":
				r.ContainersMoved++
			}
		}
		d.EnvMigrations = append(d.EnvMigrations, r)
	}
	sort.SliceStable(d.EnvMigrations, func(a, b int) bool { return d.EnvMigrations[a].FinishedAt > d.EnvMigrations[b].FinishedAt })
	if len(d.EnvMigrations) > 200 {
		d.EnvMigrations = d.EnvMigrations[:200]
	}
	api.record(srcEnvMigrations, label, true, "", started)
}

// collectSignIns reads the installation-wide sign-in feed (sessions.view) for the period.
func collectSignIns(ctx context.Context, api *hostAPI, d *integrationsData, period Period) {
	started := time.Now()
	const label = "Sign-in history"
	params := map[string]string{"per_page": strconv.Itoa(signInPageSize)}
	if !period.PointInTime && !period.Start.IsZero() && !period.End.IsZero() {
		params["since"] = period.Start.UTC().Format(time.RFC3339)
		params["until"] = period.End.UTC().Format(time.RFC3339)
	}
	var rows []struct {
		Username  string `json:"username"`
		CreatedAt string `json:"createdAt"`
		IPAddress string `json:"ipAddress"`
		Browser   string `json:"browser"`
		Succeeded bool   `json:"succeeded"`
		Reason    string `json:"reason"`
	}
	if ok, note := api.doGet(ctx, "/api/users/sign-ins", params, &rows); !ok {
		api.record(srcSignIns, label, false, note, started)
		return
	}
	d.SignIns = nil
	for _, r := range rows {
		res := "failed"
		if r.Succeeded {
			res = "succeeded"
		}
		d.SignIns = append(d.SignIns, signInRow{User: r.Username, At: r.CreatedAt, IP: r.IPAddress, Browser: r.Browser, Result: res, Reason: r.Reason})
	}
	note := ""
	if len(rows) >= signInPageSize {
		note = "newest " + strconv.Itoa(signInPageSize) + " attempts"
	}
	api.record(srcSignIns, label, true, note, started)
}

// collectSecretSources reads the external-source inventory (secrets.view).
func collectSecretSources(ctx context.Context, api *hostAPI, d *integrationsData) {
	started := time.Now()
	const label = "External secret sources"
	var rows []struct {
		Name            string `json:"name"`
		ProviderType    string `json:"providerType"`
		Mode            string `json:"mode"`
		CacheTTLSeconds int    `json:"cacheTtlSeconds"`
		EnvironmentID   string `json:"environmentId"`
		LastTestAt      string `json:"lastTestAt"`
		LastTestOK      *bool  `json:"lastTestOk"`
		LastTestCode    string `json:"lastTestCode"`
		Available       bool   `json:"available"`
		Usage           struct {
			Copies       int    `json:"copies"`
			LastSyncedAt string `json:"lastSyncedAt"`
			Approvals    int    `json:"approvals"`
		} `json:"usage"`
	}
	if ok, note := api.doGet(ctx, "/api/secrets/sources/inventory", nil, &rows); !ok {
		api.record(srcSecretSources, label, false, note, started)
		return
	}
	d.SecretSources = nil
	for _, r := range rows {
		test := "never tested"
		if r.LastTestOK != nil {
			test = "failed"
			if *r.LastTestOK {
				test = "ok"
			} else if r.LastTestCode != "" {
				test = "failed (" + r.LastTestCode + ")"
			}
		}
		d.SecretSources = append(d.SecretSources, secretSourceRow{
			Source: r.Name, Provider: r.ProviderType, Mode: r.Mode, CacheTTL: r.CacheTTLSeconds,
			Environment: r.EnvironmentID, LastTestAt: r.LastTestAt, LastTest: test, Available: r.Available,
			Copies: r.Usage.Copies, LastSyncedAt: r.Usage.LastSyncedAt, Approvals: r.Usage.Approvals,
		})
	}
	api.record(srcSecretSources, label, true, "", started)
}

// collectDanglingRefs reads the references whose external source was removed or renamed
// (secrets.view, installation-wide). A resource shows by its name when the host knows it, else its id.
func collectDanglingRefs(ctx context.Context, api *hostAPI, d *integrationsData) {
	started := time.Now()
	const label = "References to removed secret sources"
	var rows []struct {
		Source        string `json:"source"`
		Ref           string `json:"ref"`
		Reason        string `json:"reason"`
		ResourceType  string `json:"resourceType"`
		ResourceID    string `json:"resourceId"`
		ResourceName  string `json:"resourceName"`
		EnvironmentID string `json:"environmentId"`
		RemovedAt     string `json:"removedAt"`
	}
	if ok, note := api.doGet(ctx, "/api/secrets/sources/dangling", nil, &rows); !ok {
		api.record(srcSecretRefs, label, false, note, started)
		return
	}
	d.DanglingRefs = nil
	for _, r := range rows {
		name := r.ResourceName
		if name == "" {
			name = r.ResourceID
		}
		d.DanglingRefs = append(d.DanglingRefs, danglingRefRow{
			Source: r.Source, Ref: r.Ref, Reason: r.Reason, ResourceType: r.ResourceType, Resource: name,
			Environment: r.EnvironmentID, RemovedAt: r.RemovedAt,
		})
	}
	api.record(srcSecretRefs, label, true, "", started)
}

// collectDataRoots reads each environment's data-root setting (environments.view); an
// environment with no root set has nothing to report.
func collectDataRoots(ctx context.Context, api *hostAPI, d *integrationsData) {
	started := time.Now()
	const label = "Data root"
	var envs []envRow
	if ok, note := api.doGet(ctx, "/api/environments", map[string]string{"per_page": "100"}, &envs); !ok {
		api.record(srcDataRoot, label, false, note, started)
		return
	}
	if len(envs) > integrationItemCap {
		envs = envs[:integrationItemCap]
	}
	type setting struct {
		DataRoot       string `json:"dataRoot"`
		CheckFsType    string `json:"checkFsType"`
		CheckFreeBytes int64  `json:"checkFreeBytes"`
		CheckedAt      string `json:"checkedAt"`
		Workloads      int    `json:"workloads"`
	}
	rows := make([]*dataRootRow, len(envs))
	notes := make([]string, len(envs))
	fanOut(len(envs), func(i int) {
		var s setting
		ok, note := api.doGet(ctx, "/api/data-root/"+url.PathEscape(envs[i].ID), nil, &s)
		if !ok {
			notes[i] = note
			return
		}
		if s.DataRoot == "" {
			return
		}
		rows[i] = &dataRootRow{Environment: envs[i].Name, Root: s.DataRoot, FsType: s.CheckFsType,
			FreeBytes: s.CheckFreeBytes, Workloads: s.Workloads, CheckedAt: s.CheckedAt}
	})
	denied, missing := countNotes(notes)
	d.DataRoots = nil
	for _, r := range rows {
		if r != nil {
			d.DataRoots = append(d.DataRoots, *r)
		}
	}
	ok, note := itemOutcome(len(envs), denied, missing)
	api.record(srcDataRoot, label, ok, note, started)
}

// dataRootCapacity reports each environment's free space at its data root. Only free bytes are
// measured, so the row carries them as Capacity with HasUsed false rather than inventing a total.
func dataRootCapacity(d *integrationsData) plugin.ReportFacetResult {
	const gib = float64(1 << 30)
	var r plugin.ReportFacetResult
	for _, x := range d.DataRoots {
		if x.CheckedAt == "" {
			continue
		}
		id := integrationIdentity(facetPlatformDataRoot, "data root", x.Root, x.Environment)
		id.Environment = x.Environment
		r.Capacity = append(r.Capacity, plugin.ReportCapacityRow{
			FacetIdentity: id, Resource: "free space (" + orDash(x.FsType) + ", " + strconv.Itoa(x.Workloads) + " workloads)",
			Capacity: float64(x.FreeBytes) / gib, Unit: "GiB",
		})
	}
	return r
}

// buildEnvMigrationSection lists the environment migrations that finished in the period. A source
// that did not answer prints nothing rather than a zero.
func buildEnvMigrationSection(b *buildCtx) []Section {
	if !b.snap.available(srcEnvMigrations) {
		return nil
	}
	migs := b.snap.Integrations.EnvMigrations
	sec := section(Tactical, "Environment migrations")
	if len(migs) == 0 {
		sec.Blocks = append(sec.Blocks, para("No environment migration finished in this period."))
		return []Section{sec}
	}
	rows := [][]Cell{}
	rolled := 0
	for _, m := range migs {
		st := StatusNeutral
		switch m.Status {
		case "done":
			st = StatusGood
		case "failed", "rolled_back":
			st = StatusBad
			rolled++
		}
		if len(rows) < 25 {
			rows = append(rows, []Cell{cell(m.Source + " to " + m.Target), pill(m.Status, st), cell(m.Mode), cell(m.StartedBy),
				cell(m.FinishedAt), cell(fmtInt(m.StacksMoved)), cell(fmtInt(m.StacksRolledBack)), cell(fmtBytes(m.BytesCopied))})
		}
	}
	sec.Blocks = append(sec.Blocks,
		para("A migration moves an environment's stacks, containers and data to another host. Each finished one is part of the environment's history."),
		kpis(KPI{Label: "Migrations", Value: fmtInt(len(migs))},
			KPI{Label: "Failed or rolled back", Value: fmtInt(rolled), Target: "0", Status: countStatus(rolled, 0, 2)}),
		table([]Column{{Label: "Migration", Width: 3}, {Label: "Result", Width: 1}, {Label: "Mode", Width: 1}, {Label: "Started by", Width: 1.4},
			{Label: "Finished", Width: 2}, {Label: "Stacks moved", Width: 1}, {Label: "Rolled back", Width: 1}, {Label: "Copied", Width: 1}},
			rows, "", ""))
	return []Section{sec}
}

// buildSecretSourceSection is the external-source half of the secrets report: the inventory of each
// source and the references to sources that are gone. A source that did not answer prints nothing.
func buildSecretSourceSection(b *buildCtx) []Section {
	return append(buildSecretSourceInventory(b), buildDanglingRefSection(b)...)
}

// buildDanglingRefSection lists the references that name a source that was removed or renamed. Each
// is a deploy that fails on its next run, so a non-empty list is flagged rather than only counted.
func buildDanglingRefSection(b *buildCtx) []Section {
	if !b.snap.available(srcSecretRefs) {
		return nil
	}
	refs := b.snap.Integrations.DanglingRefs
	sec := section(Tactical, "References to removed secret sources")
	if len(refs) == 0 {
		sec.Blocks = append(sec.Blocks, para("No stack, container or workflow names an external secret source that was removed or renamed."))
		return []Section{sec}
	}
	reasons := map[string]string{"removed": "source removed", "renamed": "source renamed", "reapprove": "approve again"}
	rows := [][]Cell{}
	for _, r := range refs {
		why := reasons[r.Reason]
		if why == "" {
			why = r.Reason
		}
		rows = append(rows, []Cell{cell(r.Resource), cell(r.ResourceType), cell(r.Ref), cellStatus(why, StatusBad),
			cell(orDash(r.Environment)), cell(orDash(r.RemovedAt))})
	}
	sec.Blocks = append(sec.Blocks,
		para("A resource saved a reference to an external source that no longer answers to that name. Its next deploy fails until the reference is changed or the source is restored. Only names and ids are read, never a value."),
		kpis(KPI{Label: "Dangling references", Value: fmtInt(len(refs)), Target: "0", Status: countStatus(len(refs), 0, 1)}),
		table([]Column{{Label: "Resource", Width: 2}, {Label: "Type", Width: 1}, {Label: "Reference", Width: 3}, {Label: "Why", Width: 1.6},
			{Label: "Environment", Width: 1.4}, {Label: "Source removed", Width: 2}},
			rows, "", ""))
	return []Section{sec}
}

// buildSecretSourceInventory is the external-source table of the secrets report. A source whose
// last test failed or whose plugin is not installed is the one a deploy would fail on, so both are flagged.
func buildSecretSourceInventory(b *buildCtx) []Section {
	if !b.snap.available(srcSecretSources) {
		return nil
	}
	srcs := b.snap.Integrations.SecretSources
	sec := section(Tactical, "External secret sources")
	if len(srcs) == 0 {
		sec.Blocks = append(sec.Blocks, para("No external secret source is configured."))
		return []Section{sec}
	}
	rows := [][]Cell{}
	broken := 0
	for _, s := range srcs {
		avail := pill("installed", StatusGood)
		if !s.Available {
			avail, broken = pill("plugin missing", StatusBad), broken+1
		}
		test := cell(s.LastTest)
		if s.LastTest != "ok" && s.LastTest != "never tested" {
			test = cellStatus(s.LastTest, StatusBad)
			if s.Available {
				broken++
			}
		}
		rows = append(rows, []Cell{cell(s.Source), cell(s.Provider), cell(s.Mode), avail, test,
			cell(fmtInt(s.Copies)), cell(orDash(s.LastSyncedAt)), cell(fmtInt(s.Approvals))})
	}
	sec.Blocks = append(sec.Blocks,
		para("External sources are vault managers McHarbor reads values from. This lists their configuration and what each copied into the vault; no value or login is read."),
		kpis(KPI{Label: "Sources", Value: fmtInt(len(srcs))},
			KPI{Label: "Failing or unserved", Value: fmtInt(broken), Target: "0", Status: countStatus(broken, 0, 1)}),
		table([]Column{{Label: "Source", Width: 2}, {Label: "Provider", Width: 1.4}, {Label: "Mode", Width: 1}, {Label: "Plugin", Width: 1.4},
			{Label: "Last test", Width: 1.6}, {Label: "Copies", Width: 1}, {Label: "Last synced", Width: 2}, {Label: "Approvals", Width: 1}},
			rows, "", ""))
	return []Section{sec}
}
