// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"sync"
	"time"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/audit"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/redact"
	"github.com/therealmcsparrow/mcharbor/core/selfguard"
)

// healthWindow is how long a repointed workload must stay healthy before its old copy may go (G2).
const healthWindow = 30 * time.Minute

// healthUnknownAfter is how long health checks may keep failing to answer before the item stops
// holding the environment: it is kept (health_unknown), and its old copy waits for an operator.
const healthUnknownAfter = 24 * time.Hour

// healthSampleEvery is how often the window samples the workload.
const healthSampleEvery = 30 * time.Second

// moveOpTimeout bounds one copy, verify or delete; the agent transport caps a call at 12 h.
const moveOpTimeout = 12 * time.Hour

// ChangeMoved is the Changed reason of a root a move committed.
const ChangeMoved = "moved"

// Reasons an item ends rolled back, failed or kept; the agent's own errorCode is used as is
// when a copy, verify or delete op refuses. ItemReasonMessage maps each to an i18n code.
const (
	ItemReasonInterrupted        = "interrupted"
	ItemReasonStopFailed         = "stop_failed"
	ItemReasonRepointFailed      = "repoint_failed"
	ItemReasonStartFailed        = "start_failed"
	ItemReasonUnhealthy          = "unhealthy"
	ItemReasonChecksumMismatch   = "checksum_mismatch"
	ItemReasonParticipantMissing = "participant_missing"
	ItemReasonRestartFailed      = "restart_failed"
	ItemReasonRollbackFailed     = "rollback_failed"
	ItemReasonKeptByOperator     = "kept_by_operator"
	ItemReasonBackupFailed       = "backup_failed"
	ItemReasonPathsNotCommitted  = "paths_not_committed"
	ItemReasonManifestMismatch   = "manifest_mismatch"
	ItemReasonInUse              = "in_use"
	ItemReasonRootsOverlap       = "roots_overlap"
	ItemReasonOldCopyChanged     = "old_copy_changed"
	ItemReasonHealthUnknown      = "health_unknown"
)

// Audit actions the move writes beside the handler's started and per-workload rows.
const (
	AuditActionMoveStarted    = "data_root.move.started"
	AuditActionMoveWorkload   = "data_root.move.workload"
	AuditActionMoveRolledBack = "data_root.move.rolled_back"
	AuditActionOldCopyDeleted = "data_root.old_copy.deleted"
	AuditActionOldCopyKept    = "data_root.old_copy.kept"
)

// Actor is who a move acts for: the user who started it, or who keeps or deletes a copy, and
// their host_self.manage decision at that moment.
type Actor struct {
	UserID   string
	Username string
	HostSelf bool
}

// MoveStartInput is the POST /moves body: the ticked workloads, as the plan named them, and an
// optional grace period for this move (the environment's when absent).
type MoveStartInput struct {
	ToRoot     string      `json:"toRoot"`
	Items      []Selection `json:"items"`
	GraceHours *int        `json:"graceHours,omitempty"`
}

// MoveStarted is the 202 answer of POST /moves.
type MoveStarted struct {
	ID string `json:"id"`
}

// Engine drives moves: each move's items one at a time on one goroutine per move, and the old
// copies through the gates once their grace ends. Every phase change is a guarded store update,
// so the engine and the recovery job never advance the same item twice.
type Engine struct {
	svc         *Service
	now         func() time.Time
	sleep       func(ctx context.Context, d time.Duration) error
	window      time.Duration
	sampleEvery time.Duration

	mu      sync.Mutex
	driving map[string]bool
	busy    map[string]bool
	wg      sync.WaitGroup
	base    context.Context //nolint:containedctx // the engine's own lifetime, cancelled by Stop
	cancel  context.CancelFunc
}

func newEngine(s *Service) *Engine {
	ctx, cancel := context.WithCancel(context.Background())
	return &Engine{
		svc: s, now: time.Now, sleep: sleepCtx, window: healthWindow, sampleEvery: healthSampleEvery,
		driving: map[string]bool{}, busy: map[string]bool{}, base: ctx, cancel: cancel,
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (e *Engine) stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// spawn runs fn on the engine's lifetime, tracked so Stop waits for it; false once Stop was called.
func (e *Engine) spawn(fn func(ctx context.Context)) bool {
	e.mu.Lock()
	if e.base.Err() != nil {
		e.mu.Unlock()
		return false
	}
	e.wg.Add(1)
	e.mu.Unlock()
	go func() { // goroutine lifecycle: fn ends when its work does or Stop cancels e.base
		defer e.wg.Done()
		fn(e.base)
	}()
	return true
}

// Kick drives moveID in the background unless this process already does; it reports whether it started.
func (e *Engine) Kick(moveID string) bool {
	e.mu.Lock()
	if e.driving[moveID] || e.base.Err() != nil {
		e.mu.Unlock()
		return false
	}
	e.driving[moveID] = true
	e.wg.Add(1)
	e.mu.Unlock()
	go func() { // goroutine lifecycle: returns when the move settles or Stop cancels e.base
		defer e.wg.Done()
		defer func() {
			e.mu.Lock()
			delete(e.driving, moveID)
			e.mu.Unlock()
		}()
		if err := e.Drive(e.base, moveID); err != nil && !errors.Is(err, context.Canceled) {
			e.svc.logger.Warn("dataroot: move paused; the recovery job resumes it", "move", moveID, "error", err)
		}
	}()
	return true
}

// Stop cancels every drive and delete and waits for them.
func (e *Engine) Stop() {
	e.cancel()
	e.wg.Wait()
}

// Drive walks a running move's items in order. An item the process left mid-way is recovered
// by its phase (§ 8.3): before the switch it rolls back, at the switch the containers decide,
// after it the health window resumes. An error is an infrastructure failure; the item keeps its
// phase and the next drive picks it up again.
func (e *Engine) Drive(ctx context.Context, moveID string) error {
	m, err := e.svc.moves.Move(ctx, moveID)
	if err != nil {
		return err
	}
	if m.State != MoveRunning {
		return nil
	}
	if ctx, err = e.svc.asRequester(ctx, m); err != nil {
		return err
	}
	items, err := e.svc.moves.Items(ctx, moveID)
	if err != nil {
		return err
	}
	for _, it := range items {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := e.step(ctx, m, it); err != nil && !errors.Is(err, ErrPhaseConflict) {
			return err
		}
	}
	return e.settle(ctx, moveID)
}

func (e *Engine) step(ctx context.Context, m Move, it MoveItem) error {
	if isDelegateItem(it) {
		if it.Phase == ItemPending || it.Phase == ItemSwitching {
			return e.runDelegate(ctx, m, it)
		}
		return nil
	}
	switch it.Phase {
	case ItemPending:
		return e.runItem(ctx, m, it)
	case ItemStopping, ItemCopied, ItemVerified:
		reason := it.ErrorCode
		if reason == "" {
			reason = ItemReasonInterrupted
		}
		return e.rollbackBeforeSwitch(ctx, m, it, reason, nil)
	case ItemSwitching, ItemSwitched:
		// A reason on a switching or switched item is a rollback already decided; an outage
		// interrupted it, so it resumes rather than deciding again.
		if it.ErrorCode != "" {
			return e.revert(ctx, m, it, it.ErrorCode, nil)
		}
		if it.Phase == ItemSwitching {
			return e.resolveSwitch(ctx, m, it)
		}
		return e.watchHealth(ctx, m, it)
	case ItemHealthy:
		return e.enterGrace(ctx, m, it)
	}
	return nil
}

func workloadOf(it MoveItem) dr.Workload {
	return dr.Workload{Kind: it.Kind, Ref: it.Ref, Name: it.Name, Paths: []string{it.OldPath}, Movable: true}
}

func refOf(it MoveItem) MoveRef { return MoveRef{MoveID: it.MoveID, ItemID: it.ID} }

// folderName is the one path component the agent copies, the same under both roots.
func folderName(it MoveItem) string { return path.Base(it.OldPath) }

func (s *Service) participant(kind string) dr.Participant {
	for _, p := range s.allParticipants() {
		if p != nil && p.Kind() == kind {
			return p
		}
	}
	return nil
}

func (e *Engine) run(ctx context.Context, envID string) (func(context.Context, string, []byte) ([]byte, error), error) {
	run, _, err := e.svc.runnerFor(ctx, envID, moveOpTimeout)
	return run, err
}

// agentCode returns the errorCode an agent or the local runner refused with, "" when the failure
// was not a refusal (a dropped connection, an offline agent, a timeout) and may pass on its own.
func agentCode(err error) string {
	var agentErr *coreagent.DataRootError
	if errors.As(err, &agentErr) {
		return agentErr.Code
	}
	return ""
}

func reasonOr(err error, fallback string) string {
	if c := agentCode(err); c != "" {
		return c
	}
	return fallback
}

func detailOf(err error) string {
	if err == nil {
		return ""
	}
	return redact.ErrorDetail(err.Error())
}

// hostSelfCtx carries the requester's host_self decision to the participant: allowed only when it
// was allowed at the start and the requester still holds the key, so a workload reaching
// McHarbor's host moves and rolls back exactly when that user may.
func (e *Engine) hostSelfCtx(ctx context.Context, m Move) context.Context {
	allowed := m.HostSelf
	if allowed && e.svc.hostSelfFor != nil {
		ok, err := e.svc.hostSelfFor(ctx, m.RequestedBy)
		if err != nil {
			e.svc.logger.Warn("dataroot: host_self.manage check failed", "move", m.ID, "error", err)
		}
		allowed = err == nil && ok
	}
	return selfguard.WithDecision(ctx, allowed)
}

// runItem moves one workload: stop, copy, verify, seal, repoint, switched, start, health window.
// A failure before the switch rolls the item back and lets the move continue with the next.
func (e *Engine) runItem(ctx context.Context, m Move, it MoveItem) error {
	p := e.svc.participant(it.Kind)
	if p == nil {
		_, err := e.finish(ctx, it, ItemFailed, ItemReasonParticipantMissing, nil)
		return err
	}
	// Plans are keyed by container ID and the repoint recreates the containers, so the plans are
	// read now, before anything changes, and kept on the item for gate G6.
	plans, perr := e.svc.backupPlansUnder(ctx, m.EnvironmentID, it.OldPath)
	if perr != nil {
		e.svc.logger.Warn("dataroot: backup plan lookup failed; the old copy will be kept", "item", it.ID, "error", perr)
	}
	it, err := e.svc.moves.SetItemPhase(ctx, it.ID, ItemPending, ItemStopping, func(x *MoveItem) { x.BackupPlanIDs = plans })
	if err != nil {
		return err
	}
	w := workloadOf(it)
	if err := p.Stop(ctx, m.EnvironmentID, w); err != nil {
		return e.rollbackBeforeSwitch(ctx, m, it, ItemReasonStopFailed, err)
	}
	run, err := e.run(ctx, m.EnvironmentID)
	if err != nil {
		return e.rollbackBeforeSwitch(ctx, m, it, ItemReasonInterrupted, err)
	}
	cp, err := call[CopyResult](ctx, run, OpCopy, CopyBody{MoveRef: refOf(it), From: m.FromRoot, To: m.ToRoot, Rel: folderName(it)})
	if err != nil {
		return e.rollbackBeforeSwitch(ctx, m, it, reasonOr(err, ItemReasonInterrupted), err)
	}
	if it, err = e.svc.moves.SetItemPhase(ctx, it.ID, ItemStopping, ItemCopied, func(x *MoveItem) { x.Bytes, x.CopyNotes = cp.Bytes, notesOf(cp) }); err != nil {
		return err
	}
	v, err := call[VerifyResult](ctx, run, OpVerify, refOf(it))
	if err == nil && (len(v.Mismatches) > 0 || v.ManifestSha256 == "") {
		err = fmt.Errorf("%w: %d entries differ", errChecksum, len(v.Mismatches))
	}
	if err != nil {
		return e.rollbackBeforeSwitch(ctx, m, it, reasonOr(err, ItemReasonChecksumMismatch), err)
	}
	if it, err = e.svc.moves.SetItemPhase(ctx, it.ID, ItemCopied, ItemVerified, func(x *MoveItem) { x.ManifestSHA256 = v.ManifestSha256 }); err != nil {
		return err
	}
	if _, err := call[struct{}](ctx, run, OpSeal, refOf(it)); err != nil {
		return e.rollbackBeforeSwitch(ctx, m, it, reasonOr(err, ItemReasonInterrupted), err)
	}
	if it, err = e.svc.moves.SetItemPhase(ctx, it.ID, ItemVerified, ItemSwitching, nil); err != nil {
		return err
	}
	if err := p.Repoint(e.hostSelfCtx(ctx, m), m.EnvironmentID, w, it.OldPath, it.NewPath); err != nil {
		return e.revert(ctx, m, it, ItemReasonRepointFailed, err)
	}
	return e.completeSwitch(ctx, m, it, run)
}

var errChecksum = errors.New("the copy does not match the original")

// completeSwitch is the second half of the two-sided switch: the agent records switched, the
// allocation follows the folder, the DB says switched, and the health window starts.
func (e *Engine) completeSwitch(ctx context.Context, m Move, it MoveItem, run func(context.Context, string, []byte) ([]byte, error)) error {
	if _, err := call[struct{}](ctx, run, OpSwitched, refOf(it)); err != nil {
		if agentCode(err) == "" {
			return err
		}
		return e.revert(ctx, m, it, reasonOr(err, ItemReasonInterrupted), err)
	}
	return e.markSwitched(ctx, m, it)
}

func (e *Engine) markSwitched(ctx context.Context, m Move, it MoveItem) error {
	if err := e.svc.store.RepointAllocation(ctx, m.EnvironmentID, folderName(it), it.OldPath, it.NewPath); err != nil {
		return err
	}
	until := e.stamp(e.now().Add(e.window))
	it, err := e.svc.moves.SetItemPhase(ctx, it.ID, ItemSwitching, ItemSwitched, func(x *MoveItem) { x.HealthUntil = until })
	if err != nil {
		return err
	}
	p := e.svc.participant(it.Kind)
	if p == nil {
		_, err := e.finish(ctx, it, ItemFailed, ItemReasonParticipantMissing, nil)
		return err
	}
	if err := p.Start(ctx, m.EnvironmentID, workloadOf(it)); err != nil {
		return e.revert(ctx, m, it, ItemReasonStartFailed, err)
	}
	return e.watchHealth(ctx, m, it)
}

// resolveSwitch finishes or undoes a switch the process was in the middle of: the agent's journal
// saying switched, or the containers already binding only the new folder, finish it; anything
// else rolls back.
func (e *Engine) resolveSwitch(ctx context.Context, m Move, it MoveItem) error {
	run, err := e.run(ctx, m.EnvironmentID)
	if err != nil {
		return err
	}
	phase, _, err := e.journalOf(ctx, run, it)
	if err != nil {
		return err
	}
	if phase == PhaseSwitched {
		return e.markSwitched(ctx, m, it)
	}
	if e.svc.binders != nil {
		bs, err := e.svc.binders(ctx, m.EnvironmentID)
		if err != nil {
			return err
		}
		if len(bindersUnder(bs, it.NewPath)) > 0 && len(bindersUnder(bs, it.OldPath)) == 0 {
			return e.completeSwitch(ctx, m, it, run)
		}
	}
	return e.revert(ctx, m, it, ItemReasonInterrupted, nil)
}

// journalOf returns the agent journal's phase and manifest digest of it, "" when it has none.
func (e *Engine) journalOf(ctx context.Context, run func(context.Context, string, []byte) ([]byte, error), it MoveItem) (string, string, error) {
	j, err := call[JournalResult](ctx, run, OpJournal, struct{}{})
	if err != nil {
		return "", "", err
	}
	for _, ji := range j.Items {
		if ji.MoveID == it.MoveID && ji.ItemID == it.ID {
			return ji.Phase, ji.ManifestSha256, nil
		}
	}
	return "", "", nil
}

// watchHealth samples the workload until its health_until, resuming a window a restart cut short
// (G2). Every sample must be healthy: the first unhealthy one rolls back to the untouched old copy.
// A sample that cannot be taken (the agent is unreachable) is no verdict: the item keeps its phase
// with the cause shown, the drive pauses, and the window starts over once the workload answers.
func (e *Engine) watchHealth(ctx context.Context, m Move, it MoveItem) error {
	p := e.svc.participant(it.Kind)
	if p == nil {
		_, err := e.finish(ctx, it, ItemFailed, ItemReasonParticipantMissing, nil)
		return err
	}
	until, err := time.Parse(time.RFC3339, it.HealthUntil)
	if err != nil || it.ErrorDetail != "" {
		until = e.now().Add(e.window)
		if it, err = e.svc.moves.SetItemPhase(ctx, it.ID, ItemSwitched, ItemSwitched, func(x *MoveItem) {
			x.HealthUntil, x.ErrorDetail = e.stamp(until), ""
		}); err != nil {
			return err
		}
	}
	w := workloadOf(it)
	for {
		ok, herr := p.Healthy(ctx, m.EnvironmentID, w)
		if herr != nil {
			return e.healthError(ctx, m, it, herr)
		}
		if it.HealthErrorSince != "" {
			if it, err = e.svc.moves.SetItemPhase(ctx, it.ID, ItemSwitched, ItemSwitched, func(x *MoveItem) { x.HealthErrorSince = "" }); err != nil {
				return err
			}
		}
		if !ok {
			return e.revert(ctx, m, it, ItemReasonUnhealthy, nil)
		}
		now := e.now()
		if !now.Before(until) {
			break
		}
		if err := e.sleep(ctx, min(e.sampleEvery, until.Sub(now))); err != nil {
			return err
		}
	}
	if it, err = e.svc.moves.SetItemPhase(ctx, it.ID, ItemSwitched, ItemHealthy, nil); err != nil {
		return err
	}
	return e.enterGrace(ctx, m, it)
}

// healthError records a health check that could not run and pauses the drive. Once checks have
// failed without a break for healthUnknownAfter, the item is kept with health_unknown instead: the
// environment is released, and only an operator's delete-now may remove the old copy.
func (e *Engine) healthError(ctx context.Context, m Move, it MoveItem, herr error) error {
	now := e.now()
	since, perr := time.Parse(time.RFC3339, it.HealthErrorSince)
	if perr != nil {
		since = now
	}
	if now.Sub(since) >= healthUnknownAfter {
		_, err := e.keep(ctx, m, it, ItemReasonHealthUnknown, herr, Actor{UserID: m.RequestedBy})
		return err
	}
	if _, err := e.svc.moves.SetItemPhase(ctx, it.ID, ItemSwitched, ItemSwitched, func(x *MoveItem) {
		x.ErrorDetail, x.HealthErrorSince = detailOf(herr), e.stamp(since)
	}); err != nil {
		return err
	}
	return fmt.Errorf("health check of %s: %w", it.Name, herr)
}

// enterGrace schedules the delete: the health window passed now, so the old copy goes after the
// move's grace hours (0 = at the next sweep).
func (e *Engine) enterGrace(ctx context.Context, m Move, it MoveItem) error {
	after := e.stamp(e.now().Add(time.Duration(m.GraceHours) * time.Hour))
	_, err := e.svc.moves.SetItemPhase(ctx, it.ID, ItemHealthy, ItemGrace, func(x *MoveItem) { x.DeleteAfter = after })
	return err
}

// rollbackBeforeSwitch removes the new copy, gives the old one its modes back and restarts the
// workload from it. A rollback the agent cannot run right now keeps the phase for the next drive.
func (e *Engine) rollbackBeforeSwitch(ctx context.Context, m Move, it MoveItem, reason string, cause error) error {
	run, err := e.run(ctx, m.EnvironmentID)
	if err != nil {
		return err
	}
	if _, err := call[struct{}](ctx, run, OpRollback, refOf(it)); err != nil {
		if agentCode(err) == "" {
			return err
		}
		e.svc.logger.Error("dataroot: rollback refused", "item", it.ID, "error", err)
		_, ferr := e.finish(ctx, it, ItemFailed, ItemReasonRollbackFailed, err)
		return ferr
	}
	return e.restartOld(ctx, m, it, reason, cause)
}

// unreachable reports whether the environment's agent (or the local runner) cannot be asked
// anything right now: a participant failure then is an outage to wait out, not a verdict.
func (e *Engine) unreachable(ctx context.Context, envID string) bool {
	run, err := e.run(ctx, envID)
	if err != nil {
		return agentCode(err) == ""
	}
	_, err = call[JournalResult](ctx, run, OpJournal, struct{}{})
	return err != nil && agentCode(err) == ""
}

// revert undoes a switch: the workload is stopped and pointed back at the sealed old copy, then
// the new copy goes. Writes made since the switch are lost (CEO decision 4). The decision is stored
// first, so an outage mid-way resumes the rollback; a repoint back the environment refuses removes
// nothing, since the new copy may be the one in use.
func (e *Engine) revert(ctx context.Context, m Move, it MoveItem, reason string, cause error) error {
	p := e.svc.participant(it.Kind)
	if p == nil {
		_, err := e.finish(ctx, it, ItemFailed, ItemReasonParticipantMissing, cause)
		return err
	}
	if it.ErrorCode != reason {
		var err error
		if it, err = e.svc.moves.SetItemPhase(ctx, it.ID, it.Phase, it.Phase, func(x *MoveItem) {
			x.ErrorCode, x.ErrorDetail = reason, detailOf(cause)
		}); err != nil {
			return err
		}
	}
	w := workloadOf(it)
	if err := p.Stop(ctx, m.EnvironmentID, w); err != nil {
		e.svc.logger.Warn("dataroot: stopping before the rollback failed", "item", it.ID, "error", err)
	}
	if err := p.Repoint(e.hostSelfCtx(ctx, m), m.EnvironmentID, w, it.NewPath, it.OldPath); err != nil {
		if e.unreachable(ctx, m.EnvironmentID) {
			return fmt.Errorf("pointing %s back at the old copy: %w", it.Name, err)
		}
		e.svc.logger.Error("dataroot: pointing back at the old copy failed; both copies are kept", "item", it.ID, "error", err)
		_, ferr := e.finish(ctx, it, ItemFailed, ItemReasonRollbackFailed, err)
		return ferr
	}
	if err := e.svc.store.RepointAllocation(ctx, m.EnvironmentID, folderName(it), it.NewPath, it.OldPath); err != nil {
		return err
	}
	// Pointed back: what is left is a rollback before the switch, and no old copy is surplus any more.
	it, err := e.svc.moves.SetItemPhase(ctx, it.ID, it.Phase, ItemStopping, func(x *MoveItem) { x.HealthUntil = "" })
	if err != nil {
		return err
	}
	return e.rollbackBeforeSwitch(ctx, m, it, reason, cause)
}

func (e *Engine) restartOld(ctx context.Context, m Move, it MoveItem, reason string, cause error) error {
	if p := e.svc.participant(it.Kind); p != nil {
		if err := p.Start(ctx, m.EnvironmentID, workloadOf(it)); err != nil {
			if e.unreachable(ctx, m.EnvironmentID) {
				return fmt.Errorf("restarting %s from the old copy: %w", it.Name, err)
			}
			e.svc.logger.Error("dataroot: restarting from the old copy failed", "item", it.ID, "error", err)
			reason, cause = ItemReasonRestartFailed, err
			_, ferr := e.finish(ctx, it, ItemFailed, reason, cause)
			e.auditRollback(ctx, m, it, reason)
			return ferr
		}
	}
	if _, err := e.finish(ctx, it, ItemRolledBack, reason, cause); err != nil {
		return err
	}
	e.auditRollback(ctx, m, it, reason)
	return nil
}

func (e *Engine) auditRollback(ctx context.Context, m Move, it MoveItem, reason string) {
	if err := e.record(ctx, Actor{UserID: m.RequestedBy}, audit.Entry{
		Action: AuditActionMoveRolledBack, Severity: "warning", EntityType: "environment", EntityID: m.EnvironmentID,
		EntityName: it.Name, EnvironmentID: m.EnvironmentID,
		Details: fmt.Sprintf("move=%s item=%s kind=%s reason=%s old=%s", m.ID, it.ID, it.Kind, reason, it.OldPath),
	}); err != nil {
		e.svc.logger.Error("dataroot: rollback audit failed", "item", it.ID, "error", err)
	}
}

// record writes an audit row and fails closed when no trail is wired.
func (e *Engine) record(ctx context.Context, a Actor, entry audit.Entry) error {
	if e.svc.audit == nil {
		return errNoAudit
	}
	return e.svc.audit.RecordContext(context.WithoutCancel(ctx), a.UserID, a.Username, entry)
}

var errNoAudit = errors.New("no audit trail is wired")

// finish ends an item in to with its reason and the redacted cause; a resumed rollback has no
// cause of its own and keeps the one recorded when it was decided.
func (e *Engine) finish(ctx context.Context, it MoveItem, to, reason string, cause error) (MoveItem, error) {
	return e.svc.moves.SetItemPhase(ctx, it.ID, it.Phase, to, func(x *MoveItem) {
		if cause != nil || x.ErrorCode != reason {
			x.ErrorDetail = detailOf(cause)
		}
		x.ErrorCode = reason
	})
}

// settle sets the move's state from its items: running while any is before the grace, waiting
// while an old copy is still due, done when every item ended and at least one moved or was kept.
func (e *Engine) settle(ctx context.Context, moveID string) error {
	m, err := e.svc.moves.Move(ctx, moveID)
	if err != nil {
		return err
	}
	items, err := e.svc.moves.Items(ctx, moveID)
	if err != nil {
		return err
	}
	state := MoveFailed
	waiting := false
	for _, it := range items {
		switch it.Phase {
		case ItemPending, ItemStopping, ItemCopied, ItemVerified, ItemSwitching, ItemSwitched, ItemHealthy:
			return nil
		case ItemGrace, ItemBackingUp, ItemDeleting:
			waiting = true
		case ItemDone, ItemKept:
			state = MoveDone
		}
	}
	if waiting {
		state = MoveWaiting
	}
	if state == m.State {
		return nil
	}
	return e.svc.moves.SetMoveState(ctx, moveID, state)
}

// StartMove re-plans the ticked workloads, stores the move, commits the new root (new workloads
// go there from now on), announces it, and starts driving it when this node drives the environment.
func (s *Service) StartMove(ctx context.Context, envID string, in MoveStartInput, actor Actor) (Move, []MoveItem, error) {
	if s.demo() {
		return Move{}, nil, refuse(http.StatusConflict, ErrDataRootDemoMode, nil)
	}
	if len(in.Items) == 0 {
		return Move{}, nil, refuse(http.StatusBadRequest, ErrDataRootNothingTicked, nil)
	}
	if len(in.Items) > maxPlanSelections {
		return Move{}, nil, refuse(http.StatusBadRequest, ErrDataRootNotMovable, nil)
	}
	if in.GraceHours != nil && (*in.GraceHours < 0 || *in.GraceHours > MaxGraceHours) {
		return Move{}, nil, refuse(http.StatusBadRequest, ErrDataRootInvalidGrace, nil)
	}
	plan, err := s.MovePlan(ctx, envID, MovePlanInput{ToRoot: in.ToRoot, Items: in.Items})
	if err != nil {
		return Move{}, nil, err
	}
	row, err := s.store.Get(ctx, envID)
	if err != nil {
		return Move{}, nil, err
	}
	grace := row.GraceHours
	if in.GraceHours != nil {
		grace = *in.GraceHours
	}
	var items []MoveItem
	for _, pi := range plan.Items {
		if pi.Ticked {
			items = append(items, MoveItem{Kind: pi.Kind, Ref: pi.Ref, Name: pi.Name, OldPath: pi.OldPath, NewPath: pi.NewPath, Bytes: pi.Bytes, LabelNS: pi.LabelNS, LabelKey: pi.LabelKey})
		}
	}
	m, stored, err := s.moves.CreateMove(ctx, Move{
		EnvironmentID: envID, FromRoot: plan.FromRoot, ToRoot: plan.ToRoot, GraceHours: grace,
		RequestedBy: actor.UserID, HostSelf: actor.HostSelf,
	}, items)
	switch {
	case errors.Is(err, ErrMoveRunning):
		return Move{}, nil, refuse(http.StatusConflict, ErrDataRootMoveRunning, nil)
	case err != nil:
		return Move{}, nil, err
	}
	if err := s.commitRoot(ctx, envID, plan.FromRoot, plan.ToRoot, row.GraceHours, m.ID, delegatedSlugs(plan.Items)); err != nil {
		s.abandon(ctx, m, stored)
		return Move{}, nil, err
	}
	if s.drives(ctx, envID) {
		s.engine.Kick(m.ID)
	}
	return m, stored, nil
}

// commitRoot stores and applies the new root before anything moves, then publishes Changed with the
// move and the delegate plugins that apply the root through their own mover.
func (s *Service) commitRoot(ctx context.Context, envID, from, to string, grace int, moveID string, delegated []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.store.Put(ctx, envID, to, grace); err != nil {
		return err
	}
	run, e, err := s.runner(ctx, envID)
	if err != nil {
		run = nil
	}
	s.apply(ctx, envID, e, run, to, grace)
	if !hooks.Publish(s.bus, dr.ChangedEvent, dr.Changed{EnvironmentID: envID, DataRoot: to, PreviousRoot: from, MoveID: moveID, Reason: ChangeMoved, Delegated: delegated}) {
		s.logger.Warn("dataroot: Changed event dropped", "env", envID, "move", moveID)
	}
	return nil
}

// abandon ends a move whose root could not be committed: nothing was stopped yet.
func (s *Service) abandon(ctx context.Context, m Move, items []MoveItem) {
	for _, it := range items {
		if _, err := s.moves.SetItemPhase(ctx, it.ID, ItemPending, ItemFailed, func(x *MoveItem) { x.ErrorCode = ItemReasonInterrupted }); err != nil {
			s.logger.Error("dataroot: abandoning a move item failed", "item", it.ID, "error", err)
		}
	}
	if err := s.moves.SetMoveState(ctx, m.ID, MoveCancelled); err != nil {
		s.logger.Error("dataroot: abandoning a move failed", "move", m.ID, "error", err)
	}
}

// drives reports whether this node drives envID's moves: it holds the agent's connection (the
// claim is the lock), or, for the local socket, it is the coordinator's leader.
func (s *Service) drives(ctx context.Context, envID string) bool {
	e, err := s.env(ctx, envID)
	if err != nil {
		return false
	}
	switch e.ConnectionType {
	case "agent":
		return s.holds != nil && s.holds(envID)
	case "socket":
		return s.leads != nil && s.leads(ctx)
	}
	return false
}
