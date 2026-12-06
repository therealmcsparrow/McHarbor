// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// eventDataRootChanged is the host event that carries an environment's new data root. It
// is listed under the hook-subscriber capability in plugin.yaml, or the host refuses it.
const eventDataRootChanged = "environment.data_root_changed"

// hookBudget bounds one event's work: a read of the guests and one roots push.
const hookBudget = 2 * time.Minute

// dataRootChanged is the event as the host serialises it; delegated is never null.
type dataRootChanged struct {
	EnvironmentID string   `json:"environmentId"`
	DataRoot      string   `json:"dataRoot"`
	PreviousRoot  string   `json:"previousRoot"`
	MoveID        string   `json:"moveId"`
	Reason        string   `json:"reason"`
	Delegated     []string `json:"delegated"`
}

// SubscribeHooks follows the environment's data root. The loader asserts it after Init,
// and delivers on this plugin's own queue, so a slow agent delays only compute.
func (p *ComputePlugin) SubscribeHooks(subscribe func(event string, handler func(payload []byte)) error) error {
	return subscribe(eventDataRootChanged, func(payload []byte) {
		if p.svc == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), hookBudget)
		defer cancel()
		p.svc.FollowDataRoot(ctx, payload, p.manifest.Slug)
	})
}

// eventReasonReplay marks an event the host re-sends at boot and on every plugin load. It
// repeats the host's current root and carries no move, so it never knows what compute did.
const eventReasonReplay = "replay"

// openMoveStates are the journal states in which a compute move still owns the roots.
var openMoveStates = []string{moveCopying, moveSwitched, moveGrace, movePurging}

// FollowDataRoot stores an environment's data root and applies the compute locations
// under it, unless this plugin is the move's delegate: then the move switches the roots
// once the data is there, and applying them now would point guests at an empty folder.
//
// A row whose data still lives at the old locations (pending, rolled back, move required) is
// changed only by a non-replay event naming a new root, never while a compute move is open,
// and a root compute was not moved to is applied only when compute keeps nothing where it is.
func (s *Service) FollowDataRoot(ctx context.Context, payload []byte, slug string) {
	var event dataRootChanged
	if err := json.Unmarshal(payload, &event); err != nil {
		s.logger.Warn("compute: unreadable data root event", "error", err)
		return
	}
	envID := strings.TrimSpace(event.EnvironmentID)
	root := strings.TrimSpace(event.DataRoot)
	if envID == "" || (root != "" && (!strings.HasPrefix(root, "/") || !validLocationPath(root))) {
		s.logger.Warn("compute: data root event refused", "env", envID)
		return
	}
	existing, err := s.dataRootRow(ctx, envID)
	if err != nil {
		s.logger.Error("compute: reading the data root failed", "env", envID, "error", err)
		return
	}
	latest, err := s.latestDataRootMove(ctx, envID)
	if err != nil {
		s.logger.Error("compute: reading the data-root journal failed", "env", envID, "error", err)
		return
	}
	open := latest != nil && slices.Contains(openMoveStates, latest.State)

	if root != "" && slices.Contains(event.Delegated, slug) {
		s.followDelegated(ctx, envID, root, event, latest, open)
		return
	}
	if open {
		s.logger.Info("compute: data root event left for the open compute move", "env", envID, "reason", event.Reason)
		return
	}
	if event.Reason == eventReasonReplay {
		if existing != nil && heldFollowState(existing.State) {
			return
		}
		if latest != nil && latest.State == moveRolledBack && latest.DataRoot == root {
			return
		}
	} else if existing != nil && heldFollowState(existing.State) && existing.Path == root {
		return
	}

	if root == "" {
		if existing != nil && activeDataRoot(existing) != "" {
			held, err := s.clearWouldStrand(ctx, envID)
			if err != nil || held {
				// The root keeps deciding: re-rooting to the lower tier would leave the guests'
				// disks and the images under it, where compute no longer looks.
				if err != nil {
					s.logger.Warn("compute: reading what compute keeps failed", "env", envID, "error", err)
				}
				if err := s.setDataRootState(ctx, envID, dataRootNotApplied, reasonRootCleared, ""); err != nil {
					s.logger.Error("compute: recording the cleared root failed", "env", envID, "error", err)
				}
				return
			}
		}
		if err := s.removeDataRootRow(ctx, envID); err != nil {
			s.logger.Error("compute: forgetting the data root failed", "env", envID, "error", err)
			return
		}
		if _, err := s.applyLocations(ctx, envID); err != nil {
			s.logger.Warn("compute: applying locations after a cleared root failed", "env", envID, "error", err)
		}
		return
	}

	row := DataRootFollow{Path: root, PreviousRoot: event.PreviousRoot, MoveID: event.MoveID, State: dataRootNotApplied}
	rooted := dataRootLocations(root)
	target := RootsConfig{VMRoot: rooted.VMPath, CTRoot: rooted.DiskPath, ImageRoot: rooted.ImagePath}
	switch held, err := s.computeHoldsData(ctx, envID, target); {
	case err != nil:
		s.logger.Warn("compute: reading what compute keeps failed", "env", envID, "error", err)
		row.Reason, row.LastError = reasonAgentRefused, hostErrorDetail(err)
	case held:
		row.State = dataRootMoveRequired
	}
	if err := s.saveDataRootRow(ctx, envID, row); err != nil {
		s.logger.Error("compute: storing the data root failed", "env", envID, "error", err)
		return
	}
	if row.State != dataRootNotApplied || row.Reason != "" {
		return
	}
	if _, err := s.applyLocations(ctx, envID); err != nil {
		s.logger.Warn("compute: applying the data root failed", "env", envID, "error", err)
	}
}

// followDelegated records a move the host handed to this plugin. The host publishes the event
// when the move starts, so the row waits for this plugin's own switch; an event for a move
// already past copying, or one while another compute move is open, leaves the journal deciding.
func (s *Service) followDelegated(ctx context.Context, envID, root string, event dataRootChanged, latest *dataRootMove, open bool) {
	if event.MoveID != "" {
		move, err := s.dataRootMoveFor(ctx, envID, event.MoveID)
		if err != nil {
			s.logger.Error("compute: reading the delegated move failed", "env", envID, "error", err)
			return
		}
		if move != nil && move.State != moveCopying {
			return
		}
	}
	if open && latest.MoveID != event.MoveID {
		s.logger.Warn("compute: a delegated move arrived while another is open", "env", envID, "moveId", event.MoveID)
		return
	}
	row := DataRootFollow{Path: root, PreviousRoot: event.PreviousRoot, MoveID: event.MoveID, State: dataRootPendingMove}
	if err := s.saveDataRootRow(ctx, envID, row); err != nil {
		s.logger.Error("compute: storing the data root failed", "env", envID, "error", err)
	}
}

// clearWouldStrand reports whether dropping the root, so the lower tier decides again, would
// leave guests or images behind under the data-root locations.
func (s *Service) clearWouldStrand(ctx context.Context, envID string) (bool, error) {
	stored, err := s.locationRow(ctx, envID)
	if err != nil {
		return false, err
	}
	global, err := s.locationRow(ctx, globalLocationScope)
	if err != nil {
		return false, err
	}
	lower := resolve("", stored, global, s.agentDefaults(ctx, envID), envID)
	return s.computeHoldsData(ctx, envID, RootsConfig{VMRoot: lower.VMPath, CTRoot: lower.DiskPath, ImageRoot: lower.ImagePath})
}

// computeHoldsData reports whether moving the compute roots to target would move anything:
// guests, running or stopped, or images at the locations in force. An unreadable answer is an
// error, so the caller does not re-root blind.
func (s *Service) computeHoldsData(ctx context.Context, envID string, target RootsConfig) (bool, error) {
	if s.rpc == nil {
		return false, nil
	}
	callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	current, err := s.rpc.ConfigureRoots(callCtx, envID, RootsConfig{})
	cancel()
	if err != nil {
		return false, err
	}
	if len(locationMoves(current, target)) == 0 {
		return false, nil
	}
	callCtx, cancel = context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	plan, err := s.rpc.MigrateRoots(callCtx, envID, MigrationRequest{
		Plan: true, Roots: target, VMFrom: current.VMRoot, CTFrom: current.CTRoot, ImageFrom: current.ImageRoot,
	})
	if err != nil {
		return false, err
	}
	return plan.Entries > 0 || plan.Bytes > 0, nil
}
