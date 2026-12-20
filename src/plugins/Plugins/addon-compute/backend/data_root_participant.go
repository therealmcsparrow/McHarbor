// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/rs/xid"
)

// Compute as a delegate data-root participant.
//
// A data-root move hands compute its own relocation: the host calls apply with the new
// root and polls status. The agent copies the VM, container and image roots under
// <root>/compute with the source kept, the roots switch, and the old copy stays until the
// same gates the host's engine uses have passed: a continuous 30-minute health window
// and the grace period; then compute_purge deletes it, checked by a plan first. A failure in
// the health window switches the roots back to the kept source. Every step is journaled in
// plugin_addon_compute_data_root_moves, so a restart resumes the gates instead of forgetting
// the old copy exists.

// The journal states.
const (
	moveCopying    = "copying"
	moveSwitched   = "switched"
	moveGrace      = "grace"
	movePurging    = "purging"
	movePurged     = "purged"
	moveKept       = "kept"
	moveRolledBack = "rolled_back"
	moveRefused    = "refused"
	moveDone       = "done"
	moveIdle       = "idle"
)

// The states the host's move engine reads from the status route (DelegatePending and its
// siblings in the host's dataroot module): pending makes it apply, done and failed end the item.
const (
	delegatePending = "pending"
	delegateRunning = "running"
	delegateDone    = "done"
	delegateFailed  = "failed"
)

// Reasons a journal row carries; each is a dataRoot.move.reason key in the compute bundle.
const (
	reasonKeepSourceUnsupported = "keep_source_unsupported"
	reasonInterrupted           = "interrupted"
	reasonCopyFailed            = "copy_failed"
	reasonHealthFailed          = "health_failed"
)

// dataRootHealthWindow is how long the host must stay healthy from the new roots before
// grace starts; the same figure as the host's engine (gate G2).
const dataRootHealthWindow = 30 * time.Minute

// dataRootDriveInterval is how often the gates are re-checked.
const dataRootDriveInterval = 30 * time.Second

// dataRootJobPrefix keeps the copy's progress apart from pool and locations jobs.
const dataRootJobPrefix = "dataroot:"

// defaultGraceHours and maxGraceHours bound the grace an apply may ask for.
const (
	defaultGraceHours = 24
	maxGraceHours     = 720
)

// Errors the apply route maps to codes.
var (
	ErrKeepSourceUnsupported = errors.New("the agent does not keep the source when it moves compute data")
	ErrDataRootMoveOpen      = errors.New("a data-root move is already open for this host")
	ErrInvalidGrace          = errors.New("grace hours must be between 0 and 720")
	ErrDataRootNotAnnounced  = errors.New("the host announced no data-root move to this root for compute")
)

// permDataRootMove is the host key a data-root move needs; this plugin consumes it.
const permDataRootMove = "data_root.move"

// DataRootApplyRequest is the body the host's move engine sends to apply, its delegateApply;
// GraceHours is this plugin's own optional addition, which the host never sets.
type DataRootApplyRequest struct {
	MoveID     string `json:"moveId"`
	ItemID     string `json:"itemId"`
	FromRoot   string `json:"fromRoot"`
	ToRoot     string `json:"toRoot"`
	GraceHours *int   `json:"graceHours,omitempty"`
	// RequestedBy is the operator the host calls as; the handler sets it, never the body.
	RequestedBy string `json:"-"`
}

// dataRootMove is one journal row.
type dataRootMove struct {
	ID, EnvironmentID, MoveID, State, DataRoot string
	From, To                                   RootsConfig
	StoppedGuests                              []string
	// StartedGuests are the stopped guests seen running again after the switch; one that
	// then crashes fails the health window, one the operator stops does not.
	StartedGuests            []string
	GraceHours               int
	SwitchedAt, HealthySince *time.Time
	HealthyAt, DeleteAfter   *time.Time
	Reason, Error            string
	// RequestedBy is the operator who applied the move; the purge is audited in their name.
	RequestedBy string
}

// DataRootMoveStatus is what the status route answers. State, Message and Progress are the
// host's DelegateStatus, which the move sheet shows; Message is a key in this plugin's bundle.
type DataRootMoveStatus struct {
	State         string     `json:"state"`
	Message       string     `json:"message,omitempty"`
	Progress      int        `json:"progress"`
	Phase         string     `json:"phase"`
	EnvironmentID string     `json:"environmentId"`
	MoveID        string     `json:"moveId,omitempty"`
	DataRoot      string     `json:"dataRoot,omitempty"`
	Reason        string     `json:"reason,omitempty"`
	Error         string     `json:"error,omitempty"`
	BytesMoved    int64      `json:"bytesMoved"`
	BytesTotal    int64      `json:"bytesTotal"`
	From          RootsView  `json:"from"`
	To            RootsView  `json:"to"`
	StoppedGuests []string   `json:"stoppedGuests"`
	GuestsToStart []string   `json:"guestsToStart"`
	GraceHours    int        `json:"graceHours"`
	SwitchedAt    *time.Time `json:"switchedAt,omitempty"`
	HealthySince  *time.Time `json:"healthySince,omitempty"`
	HealthUntil   *time.Time `json:"healthUntil,omitempty"`
	DeleteAfter   *time.Time `json:"deleteAfter,omitempty"`
	// SourceKept is true while the old copy is still on the host.
	SourceKept bool `json:"sourceKept"`
}

// RootsView is a RootsConfig as JSON; RootsConfig itself carries no tags.
type RootsView struct {
	VMRoot    string `json:"vmRoot,omitempty"`
	CTRoot    string `json:"ctRoot,omitempty"`
	ImageRoot string `json:"imageRoot,omitempty"`
}

// advanceDataRootMove applies one healthy-or-waiting sample in the health window; a failed or
// unreadable sample never reaches it. It reports whether the row changed.
func advanceDataRootMove(m dataRootMove, healthy bool, now time.Time) (dataRootMove, bool) {
	switch m.State {
	case moveSwitched:
		if !healthy {
			changed := m.HealthySince != nil
			m.HealthySince = nil
			return m, changed
		}
		if m.HealthySince == nil {
			since := now
			m.HealthySince = &since
			return m, true
		}
		if now.Sub(*m.HealthySince) < dataRootHealthWindow {
			return m, false
		}
		healthyAt := now
		deleteAfter := now.Add(time.Duration(m.GraceHours) * time.Hour)
		m.State, m.HealthyAt, m.DeleteAfter = moveGrace, &healthyAt, &deleteAfter
		return m, true
	}
	return m, false
}

// purgeDue reports whether a move in grace has waited it out, so its old copy may be purged.
func purgeDue(m dataRootMove, now time.Time) bool {
	return m.State == moveGrace && m.DeleteAfter != nil && !now.Before(*m.DeleteAfter)
}

// StartDataRootMove relocates the host's compute roots under root, keeping the source.
//
// Refused before anything moves when the agent does not confirm, on a plan, that it keeps
// the source: an older agent ignores the flag and deletes each file after copying it,
// which would skip every gate this journal exists for. Refused too unless the host announced
// this move, to this root, with compute ticked: the body alone never picks where data goes.
func (s *Service) StartDataRootMove(ctx context.Context, envID string, req DataRootApplyRequest) (DataRootMoveStatus, error) {
	if envID == "" {
		return DataRootMoveStatus{}, ErrNotFound
	}
	follow, err := s.dataRootRow(ctx, envID)
	if err != nil {
		return DataRootMoveStatus{}, err
	}
	root := strings.TrimSpace(req.ToRoot)
	if root == "" && follow != nil {
		root = follow.Path
	}
	if root == "" || !strings.HasPrefix(root, "/") || !validLocationPath(root) {
		return DataRootMoveStatus{}, ErrInvalidLocation
	}
	grace := defaultGraceHours
	if req.GraceHours != nil {
		grace = *req.GraceHours
	}
	if grace < 0 || grace > maxGraceHours {
		return DataRootMoveStatus{}, ErrInvalidGrace
	}
	if s.rpc == nil {
		return DataRootMoveStatus{}, ErrNotAgentEnv
	}
	// The host applies again whenever status reads pending, and after its own restart: the
	// same move answers what it already did rather than starting a second relocation.
	if req.MoveID != "" {
		if same, err := s.dataRootMoveFor(ctx, envID, req.MoveID); err != nil {
			return DataRootMoveStatus{}, err
		} else if same != nil {
			return s.statusOf(ctx, same), nil
		}
	}
	if open, err := s.latestDataRootMove(ctx, envID); err != nil {
		return DataRootMoveStatus{}, err
	} else if open != nil && slices.Contains([]string{moveCopying, moveSwitched, moveGrace, movePurging}, open.State) {
		return s.statusOf(ctx, open), ErrDataRootMoveOpen
	}
	if !announced(follow, root, req.MoveID) {
		return DataRootMoveStatus{}, ErrDataRootNotAnnounced
	}

	callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	current, err := s.rpc.ConfigureRoots(callCtx, envID, RootsConfig{})
	cancel()
	if err != nil {
		return DataRootMoveStatus{}, err
	}
	rooted := dataRootLocations(root)
	target := RootsConfig{VMRoot: rooted.VMPath, CTRoot: rooted.DiskPath, ImageRoot: rooted.ImagePath}
	move := dataRootMove{
		ID: xid.New().String(), EnvironmentID: envID, MoveID: req.MoveID, DataRoot: root,
		From: current, To: target, StoppedGuests: []string{}, StartedGuests: []string{}, GraceHours: grace,
	}
	move.RequestedBy = req.RequestedBy
	nextFollow := DataRootFollow{Path: root, PreviousRoot: follow.PreviousRoot, MoveID: req.MoveID, State: dataRootPendingMove}

	if len(locationMoves(current, target)) == 0 {
		move.State = moveDone
		nextFollow.State = dataRootNotApplied
		if err := s.saveDataRootRow(ctx, envID, nextFollow); err != nil {
			return DataRootMoveStatus{}, err
		}
		if err := s.insertDataRootMove(ctx, move); err != nil {
			return DataRootMoveStatus{}, err
		}
		if _, err := s.applyLocations(ctx, envID); err != nil {
			return DataRootMoveStatus{}, err
		}
		return s.statusOf(ctx, &move), nil
	}

	plan, keeps, err := s.rpc.PlanKeepSource(ctx, envID, MigrationRequest{
		Roots: target, VMFrom: current.VMRoot, CTFrom: current.CTRoot, ImageFrom: current.ImageRoot,
	})
	if err != nil {
		return DataRootMoveStatus{}, err
	}
	if !keeps {
		move.State, move.Reason = moveRefused, reasonKeepSourceUnsupported
		if err := s.insertDataRootMove(ctx, move); err != nil {
			return DataRootMoveStatus{}, err
		}
		s.recordAudit("plugin.compute.data_root.refused", map[string]any{
			"environmentId": envID, "moveId": req.MoveID, "reason": reasonKeepSourceUnsupported,
		})
		return s.statusOf(ctx, &move), ErrKeepSourceUnsupported
	}

	move.State = moveCopying
	if err := s.saveDataRootRow(ctx, envID, nextFollow); err != nil {
		return DataRootMoveStatus{}, err
	}
	if err := s.insertDataRootMove(ctx, move); err != nil {
		return DataRootMoveStatus{}, err
	}
	if err := s.migrations.start(dataRootJobPrefix+envID, plan.Bytes); err != nil {
		return DataRootMoveStatus{}, err
	}
	// goroutine lifecycle: bounded by migrationTimeout inside runDataRootMove, and every
	// exit writes the journal row's next state.
	go s.runDataRootMove(move)
	return s.statusOf(ctx, &move), nil
}

// announced reports whether the host's own event delegated a move to root to this plugin:
// the row is pending_move for that root and carries the same move id the apply names.
func announced(follow *DataRootFollow, root, moveID string) bool {
	if follow == nil || follow.State != dataRootPendingMove || follow.Path != root {
		return false
	}
	return follow.MoveID == moveID
}

// runDataRootMove copies with the source kept, then switches the roots. Any failure before
// the switch puts the old roots back; the source was never touched.
func (s *Service) runDataRootMove(move dataRootMove) {
	key := dataRootJobPrefix + move.EnvironmentID
	ctx, cancel := context.WithTimeout(context.Background(), migrationTimeout)
	defer cancel()

	finish := func(state string) {
		now := time.Now().UTC()
		s.migrations.update(key, func(job *PoolMoveStatus) {
			job.State, job.FinishedAt = state, &now
			if state == migrationDone {
				job.Percent, job.BytesMoved = 100, job.BytesTotal
			}
		})
	}
	rollback := func(err error) {
		move.Reason = reasonCopyFailed
		s.logger.Error("compute: data-root move failed", "env", move.EnvironmentID, "error", err)
		restoreCtx, restoreCancel := context.WithTimeout(context.Background(), 30*time.Second)
		if _, restoreErr := s.rpc.ConfigureRoots(restoreCtx, move.EnvironmentID, move.From); restoreErr != nil {
			s.logger.Error("compute: restoring the old roots failed", "env", move.EnvironmentID, "error", restoreErr)
		}
		restoreCancel()
		move.State, move.Error = moveRolledBack, hostErrorDetail(err)
		if err := s.updateDataRootMove(context.Background(), move); err != nil {
			s.logger.Error("compute: journaling the rollback failed", "env", move.EnvironmentID, "error", err)
		}
		finish(migrationFailed)
		s.recordAudit("plugin.compute.data_root.rolled_back", map[string]any{
			"environmentId": move.EnvironmentID, "moveId": move.MoveID, "error": move.Error,
		})
	}

	stopped, err := s.stopAllGuestsForMove(ctx, move.EnvironmentID)
	move.StoppedGuests = append([]string{}, stopped...)
	if err != nil {
		rollback(err)
		return
	}
	if err := s.updateDataRootMove(ctx, move); err != nil {
		rollback(err)
		return
	}

	watchCtx, stopWatch := context.WithCancel(ctx)
	go s.watchMoveProgress(watchCtx, move.EnvironmentID, key)
	result, err := s.rpc.MigrateRoots(ctx, move.EnvironmentID, MigrationRequest{
		Roots: move.To, KeepSource: true,
		VMFrom: move.From.VMRoot, CTFrom: move.From.CTRoot, ImageFrom: move.From.ImageRoot,
	})
	stopWatch()
	if err != nil {
		rollback(err)
		return
	}
	// The agent adopts the new roots even when items failed, so any failed item, or a reply
	// that does not say it completed, is a failed copy: the rollback puts the old roots back.
	if len(result.Failures) > 0 {
		rollback(fmt.Errorf("%s: %s", result.Failures[0].Path, result.Failures[0].Reason))
		return
	}
	if !result.Completed {
		rollback(errors.New("the agent did not report the copy as completed"))
		return
	}

	// The switch: the root decides from here, and the host takes the new roots.
	if err := s.setDataRootState(ctx, move.EnvironmentID, dataRootNotApplied, "", ""); err != nil {
		rollback(err)
		return
	}
	if _, err := s.applyLocations(ctx, move.EnvironmentID); err != nil {
		s.logger.Warn("compute: applying the switched roots failed", "env", move.EnvironmentID, "error", err)
	}
	now := time.Now().UTC()
	move.State, move.SwitchedAt = moveSwitched, &now
	if err := s.updateDataRootMove(ctx, move); err != nil {
		s.logger.Error("compute: journaling the switch failed", "env", move.EnvironmentID, "error", err)
	}
	finish(migrationDone)
	s.recordAudit("plugin.compute.data_root.switched", map[string]any{
		"environmentId": move.EnvironmentID, "moveId": move.MoveID, "dataRoot": move.DataRoot,
		"moved": len(result.Moved), "stoppedGuests": len(move.StoppedGuests),
	})
}

// guestsToStart lists the guests a move stopped that were never seen running again; one the
// operator started and later stopped, or deleted, is theirs to handle.
func (s *Service) guestsToStart(ctx context.Context, move dataRootMove) []string {
	if len(move.StoppedGuests) == 0 {
		return []string{}
	}
	guests, err := s.observeGuests(ctx, move.EnvironmentID, move.StoppedGuests...)
	if err != nil {
		s.logger.Warn("compute: listing the guests to start failed", "env", move.EnvironmentID, "error", err)
		return append([]string{}, move.StoppedGuests...)
	}
	out := []string{}
	for _, id := range move.StoppedGuests {
		if guest, ok := guests[id]; ok && !guest.up() && !slices.Contains(move.StartedGuests, id) {
			out = append(out, id)
		}
	}
	return out
}

// DriveDataRootMoves re-checks the gates of every open move once.
func (s *Service) DriveDataRootMoves(ctx context.Context, now time.Time) {
	if s.rpc == nil {
		return
	}
	moves, err := s.openDataRootMoves(ctx)
	if err != nil {
		s.logger.Warn("compute: reading open data-root moves failed", "error", err)
		return
	}
	for _, move := range moves {
		if move.State == moveGrace {
			if purgeDue(move, now.UTC()) {
				s.purgeOldCopy(ctx, move)
			}
			continue
		}
		sample, started := s.sampleDataRootHealth(ctx, move)
		startedChanged := !slices.Equal(started, move.StartedGuests)
		move.StartedGuests = started
		switch sample {
		case healthFailed:
			s.rollbackSwitched(ctx, move)
			continue
		case healthUnknown:
			// An unreadable sample keeps the phase and retries: it says nothing about the guests.
			if startedChanged {
				if err := s.updateDataRootMove(ctx, move); err != nil {
					s.logger.Error("compute: journaling started guests failed", "env", move.EnvironmentID, "error", err)
				}
			}
			continue
		}
		next, changed := advanceDataRootMove(move, sample == healthOK, now.UTC())
		if !changed && !startedChanged {
			continue
		}
		if err := s.updateDataRootMove(ctx, next); err != nil {
			s.logger.Error("compute: journaling a data-root gate failed", "env", move.EnvironmentID, "error", err)
			continue
		}
		if next.State != move.State {
			s.recordAudit("plugin.compute.data_root."+next.State, map[string]any{
				"environmentId": next.EnvironmentID, "moveId": next.MoveID, "reason": next.Reason,
			})
		}
	}
}

// RunDataRootDriver re-checks the gates until ctx ends. A move that was copying or purging when
// the process stopped is closed first: its agent call died with the process, and a delete is
// never resumed blindly.
func (s *Service) RunDataRootDriver(ctx context.Context) {
	if s.rpc == nil {
		return
	}
	if err := s.interruptCopyingMoves(ctx); err != nil {
		s.logger.Warn("compute: marking interrupted data-root moves failed", "error", err)
	}
	ticker := time.NewTicker(dataRootDriveInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.DriveDataRootMoves(ctx, now)
		}
	}
}

// DataRootMoveStatus answers the latest move for envID, idle when there was none.
func (s *Service) DataRootMoveStatus(ctx context.Context, envID string) DataRootMoveStatus {
	return s.DataRootMoveStatusFor(ctx, envID, "")
}

// DataRootMoveStatusFor answers the host's move moveID, or the latest move when moveID is
// empty. A move this plugin never journaled is pending, which is what makes the host apply.
func (s *Service) DataRootMoveStatusFor(ctx context.Context, envID, moveID string) DataRootMoveStatus {
	var (
		move *dataRootMove
		err  error
	)
	if moveID != "" {
		move, err = s.dataRootMoveFor(ctx, envID, moveID)
	} else {
		move, err = s.latestDataRootMove(ctx, envID)
	}
	if err != nil || move == nil {
		if err != nil {
			s.logger.Warn("compute: reading the data-root move failed", "env", envID, "error", err)
		}
		return DataRootMoveStatus{
			State: delegatePending, Phase: moveIdle, EnvironmentID: envID, MoveID: moveID,
			StoppedGuests: []string{}, GuestsToStart: []string{},
		}
	}
	return s.statusOf(ctx, move)
}

func (s *Service) statusOf(ctx context.Context, m *dataRootMove) DataRootMoveStatus {
	out := DataRootMoveStatus{
		Phase: m.State, EnvironmentID: m.EnvironmentID, MoveID: m.MoveID, DataRoot: m.DataRoot,
		Reason: m.Reason, Error: m.Error, GraceHours: m.GraceHours,
		From:          RootsView{VMRoot: m.From.VMRoot, CTRoot: m.From.CTRoot, ImageRoot: m.From.ImageRoot},
		To:            RootsView{VMRoot: m.To.VMRoot, CTRoot: m.To.CTRoot, ImageRoot: m.To.ImageRoot},
		StoppedGuests: append([]string{}, m.StoppedGuests...), GuestsToStart: []string{},
		SwitchedAt: m.SwitchedAt, HealthySince: m.HealthySince, DeleteAfter: m.DeleteAfter,
		SourceKept: slices.Contains([]string{moveSwitched, moveGrace, movePurging, moveKept}, m.State),
	}
	out.State, out.Message = delegateView(m)
	if m.HealthySince != nil {
		until := m.HealthySince.Add(dataRootHealthWindow)
		out.HealthUntil = &until
	}
	switch m.State {
	case moveCopying:
		if job, ok := s.migrations.get(dataRootJobPrefix + m.EnvironmentID); ok {
			out.Progress, out.BytesMoved, out.BytesTotal = job.Percent, job.BytesMoved, job.BytesTotal
		}
	case moveSwitched:
		if s.rpc != nil {
			out.GuestsToStart = s.guestsToStart(ctx, *m)
		}
		out.Progress = 100
		if len(out.GuestsToStart) > 0 {
			out.Message = phaseKey("guestsToStart")
		}
	case moveGrace, movePurging, movePurged, moveKept, moveDone:
		out.Progress = 100
	}
	return out
}

// delegateView maps a journal row onto the host's states. The item is done once the health
// window passed: from there the old copy is this plugin's to purge, as the host's own grace is.
func delegateView(m *dataRootMove) (state, message string) {
	switch m.State {
	case moveCopying:
		return delegateRunning, phaseKey(moveCopying)
	case moveSwitched:
		return delegateRunning, phaseKey("healthWindow")
	case moveGrace, movePurging, movePurged, moveDone:
		return delegateDone, phaseKey(m.State)
	case moveKept:
		return delegateDone, reasonKey(m.Reason)
	case moveRolledBack, moveRefused:
		return delegateFailed, reasonKey(m.Reason)
	}
	return delegatePending, ""
}

func phaseKey(phase string) string { return "dataRoot.move.phase." + phase }

func reasonKey(reason string) string {
	if reason == "" {
		reason = reasonCopyFailed
	}
	return "dataRoot.move.reason." + reason
}

// --- journal ---------------------------------------------------------------

const dataRootMoveColumns = `id, environment_id, COALESCE(move_id, ''), state, data_root,
	COALESCE(vm_from, ''), COALESCE(ct_from, ''), COALESCE(image_from, ''),
	COALESCE(vm_to, ''), COALESCE(ct_to, ''), COALESCE(image_to, ''), stopped_guests, grace_hours,
	COALESCE(switched_at, ''), COALESCE(healthy_since, ''), COALESCE(healthy_at, ''),
	COALESCE(delete_after, ''), COALESCE(reason, ''), COALESCE(error, ''), started_guests,
	COALESCE(requested_by, '')`

func (s *Service) insertDataRootMove(ctx context.Context, m dataRootMove) error {
	guests, err := json.Marshal(m.StoppedGuests)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err = s.db.Exec(ctx, `
		INSERT INTO plugin_addon_compute_data_root_moves
		       (id, environment_id, move_id, state, data_root, vm_from, ct_from, image_from,
		        vm_to, ct_to, image_to, stopped_guests, grace_hours, reason, error, requested_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.EnvironmentID, m.MoveID, m.State, m.DataRoot, m.From.VMRoot, m.From.CTRoot, m.From.ImageRoot,
		m.To.VMRoot, m.To.CTRoot, m.To.ImageRoot, string(guests), m.GraceHours, m.Reason, m.Error, m.RequestedBy, now, now)
	if err != nil {
		return fmt.Errorf("journaling the data-root move for %s: %w", m.EnvironmentID, err)
	}
	return nil
}

func (s *Service) updateDataRootMove(ctx context.Context, m dataRootMove) error {
	guests, err := json.Marshal(m.StoppedGuests)
	if err != nil {
		return err
	}
	started, err := json.Marshal(nonNil(m.StartedGuests))
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, `
		UPDATE plugin_addon_compute_data_root_moves
		   SET state = ?, stopped_guests = ?, started_guests = ?, switched_at = ?, healthy_since = ?,
		       healthy_at = ?, delete_after = ?, reason = ?, error = ?, updated_at = ?
		 WHERE id = ?`,
		m.State, string(guests), string(started), formatJournalTime(m.SwitchedAt), formatJournalTime(m.HealthySince),
		formatJournalTime(m.HealthyAt), formatJournalTime(m.DeleteAfter), m.Reason, m.Error,
		time.Now().UTC().Format(time.RFC3339), m.ID)
	if err != nil {
		return fmt.Errorf("journaling the data-root move for %s: %w", m.EnvironmentID, err)
	}
	return nil
}

func (s *Service) latestDataRootMove(ctx context.Context, envID string) (*dataRootMove, error) {
	moves, err := s.queryDataRootMoves(ctx, `SELECT `+dataRootMoveColumns+`
		  FROM plugin_addon_compute_data_root_moves
		 WHERE environment_id = ? ORDER BY created_at DESC, id DESC LIMIT 1`, envID)
	if err != nil || len(moves) == 0 {
		return nil, err
	}
	return &moves[0], nil
}

func (s *Service) dataRootMoveFor(ctx context.Context, envID, moveID string) (*dataRootMove, error) {
	moves, err := s.queryDataRootMoves(ctx, `SELECT `+dataRootMoveColumns+`
		  FROM plugin_addon_compute_data_root_moves
		 WHERE environment_id = ? AND move_id = ? ORDER BY created_at DESC, id DESC LIMIT 1`, envID, moveID)
	if err != nil || len(moves) == 0 {
		return nil, err
	}
	return &moves[0], nil
}

func (s *Service) openDataRootMoves(ctx context.Context) ([]dataRootMove, error) {
	return s.queryDataRootMoves(ctx, `SELECT `+dataRootMoveColumns+`
		  FROM plugin_addon_compute_data_root_moves
		 WHERE state IN (?, ?) ORDER BY created_at LIMIT ?`, moveSwitched, moveGrace, maxRows)
}

func (s *Service) interruptCopyingMoves(ctx context.Context) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.Exec(ctx, `
		UPDATE plugin_addon_compute_data_root_moves
		   SET state = ?, reason = ?, updated_at = ?
		 WHERE state = ?`, moveRolledBack, reasonInterrupted, now, moveCopying)
	if err != nil {
		return fmt.Errorf("marking interrupted data-root moves: %w", err)
	}
	// A purge cut off mid-way is left for the operator: the agent's record says how far it got.
	_, err = s.db.Exec(ctx, `
		UPDATE plugin_addon_compute_data_root_moves
		   SET state = ?, reason = ?, updated_at = ?
		 WHERE state = ?`, moveKept, reasonPurgeInterrupted, now, movePurging)
	if err != nil {
		return fmt.Errorf("marking interrupted data-root purges: %w", err)
	}
	return nil
}

func (s *Service) queryDataRootMoves(ctx context.Context, query string, args ...any) ([]dataRootMove, error) {
	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("reading data-root moves: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []dataRootMove
	for rows.Next() {
		var (
			m                                       dataRootMove
			guests, started                         string
			switched, since, healthyAt, deleteAfter string
		)
		if err := rows.Scan(&m.ID, &m.EnvironmentID, &m.MoveID, &m.State, &m.DataRoot,
			&m.From.VMRoot, &m.From.CTRoot, &m.From.ImageRoot, &m.To.VMRoot, &m.To.CTRoot, &m.To.ImageRoot,
			&guests, &m.GraceHours, &switched, &since, &healthyAt, &deleteAfter, &m.Reason, &m.Error, &started, &m.RequestedBy); err != nil {
			return nil, fmt.Errorf("scanning data-root moves: %w", err)
		}
		if err := json.Unmarshal([]byte(guests), &m.StoppedGuests); err != nil {
			m.StoppedGuests = []string{}
		}
		if err := json.Unmarshal([]byte(started), &m.StartedGuests); err != nil || m.StartedGuests == nil {
			m.StartedGuests = []string{}
		}
		m.SwitchedAt, m.HealthySince = parseJournalTime(switched), parseJournalTime(since)
		m.HealthyAt, m.DeleteAfter = parseJournalTime(healthyAt), parseJournalTime(deleteAfter)
		out = append(out, m)
	}
	return out, rows.Err()
}

func formatJournalTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func parseJournalTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return nil
	}
	return &t
}

// --- handlers --------------------------------------------------------------

// HandleDataRootApply serves POST /api/compute/data-root/apply?env=.
//
// Called in-process by the host's move engine as the operator who started the move; the
// manifest gates it on compute.manage and audits it at warning, because it moves guest data.
// The global data_root.move is checked here as well, as addon-podman does, so the route is
// never a side door around the move's own gates; grace is the host's, never the body's.
func (h *Handler) HandleDataRootApply(w http.ResponseWriter, r *http.Request) {
	userID, authed := requireUser(r)
	if !authed {
		fail(w, r, http.StatusUnauthorized, codeUnauthorized)
		return
	}
	envID := r.URL.Query().Get("env")
	if envID == "" {
		fail(w, r, http.StatusBadRequest, codeBadRequest)
		return
	}
	if !h.requireDataRootMove(w, r, userID, envID) {
		return
	}
	var req DataRootApplyRequest
	if err := decode(r, &req); err != nil {
		failErr(w, r, http.StatusBadRequest, codeBadRequest, err)
		return
	}
	if req.GraceHours != nil {
		fail(w, r, http.StatusBadRequest, codeBadRequest)
		return
	}
	req.RequestedBy = userID
	status, err := h.svc.StartDataRootMove(r.Context(), envID, req)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidLocation):
			failErr(w, r, http.StatusBadRequest, codeInvalidPath, err)
		case errors.Is(err, ErrInvalidGrace):
			failErr(w, r, http.StatusBadRequest, codeBadRequest, err)
		case errors.Is(err, ErrDataRootNotAnnounced):
			failErr(w, r, http.StatusConflict, codeDataRootNotAnnounced, err)
		case errors.Is(err, ErrKeepSourceUnsupported):
			failWithData(w, r, http.StatusConflict, codeKeepSourceUnsupported, "", err, status)
		case errors.Is(err, ErrDataRootMoveOpen):
			failWithData(w, r, http.StatusConflict, codeDataRootMoveOpen, "", err, status)
		default:
			httpStatus, code, detail := h.classify("data_root.apply", err)
			failWithData(w, r, httpStatus, code, detail, err, status)
		}
		return
	}
	h.emit(userID, "plugin.compute.data_root.applying", map[string]any{
		"environmentId": envID, "moveId": req.MoveID, "dataRoot": status.DataRoot,
	})
	ok(w, status)
}

// HandleDataRootStatus serves GET /api/compute/data-root/status?env=&moveId=&itemId=; the item
// id is the host's and needs no lookup, because this plugin runs one move per environment.
func (h *Handler) HandleDataRootStatus(w http.ResponseWriter, r *http.Request) {
	if _, authed := requireUser(r); !authed {
		fail(w, r, http.StatusUnauthorized, codeUnauthorized)
		return
	}
	query := r.URL.Query()
	envID := query.Get("env")
	if envID == "" {
		fail(w, r, http.StatusBadRequest, codeBadRequest)
		return
	}
	ok(w, h.svc.DataRootMoveStatusFor(r.Context(), envID, query.Get("moveId")))
}

// requireDataRootMove refuses a caller without the global data_root.move, writing the refusal
// itself. A missing RBAC handle or a failed lookup refuses too: neither is evidence of a grant.
func (h *Handler) requireDataRootMove(w http.ResponseWriter, r *http.Request, userID, envID string) bool {
	if h.perms == nil {
		failWithData(w, r, http.StatusForbidden, codeDataRootForbidden, "", nil, permissionRefusal{Permission: permDataRootMove})
		return false
	}
	allowed, err := h.perms.HasPermission(userID, "", permDataRootMove)
	if err != nil {
		h.logger.Error("compute: permission check failed", "env", envID, "permission", permDataRootMove, "error", err)
		failErr(w, r, http.StatusInternalServerError, codePermissionCheck, err)
		return false
	}
	if !allowed {
		failWithData(w, r, http.StatusForbidden, codeDataRootForbidden, "", nil, permissionRefusal{Permission: permDataRootMove})
	}
	return allowed
}

// permissionRefusal names the key a refused caller lacks, the shape the host's refusals use.
type permissionRefusal struct {
	Permission string `json:"permission"`
}
