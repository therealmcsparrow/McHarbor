// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
	_ "modernc.org/sqlite"
)

type registrySQLite struct{ db *sql.DB }

func (h registrySQLite) Exec(ctx context.Context, query string, args ...any) (int64, error) {
	result, err := h.db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (h registrySQLite) Query(ctx context.Context, query string, args ...any) (plugin.Rows, error) {
	return h.db.QueryContext(ctx, query, args...)
}

func (registrySQLite) KV() plugin.KVStore { return nil }

type sentPoolMessage struct {
	envID   string
	msgType string
	payload agentPoolPayload
}

// recordingRPC answers every pool message with success and keeps what was sent.
type recordingRPC struct {
	mu      sync.Mutex
	sent    []sentPoolMessage
	offline map[string]bool
	sink    func(envID, msgType string, frame []byte)
}

func (r *recordingRPC) Available(_ context.Context, envID string) (bool, string) {
	if r.offline[envID] {
		return false, "agent_offline"
	}
	return true, ""
}

func (r *recordingRPC) Call(_ context.Context, envID, msgType string, payload []byte, _ func(string, []byte)) ([]byte, error) {
	var p agentPoolPayload
	_ = json.Unmarshal(payload, &p)
	r.mu.Lock()
	r.sent = append(r.sent, sentPoolMessage{envID: envID, msgType: msgType, payload: p})
	r.mu.Unlock()
	return []byte(`{"success":true,"stats":{"capacityBytes":100}}`), nil
}

func (r *recordingRPC) Subscribe(sink func(envID, msgType string, frame []byte)) { r.sink = sink }

func (r *recordingRPC) registrations() []sentPoolMessage {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []sentPoolMessage
	for _, m := range r.sent {
		if m.msgType == msgPoolRegister {
			out = append(out, m)
		}
	}
	return out
}

func registryService(t *testing.T, rpc *recordingRPC) *Service {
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

func TestCreatePoolRegistersItWithTheAgent(t *testing.T) {
	rpc := &recordingRPC{}
	svc := registryService(t, rpc)
	pool, err := svc.CreatePool(context.Background(), PoolCreateRequest{
		EnvironmentID: "env1", Name: "fast", Backend: "dir", Target: "/srv/pools/fast",
	})
	if err != nil {
		t.Fatal(err)
	}
	regs := rpc.registrations()
	if len(regs) != 1 {
		t.Fatalf("registrations = %+v, want one", regs)
	}
	got := regs[0]
	if got.envID != "env1" || got.payload.PoolID != pool.ID || got.payload.Backend != "dir" ||
		got.payload.Target != "/srv/pools/fast" || got.payload.Removed {
		t.Fatalf("registration = %+v", got)
	}

	if err := svc.DeletePool(context.Background(), pool.ID, false); err != nil {
		t.Fatal(err)
	}
	regs = rpc.registrations()
	if len(regs) != 2 || !regs[1].payload.Removed || regs[1].payload.PoolID != pool.ID || regs[1].payload.Target != "" {
		t.Fatalf("removal registration = %+v", regs)
	}
}

func TestReconcileRegistersEveryPoolOnConnectedHosts(t *testing.T) {
	rpc := &recordingRPC{}
	svc := registryService(t, rpc)
	for _, req := range []PoolCreateRequest{
		{EnvironmentID: "env1", Name: "a", Backend: "dir", Target: "/srv/a"},
		{EnvironmentID: "env1", Name: "b", Backend: "zfs", Target: "tank/vms"},
		{EnvironmentID: "env2", Name: "c", Backend: "dir", Target: "/srv/c"},
	} {
		if _, err := svc.CreatePool(context.Background(), req); err != nil {
			t.Fatal(err)
		}
	}
	rpc.mu.Lock()
	rpc.sent = nil
	rpc.offline = map[string]bool{"env2": true}
	rpc.mu.Unlock()

	svc.ReconcilePoolRegistry(context.Background(), "")
	regs := rpc.registrations()
	if len(regs) != 2 {
		t.Fatalf("registrations = %+v, want env1's two pools and nothing for the offline host", regs)
	}
	for _, r := range regs {
		if r.envID != "env1" {
			t.Fatalf("an offline host was sent a registration: %+v", r)
		}
	}
}

func TestAgentConnectedFrameReachesOnConnect(t *testing.T) {
	rpc := &recordingRPC{}
	bridge := newAgentBridge(rpc)
	var got string
	bridge.Subscribe(nil, func(envID string) { got = envID })
	rpc.sink("env7", msgAgentConnected, []byte(`{"operation":"connected"}`))
	if got != "env7" {
		t.Fatalf("onConnect got %q", got)
	}
}
