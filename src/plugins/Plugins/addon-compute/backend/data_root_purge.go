// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Reasons a purge or a purge that could not run leaves on a kept move; each is a
// dataRoot.move.reason key in the compute bundle.
const (
	reasonPurgeRefused       = "purge_refused"
	reasonPurgeFailed        = "purge_failed"
	reasonPurgeInterrupted   = "purge_interrupted"
	reasonPurgeAgentOutdated = "purge_agent_outdated"
)

// purgeRefusalReasons are the agent's purge refusal codes that keep their own reason. Any
// other refusal, a move-engine code such as symlink_in_path, ends as purge_refused with the
// code kept in the error, so nothing the agent said is lost.
var purgeRefusalReasons = []string{
	"purge_not_kept", "purge_overlaps_current", "purge_referenced", "purge_in_use", "old_copy_changed",
}

// healthSample is one reading of gate G2 for compute.
type healthSample int

const (
	// healthUnknown: the roots or the guests could not be read; it neither counts nor fails.
	healthUnknown healthSample = iota
	// healthWaiting: a guest the move stopped has not been started from the new location yet.
	healthWaiting
	healthOK
	// healthFailed: the roots left the new location, or a guest that ran from it stopped.
	healthFailed
)

// sampleDataRootHealth reads the roots in force and the running guests once, and returns the
// stopped guests seen running since the switch.
func (s *Service) sampleDataRootHealth(ctx context.Context, move dataRootMove) (healthSample, []string) {
	started := nonNil(append([]string{}, move.StartedGuests...))
	callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	roots, err := s.rpc.ConfigureRoots(callCtx, move.EnvironmentID, RootsConfig{})
	cancel()
	if err != nil {
		s.logger.Warn("compute: reading the roots for the health window failed", "env", move.EnvironmentID, "error", err)
		return healthUnknown, started
	}
	running, err := s.runningGuestsChecked(ctx, move.EnvironmentID)
	if err != nil {
		s.logger.Warn("compute: reading the guests for the health window failed", "env", move.EnvironmentID, "error", err)
		return healthUnknown, started
	}
	if roots != move.To {
		return healthFailed, started
	}
	for _, id := range move.StoppedGuests {
		if slices.Contains(running, id) && !slices.Contains(started, id) {
			started = append(started, id)
		}
	}
	for _, id := range started {
		if !slices.Contains(running, id) {
			return healthFailed, started
		}
	}
	if len(started) < len(move.StoppedGuests) {
		return healthWaiting, started
	}
	return healthOK, started
}

// runningGuestsChecked is runningGuests with its failure kept: the health window must tell
// "no guest runs" from "the agent did not answer".
func (s *Service) runningGuestsChecked(ctx context.Context, envID string) ([]string, error) {
	raw, err := s.rpc.send(ctx, envID, msgVMQuery, []byte(`{}`))
	if err != nil {
		return nil, err
	}
	var reply agentVMStates
	if err := json.Unmarshal(raw, &reply); err != nil {
		return nil, fmt.Errorf("decoding the guest states: %w", err)
	}
	out := make([]string, 0, len(reply.States))
	for _, state := range reply.States {
		if strings.EqualFold(state.State, "running") || strings.EqualFold(state.State, "paused") {
			out = append(out, state.VMID)
		}
	}
	return out, nil
}

// rollbackSwitched puts the roots back on the source the move kept, after a failed health
// window. Writes made at the new location since the switch are left behind there (CEO
// decision 4). A step that fails leaves the move switched, so the next sample retries it.
func (s *Service) rollbackSwitched(ctx context.Context, move dataRootMove) {
	env := move.EnvironmentID
	stopped, err := s.stopGuestsForMove(ctx, env)
	if err != nil {
		s.logger.Error("compute: stopping guests for the rollback failed", "env", env, "error", err)
		return
	}
	callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	_, err = s.rpc.ConfigureRoots(callCtx, env, move.From)
	cancel()
	if err != nil {
		s.logger.Error("compute: switching the roots back failed", "env", env, "error", err)
		move.Error = hostErrorDetail(err)
		if jerr := s.updateDataRootMove(ctx, move); jerr != nil {
			s.logger.Error("compute: journaling the failed rollback failed", "env", env, "error", jerr)
		}
		return
	}
	if err := s.setDataRootState(ctx, env, dataRootRolledBack, reasonHealthFailed, ""); err != nil {
		s.logger.Error("compute: recording the rolled-back root failed", "env", env, "error", err)
	}
	move.State, move.Reason, move.Error = moveRolledBack, reasonHealthFailed, ""
	move.HealthySince, move.StoppedGuests, move.StartedGuests = nil, nonNil(stopped), []string{}
	if err := s.updateDataRootMove(ctx, move); err != nil {
		s.logger.Error("compute: journaling the rollback failed", "env", env, "error", err)
	}
	s.recordAudit("plugin.compute.data_root.rolled_back", map[string]any{
		"environmentId": env, "moveId": move.MoveID, "reason": reasonHealthFailed, "stoppedGuests": len(stopped),
	})
}

// purgeOldCopy deletes the locations the move copied from, once grace is over. Every location
// is planned first, so a refusal stops it before anything is removed; a refusal or an unclear
// failure afterwards keeps the rest for the operator and is never retried on its own.
func (s *Service) purgeOldCopy(ctx context.Context, move dataRootMove) {
	paths := []string{}
	for _, pair := range locationMoves(move.From, move.To) {
		if !slices.Contains(paths, pair.From) {
			paths = append(paths, pair.From)
		}
	}
	for _, path := range paths {
		out, err := s.rpc.PurgeOldLocation(ctx, move.EnvironmentID, path, true)
		if err == nil {
			continue
		}
		if out.Refusal == "" && slices.Contains([]string{rpcAgentOffline, rpcNotAgentEnv, rpcUplinkBusy}, agentRPCCode(err)) {
			// Never sent, so nothing happened: grace simply lasts until the agent is back.
			s.logger.Warn("compute: purge plan deferred", "env", move.EnvironmentID, "error", err)
			return
		}
		s.keepOldCopy(ctx, move, out, err)
		return
	}

	// Written before the first unlink, so a process that dies mid-purge still left a row
	// saying a delete began, whose, and where.
	s.recordAuditAs(move.RequestedBy, "warning", "plugin.compute.data_root.purging", purgeAuditFields(move, paths))
	move.State = movePurging
	if err := s.updateDataRootMove(ctx, move); err != nil {
		s.logger.Error("compute: journaling the purge failed", "env", move.EnvironmentID, "error", err)
		return
	}
	for _, path := range paths {
		out, err := s.rpc.PurgeOldLocation(ctx, move.EnvironmentID, path, false)
		if err == nil && !out.Completed {
			err = fmt.Errorf("the agent did not finish purging %s", path)
		}
		if err != nil {
			s.keepOldCopy(ctx, move, out, err)
			return
		}
	}
	move.State, move.Reason, move.Error = movePurged, "", ""
	if err := s.updateDataRootMove(ctx, move); err != nil {
		s.logger.Error("compute: journaling the purge failed", "env", move.EnvironmentID, "error", err)
	}
	s.recordAuditAs(move.RequestedBy, "warning", "plugin.compute.data_root.purged", purgeAuditFields(move, paths))
}

// purgeAuditFields names the move and the exact locations a purge deletes.
func purgeAuditFields(move dataRootMove, paths []string) map[string]any {
	return map[string]any{
		"entity_type": "compute_locations", "entity_id": move.MoveID, "environment_id": move.EnvironmentID,
		"environmentId": move.EnvironmentID, "moveId": move.MoveID, "paths": append([]string{}, paths...),
	}
}

// keepOldCopy ends a move kept, with the reason the purge could not run.
func (s *Service) keepOldCopy(ctx context.Context, move dataRootMove, out agentPurge, err error) {
	reason, detail := purgeReason(out, err)
	s.logger.Warn("compute: old copy kept", "env", move.EnvironmentID, "path", out.Path, "reason", reason, "error", err)
	move.State, move.Reason, move.Error = moveKept, reason, detail
	if jerr := s.updateDataRootMove(ctx, move); jerr != nil {
		s.logger.Error("compute: journaling the kept copy failed", "env", move.EnvironmentID, "error", jerr)
	}
	fields := purgeAuditFields(move, []string{out.Path})
	fields["reason"], fields["path"] = reason, out.Path
	s.recordAuditAs(move.RequestedBy, "warning", "plugin.compute.data_root.kept", fields)
}

// purgeReason maps a purge answer to the reason the kept move carries, and the words for its error.
func purgeReason(out agentPurge, err error) (reason, detail string) {
	switch {
	case out.Refusal != "":
		detail = strings.Join(append([]string{out.Path}, out.Detail...), "; ")
		if slices.Contains(purgeRefusalReasons, out.Refusal) {
			return out.Refusal, detail
		}
		return reasonPurgeRefused, out.Refusal + ": " + detail
	case agentRPCCode(err) == rpcAgentOutdated:
		return reasonPurgeAgentOutdated, hostErrorDetail(err)
	case err != nil:
		return reasonPurgeFailed, hostErrorDetail(err)
	}
	return reasonPurgeFailed, ""
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}
