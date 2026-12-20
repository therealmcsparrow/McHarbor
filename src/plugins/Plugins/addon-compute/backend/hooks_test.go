// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"testing"
)

// rootsRPC is an agent that keeps compute roots, runs guests and moves data, recording
// every root change and relocation it is asked for.
type rootsRPC struct {
	mu      sync.Mutex
	current agentRoots
	running []string
	// vmOther holds VMs that are not running (id -> state), vmRunState the QEMU run state of one,
	// and ctStates the system containers (id -> state) a ct_query reports.
	vmOther    map[string]string
	vmRunState map[string]string
	ctStates   map[string]string
	ctShutdown []string
	ctQueryErr error
	applied    []agentRoots
	migrates   []agentMigrate
	shutdown   []string
	// echoKeepSource is an agent that honours keepSource and says so on a plan reply.
	echoKeepSource bool
	refuseConfig   error
	migrateErr     error
	// readErr fails a read of the roots in force (an empty compute_config_request).
	readErr error
	// purges records every compute_purge_request; purgeRefusal answers a path (plan or
	// delete, keyed "plan:<path>" or "delete:<path>") with that refusal code.
	purges       []agentPurge
	purgeRefusal map[string]string
	purgeErr     error
	// purgeIncomplete answers a delete without completed, as an agent cut off mid-way would.
	purgeIncomplete bool
	// emptyPlan answers a plan with nothing to move: compute holds no guests or images at
	// the current locations. planErr fails every plan.
	emptyPlan bool
	planErr   error
	// migrateGate, when set, holds a real (non-plan) relocation until it is closed.
	migrateGate chan struct{}
	// migrateFailures and migrateIncomplete answer a relocation the way an agent does that
	// switched its roots anyway: success, the new roots in force, and items left behind.
	migrateFailures   []agentFault
	migrateIncomplete bool
}

func newRootsRPC() *rootsRPC {
	return &rootsRPC{current: agentRoots{
		VMRoot: "/var/lib/mcharbor/compute/vm", CTRoot: "/var/lib/mcharbor/compute/ct",
		ImageRoot: "/var/lib/mcharbor/compute/images",
	}}
}

func (r *rootsRPC) Available(context.Context, string) (bool, string) { return true, "" }

func (r *rootsRPC) Subscribe(func(envID, msgType string, frame []byte)) {}

func (r *rootsRPC) Call(_ context.Context, _, msgType string, payload []byte, _ func(string, []byte)) ([]byte, error) {
	if r.migrateGate != nil && msgType == msgComputeMigrate {
		var in agentComputePayload
		if json.Unmarshal(payload, &in) == nil && in.Migrate != nil && !in.Migrate.Plan {
			<-r.migrateGate
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	switch msgType {
	case msgComputeConfig:
		var in agentComputePayload
		_ = json.Unmarshal(payload, &in)
		if (in.Roots == nil || *in.Roots == agentRoots{}) && r.readErr != nil {
			return nil, r.readErr
		}
		if in.Roots != nil && (*in.Roots != agentRoots{}) {
			if r.refuseConfig != nil {
				return nil, r.refuseConfig
			}
			r.applied = append(r.applied, *in.Roots)
			r.current = *in.Roots
		}
		return json.Marshal(agentComputePayload{Success: true, Roots: &r.current})
	case msgVMQuery:
		entries := map[string]map[string]string{}
		for _, id := range r.running {
			entries[id] = map[string]string{"vmId": id, "state": "running"}
		}
		for id, state := range r.vmOther {
			entries[id] = map[string]string{"vmId": id, "state": state}
			if rs := r.vmRunState[id]; rs != "" {
				entries[id]["runState"] = rs
			}
		}
		return queryAnswer(payload, "vmId", entries, func(id string) string { return "mcharbor-vm-" + id + ".service" })
	case msgCTQuery:
		if r.ctQueryErr != nil {
			return nil, r.ctQueryErr
		}
		entries := map[string]map[string]string{}
		for id, state := range r.ctStates {
			entries[id] = map[string]string{"containerId": id, "state": state}
		}
		return queryAnswer(payload, "containerId", entries, func(id string) string { return id })
	case msgCTShutdown:
		var in struct {
			ContainerID string `json:"containerId"`
		}
		_ = json.Unmarshal(payload, &in)
		r.ctShutdown = append(r.ctShutdown, in.ContainerID)
		if _, ok := r.ctStates[in.ContainerID]; ok {
			r.ctStates[in.ContainerID] = "stopped"
		}
		return []byte(`{"success":true}`), nil
	case msgVMShutdown:
		var in struct {
			VMID string `json:"vmId"`
		}
		_ = json.Unmarshal(payload, &in)
		r.shutdown = append(r.shutdown, in.VMID)
		kept := r.running[:0]
		for _, id := range r.running {
			if id != in.VMID {
				kept = append(kept, id)
			}
		}
		r.running = kept
		return []byte(`{}`), nil
	case msgComputeMigrate:
		var in agentComputePayload
		_ = json.Unmarshal(payload, &in)
		r.migrates = append(r.migrates, *in.Migrate)
		if in.Migrate.Plan {
			if r.planErr != nil {
				return nil, r.planErr
			}
			entries, size := 3, int64(300)
			if r.emptyPlan {
				entries, size = 0, 0
			}
			return json.Marshal(agentComputePayload{Success: true, Migrate: &agentMigrate{
				Entries: entries, Bytes: size, KeepSource: r.echoKeepSource && in.Migrate.KeepSource,
			}})
		}
		if r.migrateErr != nil {
			return nil, r.migrateErr
		}
		if in.Migrate.Roots != nil {
			r.current = *in.Migrate.Roots
		}
		return json.Marshal(agentComputePayload{Success: true, Migrate: &agentMigrate{
			Completed: !r.migrateIncomplete, Failures: r.migrateFailures,
			KeepSource: in.Migrate.KeepSource && r.echoKeepSource,
		}})
	case msgComputePurge:
		var in agentComputePayload
		_ = json.Unmarshal(payload, &in)
		r.purges = append(r.purges, *in.Purge)
		if r.purgeErr != nil {
			return nil, r.purgeErr
		}
		key := "delete:" + in.Purge.Path
		if in.Purge.Plan {
			key = "plan:" + in.Purge.Path
		}
		if code := r.purgeRefusal[key]; code != "" {
			body, _ := json.Marshal(agentComputePayload{Error: "compute: purge refused: " + code, Purge: &agentPurge{
				Path: in.Purge.Path, Plan: in.Purge.Plan, Refusal: code, Detail: []string{in.Purge.Path},
			}})
			return body, errors.New("compute: purge refused: " + code)
		}
		return json.Marshal(agentComputePayload{Success: true, Purge: &agentPurge{
			Path: in.Purge.Path, Plan: in.Purge.Plan, Completed: !in.Purge.Plan && !r.purgeIncomplete, Items: []string{"guest-a"},
		}})
	}
	return nil, errors.New("unexpected " + msgType)
}

// queryAnswer answers vm_query and ct_query as the agent does: a state only for an id the request
// names (stopped for one it has nothing for) and every other guest as an orphan.
func queryAnswer(payload []byte, field string, entries map[string]map[string]string, orphan func(id string) string) ([]byte, error) {
	var in struct {
		States []map[string]string `json:"states"`
	}
	_ = json.Unmarshal(payload, &in)
	known := map[string]bool{}
	for _, state := range in.States {
		known[state[field]] = true
	}
	states := []map[string]string{}
	orphans := []string{}
	ids := make([]string, 0, len(entries))
	for id := range entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if known[id] {
			states = append(states, entries[id])
		} else {
			orphans = append(orphans, orphan(id))
		}
	}
	for id := range known {
		if _, have := entries[id]; !have {
			states = append(states, map[string]string{field: id, "state": "stopped"})
		}
	}
	return json.Marshal(map[string]any{"success": true, "states": states, "orphans": orphans})
}

func (r *rootsRPC) purgeCalls() []agentPurge {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]agentPurge(nil), r.purges...)
}

// setVM sets a VM that is not running to state (and its QEMU run state), or one that was running.
func (r *rootsRPC) setVM(id, state, runState string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.running = slices.DeleteFunc(r.running, func(have string) bool { return have == id })
	if r.vmOther == nil {
		r.vmOther, r.vmRunState = map[string]string{}, map[string]string{}
	}
	if state == "running" {
		delete(r.vmOther, id)
		r.running = append(r.running, id)
		return
	}
	r.vmOther[id], r.vmRunState[id] = state, runState
}

// dropVM removes a VM from the agent altogether, as a delete does.
func (r *rootsRPC) dropVM(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.running = slices.DeleteFunc(r.running, func(have string) bool { return have == id })
	delete(r.vmOther, id)
	delete(r.vmRunState, id)
}

// setCT sets a system container to state; "" removes it (deleted).
func (r *rootsRPC) setCT(id, state string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ctStates == nil {
		r.ctStates = map[string]string{}
	}
	if state == "" {
		delete(r.ctStates, id)
		return
	}
	r.ctStates[id] = state
}

func (r *rootsRPC) setRunning(ids ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.running = append([]string{}, ids...)
}

func (r *rootsRPC) appliedRoots() []agentRoots {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]agentRoots(nil), r.applied...)
}

func rootsService(t *testing.T, rpc *rootsRPC) *Service {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	files, err := filepath.Glob(filepath.Join("..", "migrations", "*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no migrations found: %v", err)
	}
	sort.Strings(files)
	for _, file := range files {
		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(body)); err != nil {
			t.Fatalf("%s: %v", filepath.Base(file), err)
		}
	}
	return NewService(registrySQLite{db: db}, newAgentBridge(rpc), nil, nil, nil, nil, t.TempDir(), quietLogger{})
}

func changedEvent(env, root string, delegated ...string) []byte {
	body, _ := json.Marshal(map[string]any{
		"environmentId": env, "dataRoot": root, "previousRoot": "", "moveId": "",
		"reason": "set", "delegated": append([]string{}, delegated...),
	})
	return body
}

func TestHookAppliesTheDataRootWhenNoGuestRuns(t *testing.T) {
	rpc := newRootsRPC()
	rpc.emptyPlan = true // compute keeps nothing at the old locations
	svc := rootsService(t, rpc)
	ctx := context.Background()

	svc.FollowDataRoot(ctx, changedEvent("env1", "/srv/data"), "addon-compute")

	applied := rpc.appliedRoots()
	if len(applied) != 1 || applied[0].VMRoot != "/srv/data/compute/vm" ||
		applied[0].CTRoot != "/srv/data/compute/ct" || applied[0].ImageRoot != "/srv/data/compute/images" {
		t.Fatalf("roots sent to the agent = %+v", applied)
	}
	view, err := svc.LocationsFor(ctx, "env1")
	if err != nil {
		t.Fatal(err)
	}
	if view.Effective.VMSource != sourceDataRoot || !view.Effective.Applied {
		t.Errorf("effective = %+v", view.Effective)
	}
	if view.DataRoot == nil || view.DataRoot.Path != "/srv/data" || view.DataRoot.State != dataRootApplied {
		t.Errorf("data root = %+v", view.DataRoot)
	}
}

func TestHookLeavesTheRootsAloneWhileAGuestRuns(t *testing.T) {
	rpc := newRootsRPC()
	rpc.emptyPlan = true // compute keeps nothing at the old locations
	rpc.running = []string{"vm-1"}
	svc := rootsService(t, rpc)
	ctx := context.Background()

	svc.FollowDataRoot(ctx, changedEvent("env1", "/srv/data"), "addon-compute")

	if applied := rpc.appliedRoots(); len(applied) != 0 {
		t.Fatalf("roots were pushed under a running guest: %+v", applied)
	}
	view, err := svc.LocationsFor(ctx, "env1")
	if err != nil {
		t.Fatal(err)
	}
	if view.Effective.Applied || view.Effective.VMSource != sourceDataRoot {
		t.Errorf("effective = %+v, want the data root shown as not applied", view.Effective)
	}
	if view.DataRoot == nil || view.DataRoot.State != dataRootNotApplied || view.DataRoot.Reason != reasonGuestsRunning {
		t.Errorf("data root = %+v", view.DataRoot)
	}

	// Once the guest is down, the retry applies it.
	rpc.mu.Lock()
	rpc.running = nil
	rpc.mu.Unlock()
	view, err = svc.ApplyLocations(ctx, "env1")
	if err != nil {
		t.Fatal(err)
	}
	if !view.Effective.Applied || view.DataRoot == nil || view.DataRoot.State != dataRootApplied {
		t.Errorf("after retry: effective %+v, data root %+v", view.Effective, view.DataRoot)
	}
}

func TestHookDoesNotApplyWhenComputeIsDelegated(t *testing.T) {
	rpc := newRootsRPC()
	svc := rootsService(t, rpc)
	ctx := context.Background()

	svc.FollowDataRoot(ctx, changedEvent("env1", "/srv/data", "addon-podman", "addon-compute"), "addon-compute")

	if applied := rpc.appliedRoots(); len(applied) != 0 {
		t.Fatalf("a delegated root was applied by the hook: %+v", applied)
	}
	view, err := svc.LocationsFor(ctx, "env1")
	if err != nil {
		t.Fatal(err)
	}
	// The data stays where it is until the move switches, so nothing may resolve there yet.
	if view.Effective.VMSource == sourceDataRoot {
		t.Errorf("a pending root already decides the locations: %+v", view.Effective)
	}
	if view.DataRoot == nil || view.DataRoot.State != dataRootPendingMove {
		t.Errorf("data root = %+v", view.DataRoot)
	}
}

func TestHookAppliesWhenAnotherPluginIsDelegated(t *testing.T) {
	rpc := newRootsRPC()
	rpc.emptyPlan = true // compute keeps nothing at the old locations
	svc := rootsService(t, rpc)

	svc.FollowDataRoot(context.Background(), changedEvent("env1", "/srv/data", "addon-podman"), "addon-compute")

	if applied := rpc.appliedRoots(); len(applied) != 1 {
		t.Fatalf("applied = %+v, want one push", applied)
	}
}

func TestHookClearedRootFallsBack(t *testing.T) {
	rpc := newRootsRPC()
	svc := rootsService(t, rpc)
	ctx := context.Background()

	svc.FollowDataRoot(ctx, changedEvent("env1", "/srv/data"), "addon-compute")
	svc.FollowDataRoot(ctx, changedEvent("env1", ""), "addon-compute")

	view, err := svc.LocationsFor(ctx, "env1")
	if err != nil {
		t.Fatal(err)
	}
	if view.DataRoot != nil || view.Effective.VMSource == sourceDataRoot {
		t.Errorf("a cleared root still decides: %+v / %+v", view.DataRoot, view.Effective)
	}
}

func TestHookIgnoresMalformedEvents(t *testing.T) {
	rpc := newRootsRPC()
	svc := rootsService(t, rpc)
	ctx := context.Background()

	svc.FollowDataRoot(ctx, []byte(`not json`), "addon-compute")
	svc.FollowDataRoot(ctx, changedEvent("", "/srv/data"), "addon-compute")
	svc.FollowDataRoot(ctx, changedEvent("env1", "relative/path"), "addon-compute")

	if applied := rpc.appliedRoots(); len(applied) != 0 {
		t.Fatalf("a malformed event reached the agent: %+v", applied)
	}
}

func TestSubscribeHooksNamesOnlyTheDataRootEvent(t *testing.T) {
	rpc := newRootsRPC()
	rpc.emptyPlan = true // compute keeps nothing at the old locations
	p := &ComputePlugin{manifest: manifest, svc: rootsService(t, rpc), logger: quietLogger{}}
	var events []string
	var handler func([]byte)
	err := p.SubscribeHooks(func(event string, h func(payload []byte)) error {
		events = append(events, event)
		handler = h
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0] != eventDataRootChanged {
		t.Fatalf("subscribed to %v", events)
	}
	handler(changedEvent("env1", "/srv/data"))
	if applied := rpc.appliedRoots(); len(applied) != 1 {
		t.Fatalf("the subscribed handler did not follow the root: %+v", applied)
	}
}
