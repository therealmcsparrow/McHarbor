// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// The guest kinds a data-root move stops and watches. Both live under the compute roots, so
// both must be down while the roots are copied.
const (
	guestKindVM = "vm"
	guestKindCT = "ct"
)

// Guest lifecycle messages for system containers; their meaning belongs to addon-lxc, which
// owns the guests, exactly as vm_query and vm_shutdown belong to addon-kvm.
const (
	msgCTQuery    = "ct_query"
	msgCTShutdown = "ct_shutdown"
)

// guestObservation is one guest as the agent reports it: a VM from vm_query or a system
// container from ct_query.
type guestObservation struct {
	ID, Kind, State, RunState string
}

// up reports a guest that is alive and holds its disks open: running, paused or frozen.
func (g guestObservation) up() bool {
	switch strings.ToLower(g.State) {
	case "running", "paused", "frozen":
		return true
	}
	return false
}

// rank orders the answers two kinds of list can give for one id: a guest that is up beats one
// that crashed, which beats the stopped a kind answers for a name it has nothing for.
func (g guestObservation) rank() int {
	switch {
	case g.up():
		return 2
	case g.failed():
		return 1
	}
	return 0
}

// failed reports a guest that died on its own: the supervisor says it crashed, or QEMU paused
// it because its disk backend failed. A guest that was stopped, is stopping or is gone was
// stopped on purpose and says nothing about the data under it.
func (g guestObservation) failed() bool {
	return strings.EqualFold(g.State, "crashed") || strings.EqualFold(g.RunState, "io-error")
}

// vmUnitPrefix and vmUnitSuffix frame a VM id in the unit name the agent reports for a guest it
// was not told about; ctOrphans carry the bare container id.
const (
	vmUnitPrefix = "mcharbor-vm-"
	vmUnitSuffix = ".service"
)

// agentGuestList is the part of a vm_query or ct_query reply a data-root move reads. The agent
// reports a guest's state only for ids the caller names; every other guest comes back as an
// orphan, so listing what runs takes two calls.
type agentGuestList struct {
	States []struct {
		VMID        string `json:"vmId"`
		ContainerID string `json:"containerId"`
		State       string `json:"state"`
		RunState    string `json:"runState"`
	} `json:"states"`
	Orphans []string `json:"orphans"`
}

// guestIDs reads the ids of the guests the agent has but was not told about: a VM arrives as its
// unit name, a container as its id.
func (l agentGuestList) guestIDs(kind string) []string {
	var ids []string
	for _, orphan := range l.Orphans {
		id := orphan
		if kind == guestKindVM {
			if !strings.HasPrefix(orphan, vmUnitPrefix) || !strings.HasSuffix(orphan, vmUnitSuffix) {
				continue
			}
			id = strings.TrimSuffix(strings.TrimPrefix(orphan, vmUnitPrefix), vmUnitSuffix)
		}
		if id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// listGuestKind lists one kind of guest: an unnamed query finds the ids, a second names them,
// and the extra ids the caller already knows, to get their states. A VM that is not running has
// no unit and a deleted container has no folder, so only naming one finds it; the agent answers
// stopped for a name it has nothing for. A query the agent is too old to answer lists nothing
// when tolerant.
func (s *Service) listGuestKind(ctx context.Context, envID, kind string, tolerant bool, extra []string) ([]guestObservation, error) {
	msg, field, noun := msgVMQuery, "vmId", "VMs"
	first := []byte(`{}`)
	if kind == guestKindCT {
		msg, field, noun = msgCTQuery, "containerId", "system containers"
		first = []byte(`{"operation":"reconcile"}`)
	}
	raw, err := s.rpc.send(ctx, envID, msg, first)
	if err != nil {
		if tolerant && agentRPCCode(err) == rpcAgentOutdated {
			return nil, nil
		}
		return nil, fmt.Errorf("listing the %s: %w", noun, err)
	}
	var list agentGuestList
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("decoding the %s: %w", noun, err)
	}
	ids := list.guestIDs(kind)
	for _, id := range extra {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) > 0 {
		known := make([]map[string]string, 0, len(ids))
		for _, id := range ids {
			known = append(known, map[string]string{field: id})
		}
		body := map[string]any{"states": known}
		if kind == guestKindCT {
			body["operation"] = "reconcile"
		}
		payload, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		if raw, err = s.rpc.send(ctx, envID, msg, payload); err != nil {
			return nil, fmt.Errorf("listing the %s: %w", noun, err)
		}
		list = agentGuestList{}
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, fmt.Errorf("decoding the %s: %w", noun, err)
		}
	}
	out := make([]guestObservation, 0, len(list.States))
	for _, state := range list.States {
		id := state.VMID
		if kind == guestKindCT {
			id = state.ContainerID
		}
		if id != "" {
			out = append(out, guestObservation{ID: id, Kind: kind, State: state.State, RunState: state.RunState})
		}
	}
	return out, nil
}

// observeGuests lists every VM and system container the agent runs or has, plus the extra ids the
// caller names, keyed by guest id. A failed read is an error, never an empty list: the callers
// must tell "nothing runs" from "the agent did not answer". An agent too old to know containers
// has none to list. An id both lists answer for (an extra one is asked of each kind) keeps the
// answer that says the most: up, then crashed, then anything else.
func (s *Service) observeGuests(ctx context.Context, envID string, extra ...string) (map[string]guestObservation, error) {
	out := map[string]guestObservation{}
	for _, kind := range []string{guestKindVM, guestKindCT} {
		guests, err := s.listGuestKind(ctx, envID, kind, kind == guestKindCT, extra)
		if err != nil {
			return nil, err
		}
		for _, guest := range guests {
			if have, dup := out[guest.ID]; !dup || guest.rank() > have.rank() {
				out[guest.ID] = guest
			}
		}
	}
	return out, nil
}

// stopAllGuestsForMove shuts down every VM and system container that is up and reports what it
// stopped. A failed listing refuses the move before anything is copied, because a container
// left running over the files being copied is a corrupted container.
func (s *Service) stopAllGuestsForMove(ctx context.Context, envID string) ([]string, error) {
	guests, err := s.observeGuests(ctx, envID)
	if err != nil {
		return []string{}, err
	}
	var up []guestObservation
	for _, guest := range guests {
		if guest.up() {
			up = append(up, guest)
		}
	}
	slices.SortFunc(up, func(a, b guestObservation) int { return strings.Compare(a.ID, b.ID) })
	stopped := make([]string, 0, len(up))
	for _, guest := range up {
		msg, payload := msgVMShutdown, map[string]any{"vmId": guest.ID, "graceSeconds": migrationGraceSeconds}
		if guest.Kind == guestKindCT {
			msg, payload = msgCTShutdown, map[string]any{"containerId": guest.ID, "graceSeconds": migrationGraceSeconds}
		}
		body, err := json.Marshal(payload)
		if err != nil {
			return stopped, err
		}
		if _, err := s.rpc.send(ctx, envID, msg, body); err != nil {
			return stopped, fmt.Errorf("stopping %s before the move: %w", guest.ID, err)
		}
		stopped = append(stopped, guest.ID)
	}
	return stopped, nil
}

// judgeGuests reads one health-window sample of the guests a move stopped.
//
// Only a guest that ran from the new location and then died on its own (crashed, or paused by a
// disk error) fails the window: that is the sign the data there is bad. A guest the operator
// stops, deletes or never restarts is not evidence of anything, so it neither fails the window
// nor holds it back once it has been seen running; one never seen running keeps the window
// waiting for the operator, as before. The second result is the guests seen running since the
// switch, which the journal keeps.
func judgeGuests(move dataRootMove, guests map[string]guestObservation) (healthSample, []string) {
	started := nonNil(append([]string{}, move.StartedGuests...))
	for _, id := range move.StoppedGuests {
		if guest, ok := guests[id]; ok && guest.up() && !slices.Contains(started, id) {
			started = append(started, id)
		}
	}
	for _, id := range started {
		if guest, ok := guests[id]; ok && guest.failed() {
			return healthFailed, started
		}
	}
	for _, id := range move.StoppedGuests {
		if _, known := guests[id]; known && !slices.Contains(started, id) {
			return healthWaiting, started
		}
	}
	return healthOK, started
}
