// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Integration source keys. They are prefixed so they cannot collide with a core
// source or a family's, and each reads a host route that is already gated by the
// feature's own view key, so the collector can never show a caller more than the
// feature's page would.
const (
	srcBuildRuns       = "int_build_runs"
	srcImageSBOM       = "int_image_sbom"
	srcStackWriteback  = "int_stack_writeback"
	srcConfigSyncRuns  = "int_config_sync_runs"
	srcMaintenance     = "int_maintenance"
	srcStatusPages     = "int_status_pages"
	srcStackGitBackups = "int_stack_git_backups"
)

// integrationFanout bounds how many per-item reads one source issues at once.
const integrationFanout = 8

// integrationItemCap bounds how many items (definitions, images, stacks, pages,
// plans) one source follows into a per-item route.
const integrationItemCap = 100

// integrationsData is the snapshot slice the integration sources fill.
type integrationsData struct {
	BuildRuns    []buildRunRow
	ImageSBOMs   []imageSBOMRow
	Writebacks   []stackWritebackRow
	ConfigSyncs  []configSyncRunRow
	Maintenance  []maintenanceRow
	StatusPages  []statusPageUptimeRow
	StackBackups []stackBackupRow
	Availability []availabilityRow
	SLA          []slaRow
	// AvailabilityOmitted counts subjects past the per-environment cap that were not read,
	// AvailabilityPageFailed the environments whose listing failed after its first page, and
	// AvailabilityEnvsOmitted the environments past the environment cap.
	AvailabilityOmitted     int
	AvailabilityPageFailed  int
	AvailabilityEnvsOmitted int

	DebugLeftovers []debugLeftoverRow
	UpdateHistory  []updateHistoryOpRow
	Previews       []previewOpRow
	Promotions     []promotionOpRow

	EnvMigrations []envMigrationRow
	SignIns       []signInRow
	SecretSources []secretSourceRow
	DanglingRefs  []danglingRefRow
	DataRoots     []dataRootRow
}

type buildRunRow struct {
	Definition string
	Status     string
	Trigger    string
	Ref        string
	Commit     string
	Images     []string
	Digest     string
	StartedBy  string
	StartedAt  string
	FinishedAt string
	SBOMID     string
	SBOMStatus string
	SPDXID     string
	SPDXStatus string
	Redeploys  []string
}

// Build SBOM states in the report; the SBOM error text itself stays out, as every
// other run error does.
const (
	buildSBOMGenerated = "generated"
	buildSBOMFailed    = "failed"
	buildSBOMNone      = "none"
)

type buildRedeploy struct {
	Stack  string `json:"stack"`
	Status string `json:"status"`
	Reason string `json:"reason"`
}

// buildSBOMStatus names what happened to a run's SBOM without carrying the error.
func buildSBOMStatus(id, errText string) string {
	switch {
	case id != "":
		return buildSBOMGenerated
	case errText != "":
		return buildSBOMFailed
	default:
		return buildSBOMNone
	}
}

// buildRedeployLines renders each stack outcome; a skip names its stable reason
// key, a failure does not repeat the error text the run log already holds.
func buildRedeployLines(outs []buildRedeploy) []string {
	lines := make([]string, 0, len(outs))
	for _, o := range outs {
		line := o.Stack + ": " + o.Status
		if o.Status == "skipped" && o.Reason != "" {
			line += " (" + o.Reason + ")"
		}
		lines = append(lines, line)
	}
	return lines
}

type imageSBOMRow struct {
	Image       string
	Present     bool
	Format      string
	Scanner     string
	Packages    int
	GeneratedAt string
}

type stackWritebackRow struct {
	Stack       string
	Mode        string
	Branch      string
	At          string
	Commit      string
	PushBranch  string
	PullRequest string
	UpdatedBy   string
}

type configSyncRunRow struct {
	Actor   string
	Result  string
	Created int
	Changed int
	Deleted int
	Applied int
	Skipped int
	Failed  int
	Prune   bool
	At      string
}

type maintenanceRow struct {
	Environment string
	StartedAt   string
	EndedAt     string
	Reason      string
	StartedBy   string
	EndedBy     string
	Source      string
	Drained     int
	Moved       int
	Failed      int
}

type statusPageUptimeRow struct {
	Page      string
	Published bool
	Component string
	State     string
	Uptime    *float64
}

type stackBackupRow struct {
	Plan       string
	Branch     string
	Cron       string
	Enabled    bool
	LastRunAt  string
	LastStatus string
	LastCommit string
	Runs       int
	Failed     int
}

// record notes one source's outcome the way hostAPI.get does, for sources that
// fan out over several routes and so cannot use get.
func (h *hostAPI) record(key, label string, ok bool, note string, started time.Time) {
	h.mu.Lock()
	h.stats = append(h.stats, SourceStatus{
		Key: key, Label: label, OK: ok, Note: note,
		DurationMS: time.Since(started).Milliseconds(),
	})
	h.mu.Unlock()
}

// fanOut runs fn for 0..n-1 with at most integrationFanout in flight, and returns
// when all are done. Results are written by index so no lock is needed.
func fanOut(n int, fn func(i int)) {
	sem := make(chan struct{}, integrationFanout)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			fn(i)
		}(i)
	}
	wg.Wait()
}

// itemOutcome summarises a fan-out: whether the source may be called OK and the note.
func itemOutcome(total, denied, missing int) (bool, string) {
	if total > 0 && denied == total {
		return false, "not permitted for this user"
	}
	if denied+missing > 0 && total > 0 {
		return true, strconv.Itoa(denied+missing) + " of " + strconv.Itoa(total) + " items unavailable"
	}
	return true, ""
}

const (
	noteDenied  = "not permitted for this user"
	noteMissing = "not available on this installation"
)

func integrationJobs(ctx context.Context, api *hostAPI, snap *Snapshot, period Period) map[string]func() {
	d := &snap.Integrations
	jobs := map[string]func(){
		srcBuildRuns:       func() { collectBuildRuns(ctx, api, d, period) },
		srcImageSBOM:       func() { collectImageSBOMs(ctx, api, d) },
		srcStackWriteback:  func() { collectStackWritebacks(ctx, api, d) },
		srcConfigSyncRuns:  func() { collectConfigSyncRuns(ctx, api, d, period) },
		srcMaintenance:     func() { collectMaintenance(ctx, api, d, period) },
		srcStatusPages:     func() { collectStatusPages(ctx, api, d) },
		srcStackGitBackups: func() { collectStackBackups(ctx, api, d, period) },
		srcAvailability:    func() { collectAvailability(ctx, api, d) },
		srcSLA:             func() { collectSLA(ctx, api, d, period) },
	}
	for k, j := range operationsJobs(ctx, api, d, period) {
		jobs[k] = j
	}
	for k, j := range lifecycleJobs(ctx, api, d, period) {
		jobs[k] = j
	}
	return jobs
}

// integrationEnvScoped lists the integration sources whose contents vary by ?env=.
var integrationEnvScoped = map[string]bool{
	srcBuildRuns: true, srcImageSBOM: true, srcStackWriteback: true, srcMaintenance: true,
	srcDebugLeftovers: true, srcUpdateHistory: true, srcAvailability: true, srcSLA: true,
}

// integrationReportSources maps a built-in report type to the integration
// sources it also collects and prints.
var integrationReportSources = map[string][]string{
	TypeChangeDelivery:     {srcBuildRuns, srcEnvMigrations},
	TypeSecretsHygiene:     {srcSecretSources, srcSecretRefs},
	TypeAvailability:       {srcMaintenance, srcStatusPages, srcAvailability, srcSLA},
	TypeUptimeAvailability: {srcSLA},
	TypeBackupRecovery:     {srcStackGitBackups},
	TypeDriftEnforcement:   {srcStackWriteback, srcConfigSyncRuns},
	TypeImageSupplyChain:   {srcImageSBOM},
}

// withIntegrationSources appends a type's integration sources without duplicates.
func withIntegrationSources(key string, sources []string) []string {
	for _, s := range integrationReportSources[key] {
		dup := false
		for _, have := range sources {
			dup = dup || have == s
		}
		if !dup {
			sources = append(sources, s)
		}
	}
	return sources
}

func collectBuildRuns(ctx context.Context, api *hostAPI, d *integrationsData, period Period) {
	started := time.Now()
	const label = "Image build runs"
	var defs []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if ok, note := api.doGet(ctx, "/api/builds", map[string]string{"per_page": "100"}, &defs); !ok {
		api.record(srcBuildRuns, label, false, note, started)
		return
	}
	if len(defs) > integrationItemCap {
		defs = defs[:integrationItemCap]
	}
	type runRow struct {
		Status     string          `json:"status"`
		Trigger    string          `json:"trigger"`
		Ref        string          `json:"ref"`
		CommitSHA  string          `json:"commitSha"`
		ImageRefs  []string        `json:"imageRefs"`
		ImageDig   string          `json:"imageDigest"`
		StartedBy  string          `json:"startedBy"`
		StartedAt  string          `json:"startedAt"`
		FinishedAt string          `json:"finishedAt"`
		CreatedAt  string          `json:"createdAt"`
		SBOMID     string          `json:"sbomId"`
		SBOMError  string          `json:"sbomError"`
		SPDXID     string          `json:"spdxSbomId"`
		SPDXError  string          `json:"spdxSbomError"`
		Redeploys  []buildRedeploy `json:"redeploys"`
	}
	per := make([][]buildRunRow, len(defs))
	notes := make([]string, len(defs))
	fanOut(len(defs), func(i int) {
		var runs []runRow
		ok, note := api.doGet(ctx, "/api/builds/"+url.PathEscape(defs[i].ID)+"/runs", map[string]string{"per_page": "100"}, &runs)
		if !ok {
			notes[i] = note
			return
		}
		runs = inPeriod(runs, period, func(r runRow) string { return r.CreatedAt })
		for _, r := range runs {
			per[i] = append(per[i], buildRunRow{
				Definition: defs[i].Name, Status: r.Status, Trigger: r.Trigger, Ref: r.Ref,
				Commit: shortSHA(r.CommitSHA), Images: r.ImageRefs, Digest: r.ImageDig,
				StartedBy: r.StartedBy, StartedAt: firstNonEmpty(r.StartedAt, r.CreatedAt), FinishedAt: r.FinishedAt,
				SBOMID: r.SBOMID, SBOMStatus: buildSBOMStatus(r.SBOMID, r.SBOMError), SPDXID: r.SPDXID, SPDXStatus: buildSBOMStatus(r.SPDXID, r.SPDXError),
				Redeploys: buildRedeployLines(r.Redeploys),
			})
		}
	})
	denied, missing := countNotes(notes)
	d.BuildRuns = nil
	for _, p := range per {
		d.BuildRuns = append(d.BuildRuns, p...)
	}
	sort.SliceStable(d.BuildRuns, func(a, b int) bool { return d.BuildRuns[a].StartedAt > d.BuildRuns[b].StartedAt })
	ok, note := itemOutcome(len(defs), denied, missing)
	api.record(srcBuildRuns, label, ok, note, started)
}

func collectImageSBOMs(ctx context.Context, api *hostAPI, d *integrationsData) {
	started := time.Now()
	const label = "Image SBOMs"
	var images []imageRow
	if ok, note := api.doGet(ctx, "/api/images", map[string]string{"per_page": "100"}, &images); !ok {
		api.record(srcImageSBOM, label, false, note, started)
		return
	}
	if len(images) > integrationItemCap {
		images = images[:integrationItemCap]
	}
	type sbomImage struct {
		SBOMs []struct {
			Format       string `json:"format"`
			Scanner      string `json:"scanner"`
			PackageCount int    `json:"packageCount"`
			CreatedAt    string `json:"createdAt"`
		} `json:"sboms"`
	}
	rows := make([]imageSBOMRow, len(images))
	notes := make([]string, len(images))
	fanOut(len(images), func(i int) {
		name := images[i].ID
		if len(images[i].RepoTags) > 0 {
			name = images[i].RepoTags[0]
		}
		rows[i] = imageSBOMRow{Image: name}
		var res sbomImage
		ok, note := api.doGet(ctx, "/api/scans/sbom/image", map[string]string{"image": images[i].ID}, &res)
		if !ok {
			notes[i] = note
			return
		}
		// The richest document wins: a CycloneDX and an SPDX of one image should
		// not be counted as two images, and the larger package count is the
		// better coverage statement.
		for _, s := range res.SBOMs {
			if !rows[i].Present || s.PackageCount > rows[i].Packages {
				rows[i].Present, rows[i].Format, rows[i].Scanner = true, s.Format, s.Scanner
				rows[i].Packages, rows[i].GeneratedAt = s.PackageCount, s.CreatedAt
			}
		}
	})
	// An image without an SBOM answers 404 and is a row, not an unavailable item.
	denied, _ := countNotes(notes)
	d.ImageSBOMs = rows
	ok, note := itemOutcome(len(images), denied, 0)
	api.record(srcImageSBOM, label, ok, note, started)
}

func collectStackWritebacks(ctx context.Context, api *hostAPI, d *integrationsData) {
	started := time.Now()
	const label = "Stack Git write-back"
	var stacks []stackRow
	if ok, note := api.doGet(ctx, "/api/stacks", map[string]string{"per_page": "100"}, &stacks); !ok {
		api.record(srcStackWriteback, label, false, note, started)
		return
	}
	if len(stacks) > integrationItemCap {
		stacks = stacks[:integrationItemCap]
	}
	type source struct {
		Branch              string `json:"branch"`
		Writeback           string `json:"writeback"`
		LastWritebackAt     string `json:"lastWritebackAt"`
		LastWritebackCommit string `json:"lastWritebackCommit"`
		LastWritebackBranch string `json:"lastWritebackBranch"`
		LastPullRequestURL  string `json:"lastPullRequestUrl"`
		UpdatedBy           string `json:"updatedBy"`
	}
	rows := make([]*stackWritebackRow, len(stacks))
	notes := make([]string, len(stacks))
	fanOut(len(stacks), func(i int) {
		var s source
		ok, note := api.doGet(ctx, "/api/gitops/stacks/"+url.PathEscape(stacks[i].Name)+"/source", nil, &s)
		if !ok {
			notes[i] = note
			return
		}
		rows[i] = &stackWritebackRow{
			Stack: stacks[i].Name, Mode: s.Writeback, Branch: s.Branch, At: s.LastWritebackAt,
			Commit: shortSHA(s.LastWritebackCommit), PushBranch: s.LastWritebackBranch,
			PullRequest: s.LastPullRequestURL, UpdatedBy: s.UpdatedBy,
		}
	})
	d.Writebacks = nil
	for _, r := range rows {
		if r != nil {
			d.Writebacks = append(d.Writebacks, *r)
		}
	}
	denied := 0
	for _, n := range notes {
		if n == noteDenied {
			denied++
		}
	}
	// A stack with no Git source answers 404 and is simply not linked, so only a
	// refusal of every read makes the source unavailable.
	ok, note := itemOutcome(len(stacks), denied, 0)
	api.record(srcStackWriteback, label, ok, note, started)
}

// collectConfigSyncRuns reads the run history the host records on every apply,
// gated by config_sync.view, so the report no longer needs the audit key.
func collectConfigSyncRuns(ctx context.Context, api *hostAPI, d *integrationsData, period Period) {
	var rows []struct {
		User      string `json:"user"`
		Status    string `json:"status"`
		Created   int    `json:"created"`
		Changed   int    `json:"changed"`
		Deleted   int    `json:"deleted"`
		Skipped   int    `json:"skipped"`
		Failed    int    `json:"failed"`
		Prune     bool   `json:"prune"`
		StartedAt string `json:"startedAt"`
	}
	p := map[string]string{"mode": "apply", "per_page": "500"}
	if !period.Start.IsZero() && !period.PointInTime {
		p["from"] = period.Start.UTC().Format(time.RFC3339)
		p["to"] = period.End.UTC().Format(time.RFC3339)
	}
	if !api.getList(ctx, srcConfigSyncRuns, "Configuration-as-code runs", "/api/config-sync/runs", p, &rows) {
		return
	}
	d.ConfigSyncs = nil
	for _, r := range rows {
		d.ConfigSyncs = append(d.ConfigSyncs, configSyncRunRow{
			Actor: r.User, Result: r.Status, Created: r.Created, Changed: r.Changed, Deleted: r.Deleted,
			Applied: r.Created + r.Changed + r.Deleted, Skipped: r.Skipped, Failed: r.Failed, Prune: r.Prune, At: r.StartedAt,
		})
	}
}

func collectMaintenance(ctx context.Context, api *hostAPI, d *integrationsData, period Period) {
	var rows []struct {
		EnvironmentName string `json:"environmentName"`
		StartedAt       string `json:"startedAt"`
		EndedAt         string `json:"endedAt"`
		Reason          string `json:"reason"`
		StartedBy       string `json:"startedBy"`
		EndedBy         string `json:"endedBy"`
		Source          string `json:"source"`
		Drained         int    `json:"drained"`
		Moved           int    `json:"moved"`
		Failed          int    `json:"failed"`
	}
	if !api.getList(ctx, srcMaintenance, "Maintenance windows", "/api/maintenance/history", map[string]string{"per_page": "500"}, &rows) {
		return
	}
	d.Maintenance = nil
	for _, r := range rows {
		// A window belongs to the period when it overlaps it, not only when it began
		// inside it: a window opened the evening before still took the host down.
		if !period.PointInTime && !period.Start.IsZero() {
			start, end := parseTS(r.StartedAt), parseTS(r.EndedAt)
			if (!start.IsZero() && start.After(period.End)) || (!end.IsZero() && end.Before(period.Start)) {
				continue
			}
		}
		d.Maintenance = append(d.Maintenance, maintenanceRow{
			Environment: r.EnvironmentName, StartedAt: r.StartedAt, EndedAt: r.EndedAt, Reason: r.Reason,
			StartedBy: r.StartedBy, EndedBy: r.EndedBy, Source: r.Source,
			Drained: r.Drained, Moved: r.Moved, Failed: r.Failed,
		})
	}
}

func collectStatusPages(ctx context.Context, api *hostAPI, d *integrationsData) {
	started := time.Now()
	const label = "Status page uptime"
	var pages []struct {
		ID        string `json:"id"`
		Title     string `json:"title"`
		Published bool   `json:"published"`
	}
	if ok, note := api.doGet(ctx, "/api/status-pages", map[string]string{"per_page": "100"}, &pages); !ok {
		api.record(srcStatusPages, label, false, note, started)
		return
	}
	if len(pages) > integrationItemCap {
		pages = pages[:integrationItemCap]
	}
	type preview struct {
		Components []struct {
			Name          string   `json:"name"`
			State         string   `json:"state"`
			UptimePercent *float64 `json:"uptimePercent"`
		} `json:"components"`
	}
	per := make([][]statusPageUptimeRow, len(pages))
	notes := make([]string, len(pages))
	fanOut(len(pages), func(i int) {
		var pv preview
		ok, note := api.doGet(ctx, "/api/status-pages/"+url.PathEscape(pages[i].ID)+"/preview", nil, &pv)
		if !ok {
			notes[i] = note
			return
		}
		for _, c := range pv.Components {
			per[i] = append(per[i], statusPageUptimeRow{
				Page: pages[i].Title, Published: pages[i].Published, Component: c.Name, State: c.State, Uptime: c.UptimePercent,
			})
		}
	})
	d.StatusPages = nil
	for _, p := range per {
		d.StatusPages = append(d.StatusPages, p...)
	}
	denied, missing := countNotes(notes)
	ok, note := itemOutcome(len(pages), denied, missing)
	api.record(srcStatusPages, label, ok, note, started)
}

func collectStackBackups(ctx context.Context, api *hostAPI, d *integrationsData, period Period) {
	started := time.Now()
	const label = "Stack configuration backups"
	var plans []struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		Branch     string `json:"branch"`
		Cron       string `json:"cron"`
		Enabled    bool   `json:"enabled"`
		LastRunAt  string `json:"lastRunAt"`
		LastStatus string `json:"lastStatus"`
		LastCommit string `json:"lastCommit"`
	}
	if ok, note := api.doGet(ctx, "/api/gitops/stack-backups", nil, &plans); !ok {
		api.record(srcStackGitBackups, label, false, note, started)
		return
	}
	if len(plans) > integrationItemCap {
		plans = plans[:integrationItemCap]
	}
	type run struct {
		Status    string `json:"status"`
		StartedAt string `json:"startedAt"`
	}
	rows := make([]stackBackupRow, len(plans))
	notes := make([]string, len(plans))
	fanOut(len(plans), func(i int) {
		p := plans[i]
		rows[i] = stackBackupRow{Plan: p.Name, Branch: p.Branch, Cron: p.Cron, Enabled: p.Enabled,
			LastRunAt: p.LastRunAt, LastStatus: p.LastStatus, LastCommit: shortSHA(p.LastCommit)}
		var runs []run
		ok, note := api.doGet(ctx, "/api/gitops/stack-backups/"+url.PathEscape(p.ID)+"/runs", nil, &runs)
		if !ok {
			notes[i] = note
			return
		}
		runs = inPeriod(runs, period, func(r run) string { return r.StartedAt })
		for _, r := range runs {
			rows[i].Runs++
			if r.Status == "failed" || r.Status == "error" {
				rows[i].Failed++
			}
		}
	})
	d.StackBackups = rows
	denied, missing := countNotes(notes)
	ok, note := itemOutcome(len(plans), denied, missing)
	api.record(srcStackGitBackups, label, ok, note, started)
}

func countNotes(notes []string) (denied, missing int) {
	for _, n := range notes {
		switch n {
		case noteDenied:
			denied++
		case noteMissing:
			missing++
		}
	}
	return denied, missing
}

func shortSHA(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}

// integrationSourceCatalog is the planner's menu entry for each integration source.
func integrationSourceCatalog() []sourceDescriptor {
	return append(append(operationsSourceCatalog(), lifecycleSourceCatalog()...), []sourceDescriptor{
		{srcBuildRuns, "Image builds from Git: each build run inside the period, which definition, how it was triggered, the commit built, the image tags pushed, who started it, how it ended, whether a CycloneDX SBOM and an SPDX document were stored for the image and what happened to each stack redeployed from it", []string{"definition", "status", "trigger", "ref", "commit", "images", "digest", "started_by", "started_at", "finished_at", "sbom_id", "sbom_status", "spdx_id", "spdx_status", "redeploys"}},
		{srcImageSBOM, "Software bill of materials per image: whether an SBOM exists, its format, the scanner that made it and the package count (coverage of the SBOM, not vulnerabilities)", []string{"image", "sbom_present", "format", "scanner", "packages", "generated_at"}},
		{srcStackWriteback, "Stacks linked to a Git repository: write-back mode, branch and the last commit McHarbor pushed back (or pull request it opened)", []string{"stack", "mode", "branch", "last_commit_at", "last_commit", "pushed_branch", "pull_request", "updated_by"}},
		{srcConfigSyncRuns, "Configuration-as-code applies inside the period: who applied a bundle and how many resources were applied, skipped or failed", []string{"actor", "result", "created", "changed", "deleted", "applied", "skipped", "failed", "prune", "at"}},
		{srcMaintenance, "Maintenance windows inside the period: when an environment was held in maintenance, why, who started and ended it and what the drain moved or failed to move", []string{"environment", "started_at", "ended_at", "duration_minutes", "reason", "started_by", "ended_by", "source", "drained", "moved", "failed"}},
		{srcStatusPages, "Status pages: each published component's current state and its uptime over the page's own window", []string{"page", "published", "component", "state", "uptime_percent"}},
		{srcStackGitBackups, "Stack configuration backups to Git: per plan, the schedule, last run and commit, and runs and failures inside the period", []string{"plan", "branch", "schedule", "enabled", "last_run_at", "last_status", "last_commit", "runs", "failed"}},
		{srcAvailability, "Availability history: per container, environment or plugin subject (such as a pod), its current state and the share of time it was up over the last 24 hours, 7 days and 30 days, from recorded state changes", []string{"environment", "subject_type", "subject", "group", "status", "since", "uptime_24h", "uptime_7d", "uptime_30d"}},
		slaSourceCatalog(),
	}...)
}

// projectIntegration projects one integration source as an explicit allowlist of
// fields, or returns nil when key is not one of them.
func projectIntegration(snap *Snapshot, key string, cap int) any {
	d := snap.Integrations
	out := []map[string]any{}
	add := func(m map[string]any) bool {
		if len(out) >= cap {
			return false
		}
		out = append(out, m)
		return true
	}
	switch key {
	case srcBuildRuns:
		for _, r := range d.BuildRuns {
			if !add(map[string]any{
				"definition": r.Definition, "status": r.Status, "trigger": r.Trigger, "ref": r.Ref,
				"commit": r.Commit, "images": r.Images, "digest": r.Digest,
				"started_by": r.StartedBy, "started_at": r.StartedAt, "finished_at": r.FinishedAt,
				"sbom_id": r.SBOMID, "sbom_status": r.SBOMStatus, "spdx_id": r.SPDXID, "spdx_status": r.SPDXStatus, "redeploys": r.Redeploys,
			}) {
				break
			}
		}
	case srcImageSBOM:
		for _, r := range d.ImageSBOMs {
			if !add(map[string]any{
				"image": r.Image, "sbom_present": r.Present, "format": r.Format, "scanner": r.Scanner,
				"packages": r.Packages, "generated_at": r.GeneratedAt,
			}) {
				break
			}
		}
	case srcStackWriteback:
		for _, r := range d.Writebacks {
			if !add(map[string]any{
				"stack": r.Stack, "mode": r.Mode, "branch": r.Branch, "last_commit_at": r.At,
				"last_commit": r.Commit, "pushed_branch": r.PushBranch, "pull_request": r.PullRequest, "updated_by": r.UpdatedBy,
			}) {
				break
			}
		}
	case srcConfigSyncRuns:
		for _, r := range d.ConfigSyncs {
			if !add(map[string]any{
				"actor": r.Actor, "result": r.Result, "created": r.Created, "changed": r.Changed, "deleted": r.Deleted,
				"applied": r.Applied, "skipped": r.Skipped, "failed": r.Failed, "prune": r.Prune, "at": r.At,
			}) {
				break
			}
		}
	case srcMaintenance:
		for _, r := range d.Maintenance {
			var dur any
			if s, e := parseTS(r.StartedAt), parseTS(r.EndedAt); !s.IsZero() && !e.IsZero() {
				dur = int(e.Sub(s).Minutes())
			}
			if !add(map[string]any{
				"environment": r.Environment, "started_at": r.StartedAt, "ended_at": r.EndedAt, "duration_minutes": dur,
				"reason": r.Reason, "started_by": r.StartedBy, "ended_by": r.EndedBy, "source": r.Source,
				"drained": r.Drained, "moved": r.Moved, "failed": r.Failed,
			}) {
				break
			}
		}
	case srcAvailability:
		projectAvailability(&d, add)
	case srcSLA:
		projectSLA(&d, add)
	case srcStatusPages:
		for _, r := range d.StatusPages {
			if !add(map[string]any{
				"page": r.Page, "published": r.Published, "component": r.Component, "state": r.State, "uptime_percent": r.Uptime,
			}) {
				break
			}
		}
	case srcStackGitBackups:
		for _, r := range d.StackBackups {
			if !add(map[string]any{
				"plan": r.Plan, "branch": r.Branch, "schedule": r.Cron, "enabled": r.Enabled,
				"last_run_at": r.LastRunAt, "last_status": r.LastStatus, "last_commit": r.LastCommit,
				"runs": r.Runs, "failed": r.Failed,
			}) {
				break
			}
		}
	default:
		if v := projectLifecycle(&d, key, cap); v != nil {
			return v
		}
		return projectOperations(&d, key, cap)
	}
	return out
}

// integrationExtras are the sections each report type gains from the integration
// sources. A source that did not answer prints nothing rather than a zero.
var integrationExtras = map[string]func(*buildCtx) []Section{
	TypeChangeDelivery:     buildChangeIntegrations,
	TypeSecretsHygiene:     buildSecretSourceSection,
	TypeAvailability:       buildAvailabilityIntegrations,
	TypeUptimeAvailability: buildSLASection,
	TypeBackupRecovery:     buildBackupIntegrations,
	TypeDriftEnforcement:   buildDriftIntegrations,
	TypeImageSupplyChain:   buildSupplyChainIntegrations,
}

// withIntegrationSections wraps a builder so the integration sections follow
// its own, leaving the builder itself untouched.
func withIntegrationSections(base sectionBuilder, extra func(*buildCtx) []Section) sectionBuilder {
	return func(b *buildCtx) []Section {
		return append(base(b), extra(b)...)
	}
}

func buildChangeIntegrations(b *buildCtx) []Section {
	return append(buildBuildRunSection(b), buildEnvMigrationSection(b)...)
}

func buildBuildRunSection(b *buildCtx) []Section {
	if !b.snap.available(srcBuildRuns) {
		return nil
	}
	runs := b.snap.Integrations.BuildRuns
	sec := section(Tactical, "Image builds")
	if len(runs) == 0 {
		sec.Blocks = append(sec.Blocks, para("No image build ran in this period."))
		return []Section{sec}
	}
	failed := 0
	rows := [][]Cell{}
	for _, r := range runs {
		st := StatusNeutral
		switch r.Status {
		case "succeeded", "success", "completed":
			st = StatusGood
		case "failed", "error":
			st, failed = StatusBad, failed+1
		}
		if len(rows) < 25 {
			rows = append(rows, []Cell{cell(r.Definition), pill(r.Status, st), cell(r.Trigger), mono(r.Commit),
				cell(strings.Join(r.Images, ", ")), cell(r.StartedBy), cell(r.StartedAt)})
		}
	}
	sec.Blocks = append(sec.Blocks,
		para("Builds are the changes that produce a new image. Each run names the commit it built and the tags it pushed."),
		kpis(KPI{Label: "Builds", Value: fmtInt(len(runs))},
			KPI{Label: "Failed", Value: fmtInt(failed), Target: "0", Status: countStatus(failed, 0, 2)}),
		table([]Column{{Label: "Definition", Width: 2}, {Label: "Result", Width: 1}, {Label: "Trigger", Width: 1},
			{Label: "Commit", Width: 1.2, Mono: true}, {Label: "Images", Width: 3}, {Label: "Started by", Width: 1.4}, {Label: "Started", Width: 2}},
			rows, "", ""))
	return []Section{sec}
}

func buildAvailabilityIntegrations(b *buildCtx) []Section {
	out := buildSLASection(b)
	d := b.snap.Integrations
	if b.snap.available(srcMaintenance) {
		sec := section(Tactical, "Maintenance windows")
		if len(d.Maintenance) == 0 {
			sec.Blocks = append(sec.Blocks, para("No environment was held in maintenance in this period."))
		} else {
			rows := [][]Cell{}
			minutes, failed := 0, 0
			for _, r := range d.Maintenance {
				dur := "open"
				if s, e := parseTS(r.StartedAt), parseTS(r.EndedAt); !s.IsZero() && !e.IsZero() {
					m := int(e.Sub(s).Minutes())
					minutes += m
					dur = fmtDuration(float64(m))
				}
				failed += r.Failed
				if len(rows) < 25 {
					rows = append(rows, []Cell{cell(r.Environment), cell(r.StartedAt), cell(dur), cell(r.Source), cell(r.Reason),
						cell(fmtInt(r.Moved)), cellStatus(fmtInt(r.Failed), countStatus(r.Failed, 0, 1))})
				}
			}
			sec.Blocks = append(sec.Blocks,
				para("Planned maintenance is time an environment was deliberately unavailable. It explains downtime that is not an incident."),
				kpis(KPI{Label: "Windows", Value: fmtInt(len(d.Maintenance))},
					KPI{Label: "Time in maintenance", Value: fmtDuration(float64(minutes))},
					KPI{Label: "Drain failures", Value: fmtInt(failed), Target: "0", Status: countStatus(failed, 0, 1)}),
				table([]Column{{Label: "Environment", Width: 2}, {Label: "Started", Width: 2}, {Label: "Duration", Width: 1},
					{Label: "Source", Width: 1}, {Label: "Reason", Width: 3}, {Label: "Moved", Width: 1, Align: "right"}, {Label: "Failed", Width: 1, Align: "right"}},
					rows, "", ""))
		}
		out = append(out, sec)
	}
	if b.snap.available(srcStatusPages) && len(d.StatusPages) > 0 {
		sec := section(Tactical, "Status page uptime")
		rows := [][]Cell{}
		for _, r := range d.StatusPages {
			up := "no data"
			st := StatusNeutral
			if r.Uptime != nil {
				up = fmtPercent(*r.Uptime)
				st = thresholdStatus(*r.Uptime, 99.5, 98)
			}
			rows = append(rows, []Cell{cell(r.Page), cell(r.Component), cell(r.State), cellStatus(up, st)})
		}
		sec.Blocks = append(sec.Blocks,
			para("What the published status pages show for each component, over each page's own window."),
			table([]Column{{Label: "Page", Width: 2}, {Label: "Component", Width: 2}, {Label: "State", Width: 1}, {Label: "Uptime", Width: 1, Align: "right"}}, rows, "", ""))
		out = append(out, sec)
	}
	return append(out, buildAvailabilityHistory(b)...)
}

func buildBackupIntegrations(b *buildCtx) []Section {
	if !b.snap.available(srcStackGitBackups) {
		return nil
	}
	plans := b.snap.Integrations.StackBackups
	sec := section(Tactical, "Stack configuration backups to Git")
	if len(plans) == 0 {
		sec.Blocks = append(sec.Blocks, callout(StatusWarn, "No stack backup plan",
			"No plan backs the stacks' configuration up to a Git repository."))
		return []Section{sec}
	}
	rows := [][]Cell{}
	for _, p := range plans {
		st := StatusNeutral
		if p.LastStatus == "failed" || p.LastStatus == "error" {
			st = StatusBad
		}
		on := "disabled"
		if p.Enabled {
			on = "enabled"
		}
		rows = append(rows, []Cell{cell(p.Plan), cell(p.Branch), cell(on), cell(p.Cron), cellStatus(p.LastStatus, st),
			mono(p.LastCommit), cell(fmtInt(p.Runs)), cellStatus(fmtInt(p.Failed), countStatus(p.Failed, 0, 1))})
	}
	sec.Blocks = append(sec.Blocks,
		para("Stack definitions are exported to a Git repository on a schedule, so a lost instance can be rebuilt from the repository."),
		table([]Column{{Label: "Plan", Width: 2}, {Label: "Branch", Width: 1}, {Label: "State", Width: 1}, {Label: "Schedule", Width: 1.4},
			{Label: "Last result", Width: 1}, {Label: "Last commit", Width: 1.2, Mono: true}, {Label: "Runs", Width: 1, Align: "right"}, {Label: "Failed", Width: 1, Align: "right"}},
			rows, "", ""))
	return []Section{sec}
}

func buildDriftIntegrations(b *buildCtx) []Section {
	var out []Section
	d := b.snap.Integrations
	if b.snap.available(srcStackWriteback) {
		sec := section(Tactical, "Git write-back")
		if len(d.Writebacks) == 0 {
			sec.Blocks = append(sec.Blocks, para("No stack is linked to a Git repository."))
		} else {
			rows := [][]Cell{}
			for _, r := range d.Writebacks {
				rows = append(rows, []Cell{cell(r.Stack), cell(r.Mode), cell(r.Branch), cell(r.At), mono(r.Commit), cell(r.UpdatedBy)})
			}
			sec.Blocks = append(sec.Blocks,
				para("Where an edit in McHarbor is committed back to the stack's repository, the repository stays the record of the desired state."),
				table([]Column{{Label: "Stack", Width: 2}, {Label: "Mode", Width: 1}, {Label: "Branch", Width: 1.4},
					{Label: "Last write-back", Width: 2}, {Label: "Commit", Width: 1.2, Mono: true}, {Label: "By", Width: 1.4}}, rows, "", ""))
		}
		out = append(out, sec)
	}
	if b.snap.available(srcConfigSyncRuns) {
		sec := section(Tactical, "Configuration-as-code runs")
		if len(d.ConfigSyncs) == 0 {
			sec.Blocks = append(sec.Blocks, para("No configuration bundle was applied in this period."))
		} else {
			rows := [][]Cell{}
			failed := 0
			for _, r := range d.ConfigSyncs {
				failed += r.Failed
				rows = append(rows, []Cell{cell(r.At), cell(r.Actor), cell(fmtInt(r.Applied)), cell(fmtInt(r.Skipped)),
					cellStatus(fmtInt(r.Failed), countStatus(r.Failed, 0, 1))})
			}
			sec.Blocks = append(sec.Blocks,
				kpis(KPI{Label: "Applies", Value: fmtInt(len(d.ConfigSyncs))},
					KPI{Label: "Failed resources", Value: fmtInt(failed), Target: "0", Status: countStatus(failed, 0, 1)}),
				table([]Column{{Label: "When", Width: 2}, {Label: "By", Width: 1.4}, {Label: "Applied", Width: 1, Align: "right"},
					{Label: "Skipped", Width: 1, Align: "right"}, {Label: "Failed", Width: 1, Align: "right"}}, rows, "", ""))
		}
		out = append(out, sec)
	}
	return out
}

func buildSupplyChainIntegrations(b *buildCtx) []Section {
	if !b.snap.available(srcImageSBOM) {
		return nil
	}
	imgs := b.snap.Integrations.ImageSBOMs
	if len(imgs) == 0 {
		return nil
	}
	with, pkgs := 0, 0
	rows := [][]Cell{}
	for _, r := range imgs {
		if r.Present {
			with++
			pkgs += r.Packages
		}
		if len(rows) < 25 {
			has := "none"
			st := StatusWarn
			if r.Present {
				has, st = r.Format, StatusGood
			}
			rows = append(rows, []Cell{cell(r.Image), cellStatus(has, st), cell(r.Scanner), cell(fmtInt(r.Packages))})
		}
	}
	sec := section(Tactical, "Software bill of materials")
	sec.Blocks = append(sec.Blocks,
		kpis(KPI{Label: "Images with an SBOM", Value: fmtInt(with) + " of " + fmtInt(len(imgs)),
			Status: thresholdStatus(pct(with, len(imgs)), 95, 60)},
			KPI{Label: "Packages recorded", Value: fmtInt(pkgs)}),
		table([]Column{{Label: "Image", Width: 3}, {Label: "SBOM", Width: 1}, {Label: "Scanner", Width: 1.4}, {Label: "Packages", Width: 1, Align: "right"}}, rows, "", ""))
	return []Section{sec}
}
