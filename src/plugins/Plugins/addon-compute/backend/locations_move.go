// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Moving a host's storage locations together with their data.
//
// Saving a new location only decides where the next guest is written; the
// files already on the host stay behind. This is the other choice the operator
// gets: plan what a save would move, then move it, with the same job tracking
// a pool move uses. The agent moves the trees, repoints the rows through guest
// events and adopts the new roots; the override row is stored here last.

// locationsJobPrefix keeps a host's locations job apart from pool jobs in the
// shared tracker. Pool ids are xids, which never contain a colon.
const locationsJobPrefix = "locations:"

// ErrDataRootActive refuses a per-host locations move while the environment's data root
// decides where compute data lives: the root would win again at the next apply.
var ErrDataRootActive = errors.New("the environment's data root decides the compute locations")

// LocationMove is one root a save would relocate.
type LocationMove struct {
	Kind string `json:"kind"`
	From string `json:"from"`
	To   string `json:"to"`
}

// LocationsMovePlan is what saving these locations would move, answered before
// anything moves so the operator confirms a real number.
type LocationsMovePlan struct {
	EnvironmentID string         `json:"environmentId"`
	Moves         []LocationMove `json:"moves"`
	Entries       int            `json:"entries"`
	Bytes         int64          `json:"bytes"`
	// RunningGuests must be stopped first, listed by id so the operator can
	// consent to specific guests rather than to a count.
	RunningGuests []string `json:"runningGuests"`
}

// locationMoves lists the roots whose path changes between current and target.
// A root with no path on either side has nothing to move from or to.
func locationMoves(current, target RootsConfig) []LocationMove {
	pairs := []LocationMove{
		{Kind: "vm", From: current.VMRoot, To: target.VMRoot},
		{Kind: "ct", From: current.CTRoot, To: target.CTRoot},
		{Kind: "image", From: current.ImageRoot, To: target.ImageRoot},
	}
	out := make([]LocationMove, 0, len(pairs))
	for _, pair := range pairs {
		if pair.From == "" || pair.To == "" || pair.From == pair.To {
			continue
		}
		out = append(out, pair)
	}
	return out
}

// targetRoots resolves what the host would use once in is stored. An empty
// field inherits the global row, and failing that keeps what is in force, because
// the agent leaves a root it is not given where it is.
func targetRoots(in, global Locations, current RootsConfig) RootsConfig {
	inForce := Locations{VMPath: current.VMRoot, DiskPath: current.CTRoot, ImagePath: current.ImageRoot}
	effective := resolve("", in, global, inForce, "")
	return RootsConfig{VMRoot: effective.VMPath, CTRoot: effective.DiskPath, ImageRoot: effective.ImagePath}
}

func normalizeLocations(in Locations) (Locations, error) {
	in.VMPath = strings.TrimSpace(in.VMPath)
	in.DiskPath = strings.TrimSpace(in.DiskPath)
	in.ImagePath = strings.TrimSpace(in.ImagePath)
	return in, in.Validate()
}

// locationsMoveRoots reads what the host uses now and what it would use after in.
func (s *Service) locationsMoveRoots(ctx context.Context, envID string, in Locations) (RootsConfig, RootsConfig, error) {
	if envID == "" {
		return RootsConfig{}, RootsConfig{}, ErrNotFound
	}
	if s.rpc == nil {
		return RootsConfig{}, RootsConfig{}, ErrNotAgentEnv
	}
	global, err := s.locationRow(ctx, globalLocationScope)
	if err != nil {
		return RootsConfig{}, RootsConfig{}, err
	}
	callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	// An empty RootsConfig changes nothing and answers with what is in force.
	current, err := s.rpc.ConfigureRoots(callCtx, envID, RootsConfig{})
	if err != nil {
		return RootsConfig{}, RootsConfig{}, err
	}
	return current, targetRoots(in, global, current), nil
}

// PlanLocationsMove reports what saving in on envID would move.
func (s *Service) PlanLocationsMove(ctx context.Context, envID string, in Locations) (LocationsMovePlan, error) {
	plan := LocationsMovePlan{EnvironmentID: envID, Moves: []LocationMove{}, RunningGuests: []string{}}
	in, err := normalizeLocations(in)
	if err != nil {
		return plan, err
	}
	current, target, err := s.locationsMoveRoots(ctx, envID, in)
	if err != nil {
		return plan, err
	}
	plan.Moves = locationMoves(current, target)
	if len(plan.Moves) == 0 {
		return plan, nil
	}

	result, err := s.rpc.MigrateRoots(ctx, envID, MigrationRequest{
		Plan: true, Roots: target,
		VMFrom: current.VMRoot, CTFrom: current.CTRoot, ImageFrom: current.ImageRoot,
	})
	if err != nil {
		return plan, err
	}
	plan.Entries = result.Entries
	plan.Bytes = result.Bytes
	if running := s.runningGuests(ctx, envID); running != nil {
		plan.RunningGuests = running
	}
	return plan, nil
}

// StartLocationsMove stops the host's guests, moves its data to in and stores in.
//
// Returns as soon as the job is registered; the operator watches it through
// LocationsMoveStatus. With nothing to move it is a plain save.
func (s *Service) StartLocationsMove(ctx context.Context, envID string, in Locations) (PoolMoveStatus, error) {
	key := locationsJobPrefix + envID
	in, err := normalizeLocations(in)
	if err != nil {
		return PoolMoveStatus{}, err
	}
	if envID != "" {
		follow, err := s.dataRootRow(ctx, envID)
		if err != nil {
			return PoolMoveStatus{}, err
		}
		// A pending delegated move is active too: its own relocation is already under way.
		if follow != nil && follow.State != dataRootRolledBack {
			return PoolMoveStatus{}, ErrDataRootActive
		}
	}
	current, target, err := s.locationsMoveRoots(ctx, envID, in)
	if err != nil {
		return PoolMoveStatus{}, err
	}
	moves := locationMoves(current, target)
	if len(moves) == 0 {
		if _, err := s.SaveLocations(ctx, envID, in); err != nil {
			return PoolMoveStatus{}, err
		}
		return PoolMoveStatus{PoolID: key, State: migrationDone, Percent: 100}, nil
	}

	plan, err := s.PlanLocationsMove(ctx, envID, in)
	if err != nil {
		return PoolMoveStatus{}, err
	}
	if err := s.migrations.start(key, plan.Bytes); err != nil {
		return PoolMoveStatus{}, err
	}

	// goroutine lifecycle: bounded by migrationTimeout inside runLocationsMove,
	// and every exit records the job's final state.
	go s.runLocationsMove(envID, in, current, target)
	status, _ := s.migrations.get(key)
	return status, nil
}

// LocationsMoveStatus is the in-flight or last-finished locations job for envID.
func (s *Service) LocationsMoveStatus(envID string) PoolMoveStatus {
	status, _ := s.migrations.get(locationsJobPrefix + envID)
	return status
}

// runLocationsMove is the job body. The override row is written only after the
// host reports the move, so a failed move leaves the stored locations matching
// where the data still is.
func (s *Service) runLocationsMove(envID string, in Locations, current, target RootsConfig) {
	key := locationsJobPrefix + envID
	ctx, cancel := context.WithTimeout(context.Background(), migrationTimeout)
	defer cancel()

	fail := func(err error) {
		now := time.Now().UTC()
		s.migrations.update(key, func(job *PoolMoveStatus) {
			job.State = migrationFailed
			job.Error = hostErrorDetail(err)
			job.FinishedAt = &now
		})
		s.logger.Error("compute: moving storage locations failed", "env", envID, "error", err)
		s.recordAudit("plugin.compute.locations.move_failed", map[string]any{
			"environmentId": envID, "error": err.Error(),
		})
	}

	stopped, err := s.stopGuestsForMove(ctx, envID)
	if err != nil {
		fail(err)
		return
	}

	watchCtx, stopWatch := context.WithCancel(ctx)
	go s.watchMoveProgress(watchCtx, envID, key)

	result, err := s.rpc.MigrateRoots(ctx, envID, MigrationRequest{
		Roots:  target,
		VMFrom: current.VMRoot, CTFrom: current.CTRoot, ImageFrom: current.ImageRoot,
	})
	stopWatch()
	if err != nil {
		fail(err)
		return
	}

	if err := s.upsertLocations(ctx, envID, in); err != nil {
		fail(fmt.Errorf("recording the host's new locations: %w", err))
		return
	}

	now := time.Now().UTC()
	failures := make([]string, 0, len(result.Failures))
	for _, failure := range result.Failures {
		failures = append(failures, failure.Path+": "+failure.Reason)
	}
	s.migrations.update(key, func(job *PoolMoveStatus) {
		job.State = migrationDone
		job.Percent = 100
		job.BytesMoved = job.BytesTotal
		job.Moved = len(result.Moved)
		job.Failures = failures
		job.StoppedGuests = stopped
		job.FinishedAt = &now
	})
	s.recordAudit("plugin.compute.locations.moved", map[string]any{
		"environmentId": envID,
		"vmRoot":        target.VMRoot, "ctRoot": target.CTRoot, "imageRoot": target.ImageRoot,
		"moved": len(result.Moved), "failures": len(failures), "stoppedGuests": len(stopped),
	})
}
