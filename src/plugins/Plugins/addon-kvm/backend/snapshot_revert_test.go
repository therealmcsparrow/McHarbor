// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"
)

// revertRPC answers a revert and the start after it, and keeps what each was sent.
type revertRPC struct {
	mu      sync.Mutex
	sent    map[string]agentPayload
	replies map[string]string
}

func (*revertRPC) Available(context.Context, string) (bool, string) { return true, "" }

func (r *revertRPC) Call(_ context.Context, _, msgType string, payload []byte, _ func(string, []byte)) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var p agentPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return nil, err
	}
	r.sent[msgType] = p
	if reply, ok := r.replies[msgType]; ok {
		return []byte(reply), nil
	}
	if msgType == msgComputeProbe {
		return []byte(probeReply), nil
	}
	return []byte(`{}`), nil
}

func (*revertRPC) Subscribe(func(envID, msgType string, frame []byte)) {}

func (r *revertRPC) request(msgType string) (agentPayload, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.sent[msgType]
	return p, ok
}

// revertService holds a stopped guest with the snapshots base <- a <- b <- c.
func revertService(t *testing.T, withMemory bool, replies map[string]string) (*Service, *revertRPC) {
	t.Helper()
	_, _, db := newIntentTestService(t)
	rpc := &revertRPC{sent: map[string]agentPayload{}, replies: replies}
	svc := NewService(sqliteHandle{db}, rpc, nil, nil, nil, nil, nil, t.TempDir(), quietLogger{})
	insertIntentTestVM(t, db, "vm1", StateStopped)
	parent := sql.NullString{}
	for i, id := range []string{"base", "a", "b", "c"} {
		at := time.Date(2026, 12, 23, 10, i, 0, 0, time.UTC).Format(time.RFC3339)
		if _, err := db.Exec(`
			INSERT INTO plugin_addon_kvm_snapshots
				(id, vm_id, parent_id, name, mechanism, consistency, with_memory, chain_depth, handle, created_at, updated_at)
			VALUES (?, 'vm1', ?, ?, 'zfs', 'crash', ?, ?, ?, ?, ?)`,
			id, parent, id, boolToInt(withMemory), i+1, "h-"+id, at, at); err != nil {
			t.Fatal(err)
		}
		parent = sql.NullString{String: id, Valid: true}
	}
	return svc, rpc
}

func revertAndWait(t *testing.T, svc *Service, snapshotID string, req RevertRequest) VM {
	t.Helper()
	ctx := context.Background()
	if err := svc.RevertSnapshot(ctx, "vm1", snapshotID, req); err != nil {
		t.Fatal(err)
	}
	for range 500 {
		if svc.revertProgressFor("vm1") == nil {
			vm, err := svc.Get(ctx, "vm1")
			if err != nil {
				t.Fatal(err)
			}
			return vm
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the revert never finished")
	return VM{}
}

// TestDestroyedSnapshotsLeaveTheList: ZFS takes the newer snapshots along, so they must not
// stay on offer, and one that survived must not hang from a parent that is gone.
func TestDestroyedSnapshotsLeaveTheList(t *testing.T) {
	svc, _ := revertService(t, false, map[string]string{msgVMSnapshotRevert: `{"discardedSnapshots":["h-a","h-b"]}`})
	vm := revertAndWait(t, svc, "base", RevertRequest{})
	got := ""
	for _, snapshot := range vm.Snapshots {
		got += fmt.Sprintf("%s<%s@%d ", snapshot.ID, snapshot.ParentID, snapshot.ChainDepth)
	}
	if want := "base<@1 c<base@2 "; got != want {
		t.Errorf("snapshots = %q, want %q", got, want)
	}
	if vm.CurrentSnapshotID != "base" {
		t.Errorf("current = %q", vm.CurrentSnapshotID)
	}
}

func TestARevertContinuesFromTheSavedMemory(t *testing.T) {
	svc, rpc := revertService(t, true, nil)
	vm := revertAndWait(t, svc, "a", RevertRequest{RestartAfter: true})
	start, ok := rpc.request(msgVMStart)
	if !ok || !start.WithMemory || start.SnapshotName != "h-a" {
		t.Fatalf("start was sent %v %+v, want the memory of h-a", ok, start)
	}
	if vm.State != StateRunning || vm.LastError != "" {
		t.Errorf("guest is %s, %q", vm.State, vm.LastError)
	}

	// The memory fits this one moment: a later start must never ask for it.
	if _, err := svc.db.Exec(context.Background(), `UPDATE plugin_addon_kvm_vms SET state = 'stopped'`); err != nil {
		t.Fatal(err)
	}
	if err := svc.Start(context.Background(), "vm1"); err != nil {
		t.Fatal(err)
	}
	if later, _ := rpc.request(msgVMStart); later.WithMemory || later.SnapshotName != "" {
		t.Errorf("an ordinary start asked for a snapshot's memory: %+v", later)
	}
}

func TestAGuestThatBootedInsteadSaysSo(t *testing.T) {
	svc, _ := revertService(t, true, map[string]string{msgVMStart: `{"errorCode":"memory_state_unusable"}`})
	if vm := revertAndWait(t, svc, "a", RevertRequest{RestartAfter: true}); vm.State != StateRunning || vm.LastError != memoryNotUsed {
		t.Errorf("guest is %s, %q", vm.State, vm.LastError)
	}
}

func TestAStoppedGuestStaysOffUnlessAsked(t *testing.T) {
	for _, tc := range []struct {
		memory bool
		req    RevertRequest
	}{{true, RevertRequest{}}, {false, RevertRequest{RestartAfter: true}}} {
		svc, rpc := revertService(t, tc.memory, nil)
		revertAndWait(t, svc, "a", tc.req)
		if _, started := rpc.request(msgVMStart); started {
			t.Errorf("memory %v, %+v: the guest was started", tc.memory, tc.req)
		}
	}
}
