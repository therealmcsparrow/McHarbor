// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
)

// gateMode separates the sweeper, which owes all seven gates, from an operator's delete-now,
// which skips the rest of the grace (G7) and the health re-sample (G2) and re-runs the others.
type gateMode int

const (
	gateSweep gateMode = iota
	gateOperator
)

// errItemBusy reports an item another goroutine of this process is deleting.
var errItemBusy = errors.New("the old copy is already being deleted")

// backupSucceeded is the run status container_backups reports for a finished backup.
const backupSucceeded = "success"

func (e *Engine) claim(itemID string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.busy[itemID] {
		return false
	}
	e.busy[itemID] = true
	return true
}

func (e *Engine) release(itemID string) {
	e.mu.Lock()
	delete(e.busy, itemID)
	e.mu.Unlock()
}

// deleteOldCopy runs gates G1-G7 (§ 8.2) immediately before the delete; any miss keeps the copy
// with its reason and an audit row. When all pass, one warning audit row with the manifest
// SHA-256 is written, and only then does the agent delete (re-hashing the old copy, G4).
func (e *Engine) deleteOldCopy(ctx context.Context, it MoveItem, mode gateMode, actor Actor) (MoveItem, error) {
	if !e.claim(it.ID) {
		return it, errItemBusy
	}
	defer e.release(it.ID)
	return e.deleteClaimed(ctx, it, mode, actor)
}

// due reports whether the item's grace has ended; an unreadable delete time is never due.
func (e *Engine) due(it MoveItem) bool {
	at, err := time.Parse(time.RFC3339, it.DeleteAfter)
	return err == nil && !e.now().Before(at)
}

// deleteClaimed is deleteOldCopy for a caller that already holds the item's claim.
func (e *Engine) deleteClaimed(ctx context.Context, it MoveItem, mode gateMode, actor Actor) (MoveItem, error) {
	m, err := e.svc.moves.Move(ctx, it.MoveID)
	if err != nil {
		return it, err
	}
	if actor.UserID == "" {
		actor.UserID = m.RequestedBy
	}
	if it.Phase == ItemDeleting {
		return e.runDelete(ctx, m, it, actor)
	}
	if mode == gateSweep && it.Phase == ItemGrace && !e.due(it) {
		return it, nil
	}
	reason, cause, err := e.checkGates(ctx, m, it, mode)
	if err != nil {
		return it, err
	}
	if reason != "" {
		return e.keep(ctx, m, it, reason, cause, actor)
	}
	if it, reason, cause, err = e.backupFirst(ctx, it); err != nil {
		return it, err
	}
	if reason != "" {
		return e.keep(ctx, m, it, reason, cause, actor)
	}
	if err := e.record(ctx, actor, audit.Entry{
		Action: AuditActionOldCopyDeleted, Severity: "warning", EntityType: "environment", EntityID: m.EnvironmentID,
		EntityName: it.Name, EnvironmentID: m.EnvironmentID,
		Details: fmt.Sprintf("move=%s item=%s kind=%s path=%s manifest_sha256=%s", m.ID, it.ID, it.Kind, it.OldPath, it.ManifestSHA256),
	}); err != nil {
		return it, fmt.Errorf("auditing the delete of %s: %w", it.OldPath, err)
	}
	if it, err = e.svc.moves.SetItemPhase(ctx, it.ID, it.Phase, ItemDeleting, nil); err != nil {
		return it, err
	}
	return e.runDelete(ctx, m, it, actor)
}

// runDelete asks the agent to delete the old copy; it is idempotent, so a delete a crash cut
// short is simply run again. A refusal (old_copy_changed is G4) keeps the copy.
func (e *Engine) runDelete(ctx context.Context, m Move, it MoveItem, actor Actor) (MoveItem, error) {
	run, err := e.run(ctx, m.EnvironmentID)
	if err != nil {
		return it, err
	}
	if _, err := call[DeleteResult](ctx, run, OpDelete, DeleteBody{MoveRef: refOf(it), NewRoot: m.ToRoot}); err != nil {
		code := agentCode(err)
		if code == "" {
			return it, err
		}
		return e.keep(ctx, m, it, code, err, actor)
	}
	it, err = e.svc.moves.SetItemPhase(ctx, it.ID, ItemDeleting, ItemDone, func(x *MoveItem) { x.ErrorCode, x.ErrorDetail = "", "" })
	if err != nil {
		return it, err
	}
	return it, e.settle(ctx, m.ID)
}

// checkGates returns the first gate that fails, as an item reason; an error is a check that
// could not run at all, which keeps the item where it is for the next sweep.
func (e *Engine) checkGates(ctx context.Context, m Move, it MoveItem, mode gateMode) (string, error, error) {
	ctx, err := e.svc.asRequester(ctx, m)
	if err != nil {
		return "", nil, err
	}
	run, err := e.run(ctx, m.EnvironmentID)
	if err != nil {
		return "", nil, err
	}
	// G1: the manifest the verify recorded is the one the agent's journal holds for a switched item.
	phase, sha, err := e.journalOf(ctx, run, it)
	if err != nil {
		return "", nil, err
	}
	if it.ManifestSHA256 == "" || sha != it.ManifestSHA256 || !slices.Contains([]string{PhaseSwitched, PhaseDeleting, PhaseDone}, phase) {
		return ItemReasonManifestMismatch, fmt.Errorf("journal phase %q, manifest %q, recorded %q", phase, sha, it.ManifestSHA256), nil
	}
	p := e.svc.participant(it.Kind)
	if p == nil {
		return ItemReasonPathsNotCommitted, fmt.Errorf("no %s participant", it.Kind), nil
	}
	// G2: healthy for the whole window, and still healthy now.
	if mode == gateSweep {
		until, perr := time.Parse(time.RFC3339, it.HealthUntil)
		ok, herr := p.Healthy(ctx, m.EnvironmentID, workloadOf(it))
		if perr != nil || e.now().Before(until) || herr != nil || !ok {
			return ItemReasonUnhealthy, herr, nil
		}
	}
	// G3: the allocation and the participant's own record both name the new folder.
	if a, ok, err := e.svc.store.Allocation(ctx, m.EnvironmentID, folderName(it)); err != nil {
		return "", nil, err
	} else if ok && a.Path != it.NewPath {
		return ItemReasonPathsNotCommitted, fmt.Errorf("allocation %s still at %s", a.Name, a.Path), nil
	}
	ws, err := p.List(ctx, m.EnvironmentID, m.ToRoot)
	if err != nil {
		return "", nil, err
	}
	if !listsUnder(ws, it.Ref, it.NewPath) {
		return ItemReasonPathsNotCommitted, fmt.Errorf("%s %s is not listed under %s", it.Kind, it.Ref, it.NewPath), nil
	}
	// G5: the old copy is outside the new root, and no container binds anything inside it.
	if it.OldPath == it.NewPath || it.OldPath == m.ToRoot || under(it.OldPath, m.ToRoot) || under(m.ToRoot, it.OldPath) || under(it.NewPath, it.OldPath) {
		return ItemReasonRootsOverlap, nil, nil
	}
	if e.svc.binders == nil {
		return ItemReasonInUse, errors.New("no container lister to prove the old copy unused"), nil
	}
	bs, err := e.svc.binders(ctx, m.EnvironmentID)
	if err != nil {
		return "", nil, err
	}
	if users := bindersUnder(bs, it.OldPath); len(users) > 0 {
		return ItemReasonInUse, fmt.Errorf("container %s binds %s", users[0].Name, it.OldPath), nil
	}
	return e.pluginInUse(ctx, m, it)
}

func listsUnder(ws []dr.Workload, ref, folder string) bool {
	for _, w := range ws {
		if w.Ref != ref {
			continue
		}
		for _, p := range w.Paths {
			if p == folder || under(p, folder) {
				return true
			}
		}
	}
	return false
}

// backupFirst is G6: each plan the item's containers had before the repoint runs now and must
// succeed; no plan means no backup is owed. A failed or unknown lookup keeps the copy.
func (e *Engine) backupFirst(ctx context.Context, it MoveItem) (MoveItem, string, error, error) {
	ids := planIDs(it.BackupPlanIDs)
	if len(ids) == 0 {
		return it, "", nil, nil
	}
	if slices.Contains(ids, BackupPlansUnknown) {
		return it, ItemReasonBackupFailed, errors.New("the backup plans could not be read before the switch"), nil
	}
	if e.svc.backups == nil {
		return it, ItemReasonBackupFailed, errors.New("container backups are not available"), nil
	}
	var err error
	if it.Phase != ItemBackingUp {
		if it, err = e.svc.moves.SetItemPhase(ctx, it.ID, it.Phase, ItemBackingUp, nil); err != nil {
			return it, "", nil, err
		}
	}
	var runs []string
	for _, id := range ids {
		res, rerr := e.svc.backups.RunPlan(ctx, id)
		status, runID := runOutcome(res)
		if runID != "" {
			runs = append(runs, runID)
		}
		if rerr != nil || status != backupSucceeded {
			if rerr == nil {
				rerr = fmt.Errorf("backup plan %s ended %q", id, status)
			}
			return it, ItemReasonBackupFailed, rerr, nil
		}
	}
	it, err = e.svc.moves.SetItemPhase(ctx, it.ID, ItemBackingUp, ItemBackingUp, func(x *MoveItem) { x.BackupRunID = strings.Join(runs, ",") })
	return it, "", nil, err
}

// runOutcome reads the status and id of the run the backup runner returned; the contract types
// it as any, so it is read through its JSON shape.
func runOutcome(res any) (status, id string) {
	if res == nil {
		return "", ""
	}
	raw, err := json.Marshal(res)
	if err != nil {
		return "", ""
	}
	var run struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if json.Unmarshal(raw, &run) != nil {
		return "", ""
	}
	return run.Status, run.ID
}

// keep ends the delete with the copy left where it is, the reason on the item and a warning audit row.
func (e *Engine) keep(ctx context.Context, m Move, it MoveItem, reason string, cause error, actor Actor) (MoveItem, error) {
	it, err := e.finish(ctx, it, ItemKept, reason, cause)
	if err != nil {
		return it, err
	}
	if err := e.record(ctx, actor, audit.Entry{
		Action: AuditActionOldCopyKept, Severity: "warning", EntityType: "environment", EntityID: m.EnvironmentID,
		EntityName: it.Name, EnvironmentID: m.EnvironmentID,
		Details: fmt.Sprintf("move=%s item=%s kind=%s path=%s reason=%s", m.ID, it.ID, it.Kind, it.OldPath, reason),
	}); err != nil {
		e.svc.logger.Error("dataroot: kept-copy audit failed", "item", it.ID, "error", err)
	}
	return it, e.settle(ctx, m.ID)
}
