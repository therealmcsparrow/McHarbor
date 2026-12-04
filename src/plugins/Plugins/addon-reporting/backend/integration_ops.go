// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// Operations source keys: lifecycle history of host features (debug shell,
// container updates, PR previews, GitOps promotions). Like the integration
// sources, each reads a route already gated by the feature's own view key.
const (
	srcDebugLeftovers = "int_debug_leftovers"
	srcUpdateHistory  = "int_update_history"
	srcPreviews       = "int_previews"
	srcPromotions     = "int_promotions"
)

const (
	facetPlatformUpdatePosture = "update-posture"
	facetPlatformSBOM          = "sbom"
)

type debugLeftoverRow struct {
	Environment string
	Container   string
	InstalledBy string
	InstalledAt string
	ExpiresAt   string
	Digest      string
	LastError   string
}

type updateHistoryOpRow struct {
	Policy      string
	Container   string
	Environment string
	OldImage    string
	NewImage    string
	Status      string
	Reason      string
	Trigger     string
	ExecutedAt  string
}

type previewOpRow struct {
	PRNumber   string
	PipelineID string
	Status     string
	TornDownBy string
	OpenedAt   string
	ClosedAt   string
	URL        string
}

type promotionOpRow struct {
	PipelineID    string
	StageID       string
	CommitSHA     string
	Status        string
	TriggerKind   string
	TriggeredBy   string
	EnvironmentID string
	StackName     string
	LastError     string
	StartedAt     string
	FinishedAt    string
}

// operationsJobs are merged into integrationJobs.
func operationsJobs(ctx context.Context, api *hostAPI, d *integrationsData, period Period) map[string]func() {
	return map[string]func(){
		srcDebugLeftovers: func() { collectDebugLeftovers(ctx, api, d) },
		srcUpdateHistory:  func() { collectUpdateHistory(ctx, api, d, period) },
		srcPreviews:       func() { collectPreviews(ctx, api, d, period) },
		srcPromotions:     func() { collectPromotions(ctx, api, d, period) },
	}
}

// operationsEnvScoped lists the operations sources whose contents vary by ?env=.
var operationsEnvScoped = map[string]bool{srcDebugLeftovers: true, srcUpdateHistory: true}

func operationsSourceCatalog() []sourceDescriptor {
	return []sourceDescriptor{
		{srcDebugLeftovers, "Debug shells left behind in containers: a busybox still installed after its session should have been removed, in which environment and container, who installed it, when, its digest and the cleanup error", []string{"environment", "container", "installed_by", "installed_at", "expires_at", "digest", "last_error"}},
		{srcUpdateHistory, "Container update history inside the period: each applied, held-back (skipped by a cooldown or scan gate), failed or rolled-back update, with the reason, the images and what triggered it", []string{"policy", "container", "environment", "old_image", "new_image", "status", "reason", "trigger", "executed_at"}},
		{srcPreviews, "Pull-request preview environments: status, how long each lived, whether it was reaped or closed cleanly, and whether the quota refused it", []string{"pr_number", "pipeline_id", "status", "torn_down_by", "opened_at", "closed_at", "lifetime_hours", "url"}},
		{srcPromotions, "GitOps promotions: which commit went to which stage and stack, who triggered it, and whether the deploy succeeded - with the recorded reason when it did not", []string{"pipeline_id", "stage_id", "commit_sha", "status", "trigger_kind", "triggered_by", "environment_id", "stack_name", "last_error", "started_at", "finished_at"}},
	}
}

// projectOperations projects one operations source, or returns nil when key is not one.
func projectOperations(d *integrationsData, key string, cap int) any {
	out := []map[string]any{}
	add := func(m map[string]any) bool {
		if len(out) >= cap {
			return false
		}
		out = append(out, m)
		return true
	}
	switch key {
	case srcDebugLeftovers:
		for _, r := range d.DebugLeftovers {
			if !add(map[string]any{
				"environment": r.Environment, "container": r.Container, "installed_by": r.InstalledBy,
				"installed_at": r.InstalledAt, "expires_at": r.ExpiresAt, "digest": r.Digest, "last_error": r.LastError,
			}) {
				break
			}
		}
	case srcUpdateHistory:
		for _, r := range d.UpdateHistory {
			if !add(map[string]any{
				"policy": r.Policy, "container": r.Container, "environment": r.Environment,
				"old_image": r.OldImage, "new_image": r.NewImage, "status": r.Status, "reason": r.Reason,
				"trigger": r.Trigger, "executed_at": r.ExecutedAt,
			}) {
				break
			}
		}
	case srcPreviews:
		for _, r := range d.Previews {
			var life any
			if o, c := parseTS(r.OpenedAt), parseTS(r.ClosedAt); !o.IsZero() && !c.IsZero() && !c.Before(o) {
				life = float64(int(c.Sub(o).Hours()*10+0.5)) / 10
			}
			if !add(map[string]any{
				"pr_number": r.PRNumber, "pipeline_id": r.PipelineID, "status": r.Status, "torn_down_by": r.TornDownBy,
				"opened_at": r.OpenedAt, "closed_at": r.ClosedAt, "lifetime_hours": life, "url": r.URL,
			}) {
				break
			}
		}
	case srcPromotions:
		for _, r := range d.Promotions {
			if !add(map[string]any{
				"pipeline_id": r.PipelineID, "stage_id": r.StageID, "commit_sha": r.CommitSHA, "status": r.Status,
				"trigger_kind": r.TriggerKind, "triggered_by": r.TriggeredBy, "environment_id": r.EnvironmentID,
				"stack_name": r.StackName, "last_error": r.LastError, "started_at": r.StartedAt, "finished_at": r.FinishedAt,
			}) {
				break
			}
		}
	default:
		return nil
	}
	return out
}

// collectDebugLeftovers reads the fleet-wide leftovers route, gated containers.view.
// Environment names are resolved best-effort and fall back to the id.
func collectDebugLeftovers(ctx context.Context, api *hostAPI, d *integrationsData) {
	started := time.Now()
	const label = "Debug shell leftovers"
	var res struct {
		Sessions []struct {
			EnvironmentID string `json:"environmentId"`
			ContainerID   string `json:"containerId"`
			ContainerName string `json:"containerName"`
			UserID        string `json:"userId"`
			APIKeyID      string `json:"apiKeyId"`
			BusyboxDigest string `json:"busyboxDigest"`
			ExpiresAt     string `json:"expiresAt"`
			CreatedAt     string `json:"createdAt"`
			LastError     string `json:"lastError"`
		} `json:"sessions"`
	}
	if ok, note := api.doGet(ctx, "/api/containers/debug-shell/leftovers", nil, &res); !ok {
		api.record(srcDebugLeftovers, label, false, note, started)
		return
	}
	names := map[string]string{}
	var envs []envRow
	if ok, _ := api.doGet(ctx, "/api/environments", map[string]string{"per_page": "100"}, &envs); ok {
		for _, e := range envs {
			names[e.ID] = e.Name
		}
	}
	d.DebugLeftovers = nil
	for _, s := range res.Sessions {
		d.DebugLeftovers = append(d.DebugLeftovers, debugLeftoverRow{
			Environment: firstNonEmpty(names[s.EnvironmentID], s.EnvironmentID),
			Container:   firstNonEmpty(s.ContainerName, s.ContainerID),
			InstalledBy: firstNonEmpty(s.UserID, s.APIKeyID),
			InstalledAt: s.CreatedAt, ExpiresAt: s.ExpiresAt, Digest: s.BusyboxDigest, LastError: s.LastError,
		})
	}
	sort.SliceStable(d.DebugLeftovers, func(a, b int) bool { return d.DebugLeftovers[a].InstalledAt > d.DebugLeftovers[b].InstalledAt })
	api.record(srcDebugLeftovers, label, true, "", started)
}

// collectUpdateHistory reads each update policy's history; there is no fleet-wide
// route, and every row stays behind updates.view.
func collectUpdateHistory(ctx context.Context, api *hostAPI, d *integrationsData, period Period) {
	started := time.Now()
	const label = "Container update history"
	var policies []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if ok, note := api.doGet(ctx, "/api/updates", map[string]string{"per_page": "100"}, &policies); !ok {
		api.record(srcUpdateHistory, label, false, note, started)
		return
	}
	if len(policies) > integrationItemCap {
		policies = policies[:integrationItemCap]
	}
	type histRow struct {
		Container  string `json:"container"`
		OldImage   string `json:"oldImage"`
		NewImage   string `json:"newImage"`
		Status     string `json:"status"`
		ExecutedAt string `json:"executedAt"`
		Detail     *struct {
			EnvironmentID   string `json:"env"`
			EnvironmentName string `json:"envName"`
			Reason          string `json:"reason"`
			Trigger         string `json:"trigger"`
		} `json:"detail"`
	}
	per := make([][]updateHistoryOpRow, len(policies))
	notes := make([]string, len(policies))
	fanOut(len(policies), func(i int) {
		var rows []histRow
		ok, note := api.doGet(ctx, "/api/updates/"+url.PathEscape(policies[i].ID)+"/history", map[string]string{"per_page": "100"}, &rows)
		if !ok {
			notes[i] = note
			return
		}
		rows = inPeriod(rows, period, func(r histRow) string { return r.ExecutedAt })
		for _, r := range rows {
			row := updateHistoryOpRow{
				Policy: policies[i].Name, Container: r.Container, OldImage: r.OldImage, NewImage: r.NewImage,
				Status: r.Status, ExecutedAt: r.ExecutedAt,
			}
			if r.Detail != nil {
				row.Environment = firstNonEmpty(r.Detail.EnvironmentName, r.Detail.EnvironmentID)
				row.Reason, row.Trigger = r.Detail.Reason, r.Detail.Trigger
			}
			per[i] = append(per[i], row)
		}
	})
	denied, missing := countNotes(notes)
	d.UpdateHistory = nil
	for _, p := range per {
		d.UpdateHistory = append(d.UpdateHistory, p...)
	}
	sort.SliceStable(d.UpdateHistory, func(a, b int) bool { return d.UpdateHistory[a].ExecutedAt > d.UpdateHistory[b].ExecutedAt })
	ok, note := itemOutcome(len(policies), denied, missing)
	api.record(srcUpdateHistory, label, ok, note, started)
}

// collectPreviews reads every pull-request preview and keeps the ones alive at any
// point in the period, so a preview opened before it and closed inside still counts.
func collectPreviews(ctx context.Context, api *hostAPI, d *integrationsData, period Period) {
	var rows []struct {
		PRNumber   string `json:"prNumber"`
		PipelineID string `json:"pipelineId"`
		Status     string `json:"status"`
		TornDownBy string `json:"tornDownBy"`
		OpenedAt   string `json:"openedAt"`
		ClosedAt   string `json:"closedAt"`
		URL        string `json:"url"`
	}
	if !api.get(ctx, srcPreviews, "Pull-request previews", "/api/gitops/previews", nil, &rows) {
		return
	}
	d.Previews = nil
	for _, r := range rows {
		if !period.Start.IsZero() && !period.PointInTime {
			o, c := parseTS(r.OpenedAt), parseTS(r.ClosedAt)
			if (!o.IsZero() && o.After(period.End)) || (!c.IsZero() && c.Before(period.Start)) {
				continue
			}
		}
		d.Previews = append(d.Previews, previewOpRow{
			PRNumber: r.PRNumber, PipelineID: r.PipelineID, Status: r.Status, TornDownBy: r.TornDownBy,
			OpenedAt: r.OpenedAt, ClosedAt: r.ClosedAt, URL: r.URL,
		})
	}
	sort.SliceStable(d.Previews, func(a, b int) bool { return d.Previews[a].OpenedAt > d.Previews[b].OpenedAt })
}

// collectPromotions reads each pipeline's promotions; both routes are gitops.view.
func collectPromotions(ctx context.Context, api *hostAPI, d *integrationsData, period Period) {
	started := time.Now()
	const label = "GitOps promotions"
	var pipelines []struct {
		ID string `json:"id"`
	}
	if ok, note := api.doGet(ctx, "/api/gitops/pipelines", nil, &pipelines); !ok {
		api.record(srcPromotions, label, false, note, started)
		return
	}
	if len(pipelines) > integrationItemCap {
		pipelines = pipelines[:integrationItemCap]
	}
	type promoRow struct {
		StageID       string `json:"stageId"`
		CommitSHA     string `json:"commitSha"`
		Status        string `json:"status"`
		TriggerKind   string `json:"triggerKind"`
		TriggeredBy   string `json:"triggeredBy"`
		EnvironmentID string `json:"environmentId"`
		StackName     string `json:"stackName"`
		LastError     string `json:"lastError"`
		StartedAt     string `json:"startedAt"`
		FinishedAt    string `json:"finishedAt"`
		CreatedAt     string `json:"createdAt"`
	}
	per := make([][]promotionOpRow, len(pipelines))
	notes := make([]string, len(pipelines))
	fanOut(len(pipelines), func(i int) {
		var rows []promoRow
		ok, note := api.doGet(ctx, "/api/gitops/pipelines/"+url.PathEscape(pipelines[i].ID)+"/promotions", map[string]string{"per_page": "1000"}, &rows)
		if !ok {
			notes[i] = note
			return
		}
		rows = inPeriod(rows, period, func(r promoRow) string { return r.CreatedAt })
		for _, r := range rows {
			per[i] = append(per[i], promotionOpRow{
				PipelineID: pipelines[i].ID, StageID: r.StageID, CommitSHA: shortSHA(r.CommitSHA), Status: r.Status,
				TriggerKind: r.TriggerKind, TriggeredBy: r.TriggeredBy, EnvironmentID: r.EnvironmentID,
				StackName: r.StackName, LastError: r.LastError,
				StartedAt: firstNonEmpty(r.StartedAt, r.CreatedAt), FinishedAt: r.FinishedAt,
			})
		}
	})
	denied, missing := countNotes(notes)
	d.Promotions = nil
	for _, p := range per {
		d.Promotions = append(d.Promotions, p...)
	}
	sort.SliceStable(d.Promotions, func(a, b int) bool { return d.Promotions[a].StartedAt > d.Promotions[b].StartedAt })
	ok, note := itemOutcome(len(pipelines), denied, missing)
	api.record(srcPromotions, label, ok, note, started)
}

// collectGitops fills the pipeline list and each pipeline's promotion history;
// the host mounts promotions only under a pipeline, so there is no flat list to read.
func collectGitops(ctx context.Context, api *hostAPI, snap *Snapshot, period Period) {
	started := time.Now()
	const label = "GitOps pipelines"
	var pipelines []pipelineRow
	if ok, note := api.doGet(ctx, "/api/gitops/pipelines", map[string]string{"per_page": "100"}, &pipelines); !ok {
		api.record(srcGitops, label, false, note, started)
		return
	}
	snap.Pipelines = pipelines
	if len(pipelines) > integrationItemCap {
		pipelines = pipelines[:integrationItemCap]
	}
	type promoRow struct {
		ID            string `json:"id"`
		FromStageID   string `json:"fromStageId"`
		EnvironmentID string `json:"environmentId"`
		Status        string `json:"status"`
		TriggeredBy   string `json:"triggeredBy"`
		CreatedAt     string `json:"createdAt"`
		FinishedAt    string `json:"finishedAt"`
	}
	per := make([][]promotionRow, len(pipelines))
	notes := make([]string, len(pipelines))
	fanOut(len(pipelines), func(i int) {
		var rows []promoRow
		ok, note := api.doGet(ctx, "/api/gitops/pipelines/"+url.PathEscape(pipelines[i].ID)+"/promotions", map[string]string{"per_page": "1000"}, &rows)
		if !ok {
			notes[i] = note
			return
		}
		rows = inPeriod(rows, period, func(r promoRow) string { return r.CreatedAt })
		for _, r := range rows {
			per[i] = append(per[i], promotionRow{
				ID: r.ID, PipelineID: pipelines[i].ID, FromEnv: r.FromStageID, ToEnv: r.EnvironmentID,
				Status: r.Status, RequestedBy: r.TriggeredBy, CreatedAt: r.CreatedAt, CompletedAt: r.FinishedAt,
			})
		}
	})
	denied, missing := countNotes(notes)
	snap.Promotions = nil
	for _, p := range per {
		snap.Promotions = append(snap.Promotions, p...)
	}
	ok, note := itemOutcome(len(pipelines), denied, missing)
	api.record(srcGitops, label, ok, note, started)
}

// updatePostureProtection summarises container updates per environment as one
// protection line each. An environment is "protected" when updates were applied
// in the period and none failed or rolled back; held-back updates are a gate
// working and are counted in the note, not held against it.
func updatePostureProtection(d *integrationsData) plugin.ReportFacetResult {
	type tally struct{ applied, held, failed, rolledBack int }
	by := map[string]*tally{}
	last := map[string]time.Time{}
	for _, r := range d.UpdateHistory {
		env := firstNonEmpty(r.Environment, "all environments")
		t := by[env]
		if t == nil {
			t = &tally{}
			by[env] = t
		}
		switch strings.ToLower(r.Status) {
		case "success":
			t.applied++
			if at := parseTS(r.ExecutedAt); at.After(last[env]) {
				last[env] = at
			}
		case "skipped":
			t.held++
		case "failure":
			t.failed++
		case "rolled_back":
			t.rolledBack++
		}
	}
	envs := make([]string, 0, len(by))
	for e := range by {
		envs = append(envs, e)
	}
	sort.Strings(envs)
	var r plugin.ReportFacetResult
	for _, e := range envs {
		t := by[e]
		r.Protection = append(r.Protection, plugin.ReportProtectionRow{
			FacetIdentity: integrationIdentity(facetPlatformUpdatePosture, "container updates", e, e),
			Protected:     t.applied > 0 && t.failed == 0 && t.rolledBack == 0,
			Method:        "update-policy", LastGood: last[e],
			Note: strconv.Itoa(t.applied) + " applied, " + strconv.Itoa(t.held) + " held back, " +
				strconv.Itoa(t.failed) + " failed, " + strconv.Itoa(t.rolledBack) + " rolled back",
		})
	}
	return r
}

// sbomInventory lists each image that has an SBOM as an inventory row carrying
// its package count; an image without one is left out, not shown as zero.
func sbomInventory(d *integrationsData) plugin.ReportFacetResult {
	var r plugin.ReportFacetResult
	for _, s := range d.ImageSBOMs {
		if !s.Present {
			continue
		}
		r.Inventory = append(r.Inventory, plugin.ReportInventoryRow{
			FacetIdentity: integrationIdentity(facetPlatformSBOM, "image", s.Image, ""),
			Image:         s.Image, Packages: s.Packages,
			Detail: strings.TrimSpace(s.Format + " " + s.Scanner),
		})
	}
	return r
}
