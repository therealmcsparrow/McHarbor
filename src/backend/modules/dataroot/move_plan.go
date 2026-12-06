// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/contracts/backup"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
)

// planTimeout bounds the agent's plan op: it walks every ticked folder and writes a 256 MiB
// probe, which a large tree on a slow disk cannot finish inside the 30 s default.
const planTimeout = 15 * time.Minute

// Reasons a workload is listed but not movable, as named in core/contracts/dataroot. A participant
// reports ReasonNamedVolume for a named volume, which the plan lists as staying in Docker.
const (
	ReasonComposeProject  = dr.ReasonComposeProject
	ReasonNamedVolume     = dr.ReasonNamedVolume
	ReasonBindsRoot       = dr.ReasonBindsRoot
	ReasonMultipleFolders = dr.ReasonMultipleFolders
	ReasonSharedFolder    = dr.ReasonSharedFolder
	ReasonReservedFolder  = dr.ReasonReservedFolder
	ReasonInvalidFolder   = dr.ReasonInvalidFolder
	ReasonNoFolder        = dr.ReasonNoFolder
	ReasonTargetExists    = dr.ReasonTargetExists
)

// Plan-level warning codes, beside the agent's own validation warnings.
const (
	WarnCrossFilesystem      = "cross_filesystem"
	WarnNetworkFilesystem    = "network_filesystem"
	WarnThroughputUnmeasured = "throughput_unmeasured"
	WarnSkippedEntries       = "skipped_entries"
)

// spaceFactorNum / spaceFactorDen is the headroom a move keeps on the target (README 8.1 step 2).
const (
	spaceFactorNum = 6
	spaceFactorDen = 5
)

// Selection ticks one workload by its kind and participant ref.
type Selection struct {
	Kind string `json:"kind"`
	Ref  string `json:"ref"`
}

// MovePlanInput is the move-plan body; Items are the ticked workloads, and none ticked is the
// sheet's default ("keep where it is"), which plans without a space check.
type MovePlanInput struct {
	ToRoot string      `json:"toRoot"`
	Items  []Selection `json:"items,omitempty"`
}

// PlannedWorkload is one workload as the plan sees it: its folder under the current root, what
// the agent measured, and why it cannot move when NotMovable is set.
type PlannedWorkload struct {
	Kind            string   `json:"kind"`
	Ref             string   `json:"ref"`
	Name            string   `json:"name"`
	Folder          string   `json:"folder"`
	OldPath         string   `json:"oldPath"`
	NewPath         string   `json:"newPath"`
	Paths           []string `json:"paths"`
	Bytes           int64    `json:"bytes"`
	AllocBytes      int64    `json:"allocBytes"`
	Entries         int64    `json:"entries"`
	Skipped         []string `json:"skipped"`
	TargetExists    bool     `json:"targetExists"`
	DowntimeSeconds int64    `json:"downtimeSeconds"`
	Warnings        []Check  `json:"warnings"`
	Movable         bool     `json:"movable"`
	NotMovable      string   `json:"notMovable,omitempty"`
	Ticked          bool     `json:"ticked"`
	HasBackupPlan   bool     `json:"hasBackupPlan"`
	// Delegate marks a plugin that moves its own data (no folder, nothing measured); LabelNS and
	// LabelKey name a plugin workload's kind in that plugin's own i18n namespace.
	Delegate bool   `json:"delegate,omitempty"`
	LabelNS  string `json:"labelNs,omitempty"`
	LabelKey string `json:"labelKey,omitempty"`
}

// PlannedVolume is a named volume that stays in Docker; Workload is the participant's ref of its user.
type PlannedVolume struct {
	Name     string `json:"name"`
	Workload string `json:"workload,omitempty"`
}

// PlannedAllocation is one folder the allocator handed out under the current root.
type PlannedAllocation struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Ref      string `json:"ref"`
	Path     string `json:"path"`
	Released bool   `json:"released"`
}

// MovePlan is what moving the ticked workloads from FromRoot to ToRoot would take. RequiredBytes
// is 1.2 times the ticked items' allocated bytes; DowntimeSeconds is their sum, one at a time,
// at the measured throughput, and 0 when nothing could be measured.
type MovePlan struct {
	EnvironmentID   string              `json:"environmentId"`
	FromRoot        string              `json:"fromRoot"`
	ToRoot          string              `json:"toRoot"`
	FreeBytes       int64               `json:"freeBytes"`
	RequiredBytes   int64               `json:"requiredBytes"`
	SpaceOK         bool                `json:"spaceOk"`
	SameFS          bool                `json:"sameFs"`
	FsType          string              `json:"fsType"`
	ThroughputBps   int64               `json:"throughputBps"`
	DowntimeSeconds int64               `json:"downtimeSeconds"`
	Warnings        []Check             `json:"warnings"`
	Items           []PlannedWorkload   `json:"items"`
	Volumes         []PlannedVolume     `json:"volumes"`
	Allocations     []PlannedAllocation `json:"allocations"`
	// Unavailable names the plugin participants the plan could not reach, each with a reason code;
	// their workloads are left out and the rest of the plan stands.
	Unavailable []UnavailableParticipant `json:"unavailable"`
}

// UnavailableParticipant is a plugin participant whose workloads could not be listed, with the
// reason code and the label the plugin declares for its kind.
type UnavailableParticipant struct {
	Kind     string `json:"kind"`
	Reason   string `json:"reason"`
	LabelNS  string `json:"labelNs,omitempty"`
	LabelKey string `json:"labelKey,omitempty"`
}

// useMoveDeps hands the service the participants and the backup lookup; a nil entry is a
// consumer that is not linked, which plans as if it had nothing to move.
func (s *Service) useMoveDeps(ps []dr.Participant, plans backup.PlanLookup) {
	s.participants = ps
	s.plans = plans
}

func itemID(kind, ref string) string { return kind + ":" + ref }

// MovePlan measures what moving envID's workloads to in.ToRoot would take and runs every
// precheck short of starting; a ticked set that does not fit answers no_space with the plan.
func (s *Service) MovePlan(ctx context.Context, envID string, in MovePlanInput) (MovePlan, error) {
	if s.demo() {
		return MovePlan{}, refuse(http.StatusConflict, ErrDataRootDemoMode, nil)
	}
	if err := checkSyntax(in.ToRoot); err != nil {
		return MovePlan{}, err
	}
	if running, err := s.moveRunning(ctx, envID); err != nil {
		return MovePlan{}, err
	} else if running {
		return MovePlan{}, refuse(http.StatusConflict, ErrDataRootMoveRunning, nil)
	}
	row, err := s.store.Get(ctx, envID)
	switch {
	case errors.Is(err, ErrNotFound):
		return MovePlan{}, refuse(http.StatusConflict, ErrDataRootNotSet, nil)
	case err != nil:
		return MovePlan{}, err
	case row.DataRoot == "":
		return MovePlan{}, refuse(http.StatusConflict, ErrDataRootNotSet, nil)
	}
	from := row.DataRoot
	run, _, err := s.runnerFor(ctx, envID, planTimeout)
	if err != nil {
		return MovePlan{}, err
	}
	target, err := s.planTarget(ctx, run, envID, from, in.ToRoot)
	if err != nil {
		return MovePlan{}, err
	}
	workloads, err := dr.ListWorkloads(ctx, s.participants, envID, from)
	if err != nil {
		return MovePlan{}, refuse(http.StatusInternalServerError, ErrDataRootPlanFailed, err)
	}
	pluginWorkloads, unavailable := s.listPlugins(ctx, envID, from)
	workloads = append(workloads, pluginWorkloads...)
	plan := MovePlan{
		EnvironmentID: envID, FromRoot: from, ToRoot: target.Resolved,
		FreeBytes: target.FreeBytes, FsType: target.FsType, SpaceOK: true,
		Warnings: append([]Check{}, target.Warnings...), Items: []PlannedWorkload{}, Volumes: []PlannedVolume{},
		Unavailable: unavailable,
	}
	plan.Items, plan.Volumes = placeWorkloads(workloads, from, target.Resolved)
	delegates, missing := s.delegateItems()
	plan.Items = append(plan.Items, delegates...)
	plan.Unavailable = append(plan.Unavailable, missing...)
	s.labelPluginItems(plan.Items)
	if err := s.measure(ctx, run, &plan); err != nil {
		return MovePlan{}, err
	}
	s.markBackupPlans(ctx, envID, plan.Items)
	if plan.Allocations, err = s.plannedAllocations(ctx, envID); err != nil {
		return MovePlan{}, err
	}
	if err := tick(&plan, in.Items); err != nil {
		return MovePlan{}, err
	}
	if !plan.SpaceOK {
		return plan, &Refusal{Status: http.StatusConflict, Code: ErrDataRootNoSpace, Data: plan}
	}
	return plan, nil
}

// planTarget validates the new root on the host, exactly as a PUT would, and refuses a root
// that is, contains or sits inside the current one.
func (s *Service) planTarget(ctx context.Context, run func(context.Context, string, []byte) ([]byte, error), envID, from, to string) (ValidateResult, error) {
	res, err := call[ValidateResult](ctx, run, OpValidate, ValidateBody{Path: to})
	if err != nil {
		return res, err
	}
	if !res.OK || len(res.Errors) > 0 || res.Resolved == "" {
		code := ErrDataRootAgentFailed
		if len(res.Errors) > 0 {
			code = CodeForAgent(res.Errors[0].Code)
		}
		return res, &Refusal{Status: http.StatusBadRequest, Code: code, Data: res}
	}
	if !usableResolved(res.Resolved) {
		return res, refuse(http.StatusBadGateway, ErrDataRootAgentFailed, fmt.Errorf("agent returned an unusable resolved path for %s", envID))
	}
	if res.Resolved == from || under(res.Resolved, from) || under(from, res.Resolved) {
		return res, refuse(http.StatusBadRequest, ErrDataRootRootsOverlap, nil)
	}
	return res, nil
}

// under reports whether p sits strictly beneath dir.
func under(p, dir string) bool {
	return strings.HasPrefix(p, strings.TrimSuffix(dir, "/")+"/")
}

// folderOf returns the one top-level folder under root that holds every path of w beneath root;
// a reason instead when w binds the root itself, spans folders or has no path beneath root.
func folderOf(w dr.Workload, root string) (string, string) {
	folder := ""
	for _, p := range w.Paths {
		p = path.Clean(p)
		if p == root {
			return "", ReasonBindsRoot
		}
		if !under(p, root) {
			continue
		}
		top, _, _ := strings.Cut(strings.TrimPrefix(p, root+"/"), "/")
		if folder != "" && folder != top {
			return "", ReasonMultipleFolders
		}
		folder = top
	}
	if folder == "" {
		return "", ReasonNoFolder
	}
	if err := checkName(folder); err != nil {
		var reserved *ReservedNameError
		if errors.As(err, &reserved) {
			return folder, ReasonReservedFolder
		}
		return "", ReasonInvalidFolder
	}
	return folder, ""
}

// placeWorkloads gives each workload its folder and old/new path, moves named volumes to the
// staying list, and marks a folder two workloads share as not movable for either of them: the
// copy is per folder, so moving one would pull the other's data from under it.
func placeWorkloads(ws []dr.Workload, from, to string) ([]PlannedWorkload, []PlannedVolume) {
	items := make([]PlannedWorkload, 0, len(ws))
	volumes := []PlannedVolume{}
	users := map[string]int{}
	for _, w := range ws {
		if !w.Movable && w.Reason == ReasonNamedVolume {
			volumes = append(volumes, PlannedVolume{Name: w.Name, Workload: w.Ref})
			continue
		}
		it := PlannedWorkload{
			Kind: w.Kind, Ref: w.Ref, Name: w.Name, Paths: append([]string{}, w.Paths...),
			Skipped: []string{}, Warnings: []Check{}, Movable: w.Movable, NotMovable: w.Reason,
		}
		folder, reason := folderOf(w, from)
		if folder != "" {
			it.Folder, it.OldPath, it.NewPath = folder, from+"/"+folder, to+"/"+folder
			users[folder]++
		}
		if it.Movable && reason != "" {
			it.Movable, it.NotMovable = false, reason
		}
		if !it.Movable && it.NotMovable == "" {
			it.NotMovable = ReasonNoFolder
		}
		items = append(items, it)
	}
	for i := range items {
		if items[i].Movable && users[items[i].Folder] > 1 {
			items[i].Movable, items[i].NotMovable = false, ReasonSharedFolder
		}
	}
	return items, volumes
}

// measure asks the host's plan op about every movable folder and folds the answer into plan.
// With nothing movable the op is skipped (it takes 1..1000 items) and the validation's free
// space and filesystem type stand.
func (s *Service) measure(ctx context.Context, run func(context.Context, string, []byte) ([]byte, error), plan *MovePlan) error {
	body := PlanBody{From: plan.FromRoot, To: plan.ToRoot}
	for _, it := range plan.Items {
		if it.Movable && !it.Delegate {
			body.Items = append(body.Items, PlanItem{ID: itemID(it.Kind, it.Ref), Rel: it.Folder})
		}
	}
	if len(body.Items) == 0 {
		return nil
	}
	res, err := call[PlanResult](ctx, run, OpPlan, body)
	if err != nil {
		return err
	}
	plan.FreeBytes, plan.SameFS, plan.FsType, plan.ThroughputBps = res.FreeBytes, res.SameFS, res.FsType, res.ThroughputBps
	byID := make(map[string]PlanItemResult, len(res.Items))
	for _, r := range res.Items {
		byID[r.ID] = r
	}
	for i := range plan.Items {
		it := &plan.Items[i]
		r, ok := byID[itemID(it.Kind, it.Ref)]
		if !it.Movable || !ok {
			continue
		}
		it.Bytes, it.AllocBytes, it.Entries, it.TargetExists = r.Bytes, r.AllocBytes, r.Entries, r.TargetExists
		if r.Skipped != nil {
			it.Skipped = r.Skipped
		}
		switch {
		case r.ErrorCode != "":
			it.Movable, it.NotMovable = false, r.ErrorCode
		case r.TargetExists:
			it.Movable, it.NotMovable = false, ReasonTargetExists
		}
		if len(it.Skipped) > 0 {
			it.Warnings = append(it.Warnings, Check{Code: WarnSkippedEntries})
		}
		if res.ThroughputBps > 0 {
			it.DowntimeSeconds = (it.Bytes + res.ThroughputBps - 1) / res.ThroughputBps
		}
	}
	if !res.SameFS {
		addWarning(plan, WarnCrossFilesystem)
	}
	if networkFS(res.FsType) {
		addWarning(plan, WarnNetworkFilesystem)
	}
	if res.ThroughputBps <= 0 {
		addWarning(plan, WarnThroughputUnmeasured)
	}
	return nil
}

func addWarning(plan *MovePlan, code string) {
	for _, w := range plan.Warnings {
		if w.Code == code {
			return
		}
	}
	plan.Warnings = append(plan.Warnings, Check{Code: code})
}

// networkFS reports the filesystem types on which ownership, xattrs and locking may not survive
// a copy the way they do on a local disk: NFS, SMB/CIFS and FUSE, as the agent's validation reads them.
func networkFS(fsType string) bool {
	t := strings.ToLower(fsType)
	switch t {
	case "nfs", "nfs4", "cifs", "smb", "smb2", "smb3", "smbfs":
		return true
	}
	return strings.HasPrefix(t, "fuse")
}

// markBackupPlans flags the movable workloads whose containers have a backup plan, so the sheet
// can say a fresh backup runs before the old copy goes. Plans are keyed by container ID, so the
// containers binding the item's folder are asked for; without a container lister a container's
// own ref is. A failed lookup is logged and shown as no plan; the move asks again before repointing.
func (s *Service) markBackupPlans(ctx context.Context, envID string, items []PlannedWorkload) {
	for i := range items {
		if !items[i].Movable || items[i].Delegate {
			continue
		}
		if s.binders != nil {
			ids, err := s.backupPlansUnder(ctx, envID, items[i].OldPath)
			if err != nil {
				s.logger.Warn("dataroot: backup plan lookup failed", "env", envID, "folder", items[i].Folder, "error", err)
				continue
			}
			items[i].HasBackupPlan = ids != ""
			continue
		}
		if items[i].Kind != "container" {
			continue
		}
		_, ok, err := backup.PlanOf(ctx, s.plans, envID, items[i].Ref)
		if err != nil {
			s.logger.Warn("dataroot: backup plan lookup failed", "env", envID, "container", items[i].Ref, "error", err)
			continue
		}
		items[i].HasBackupPlan = ok
	}
}

func (s *Service) plannedAllocations(ctx context.Context, envID string) ([]PlannedAllocation, error) {
	as, err := s.store.Allocations(ctx, envID)
	if err != nil {
		return nil, err
	}
	out := make([]PlannedAllocation, 0, len(as))
	for _, a := range as {
		out = append(out, PlannedAllocation{Name: a.Name, Kind: a.Kind, Ref: a.Ref, Path: a.Path, Released: a.ReleasedAt != ""})
	}
	return out, nil
}

// tick marks the selected workloads, refuses one that is unknown or not movable, and sums their
// downtime and the space they need on the target.
func tick(plan *MovePlan, sel []Selection) error {
	index := make(map[string]int, len(plan.Items))
	for i, it := range plan.Items {
		index[itemID(it.Kind, it.Ref)] = i
	}
	var alloc int64
	for _, s := range sel {
		i, ok := index[itemID(s.Kind, s.Ref)]
		if !ok || !plan.Items[i].Movable {
			return refuse(http.StatusBadRequest, ErrDataRootNotMovable, fmt.Errorf("workload %s/%s is not a movable item of this plan", s.Kind, s.Ref))
		}
		if plan.Items[i].Ticked {
			continue
		}
		plan.Items[i].Ticked = true
		alloc += plan.Items[i].AllocBytes
		plan.DowntimeSeconds += plan.Items[i].DowntimeSeconds
	}
	plan.RequiredBytes = (alloc*spaceFactorNum + spaceFactorDen - 1) / spaceFactorDen
	plan.SpaceOK = plan.RequiredBytes <= plan.FreeBytes
	return nil
}
