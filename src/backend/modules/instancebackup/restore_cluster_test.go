// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package instancebackup

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	clusterc "github.com/therealmcsparrow/mcharbor/core/contracts/cluster"
	core "github.com/therealmcsparrow/mcharbor/core/instancebackup"
	"github.com/therealmcsparrow/mcharbor/core/quiesce"
)

// TestFullRestoreRefusedWhileOtherNodesLive: a full restore beside another live node is refused before
// anything starts (no maintenance, no status), because that node's workers would keep writing into
// the restored database; a selective restore, or a lone node, is not refused.
func TestFullRestoreRefusedWhileOtherNodesLive(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestService(t)
	svc.SetRestoreHooks(RestoreHooks{
		Restart: func(context.Context) error { return nil },
		Emit:    func(context.Context, core.Intent) error { return nil },
	})
	dir := filepath.Join(svc.dataDir, ExportDir, UploadDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "up1"+core.FileExtension), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	others := []string{"node-b"}
	svc.SetLiveNodes(func(context.Context) ([]string, error) { return others, nil })

	in := RestoreInput{Source: RestoreSource{UploadID: "up1"}, Passphrase: "long enough passphrase", Mode: core.ModeFull}
	st, err := svc.StartRestore(ctx, "admin", in)
	if !errors.Is(err, ErrOtherNodesAlive) || st != nil {
		t.Fatalf("StartRestore beside a live node = %+v, %v; want ErrOtherNodesAlive", st, err)
	}
	if reason, ok := restoreConflictReason(err); !ok || reason != reasonClusterNodesAlive {
		t.Fatalf("refusal reason = %q, %v", reason, ok)
	}
	if got, err := svc.RestoreStatus(); err != nil || got != nil {
		t.Fatalf("a refused restore wrote a status: %+v, %v", got, err)
	}

	// A migration restore replaces the whole database too.
	in.Mode = core.ModeMigration
	if st, err := svc.StartRestore(ctx, "admin", in); !errors.Is(err, ErrOtherNodesAlive) || st != nil {
		t.Fatalf("a migration restore beside a live node = %+v, %v; want ErrOtherNodesAlive", st, err)
	}
	if err := svc.refuseWhileClustered(ctx, core.ModeSelective); err != nil {
		t.Fatalf("a selective restore was refused: %v", err)
	}
	failing := errors.New("membership unreadable")
	svc.SetLiveNodes(func(context.Context) ([]string, error) { return nil, failing })
	for _, mode := range []string{core.ModeFull, core.ModeMigration} {
		err := svc.refuseWhileClustered(ctx, mode)
		if !errors.Is(err, ErrClusterMembershipUnreadable) || !errors.Is(err, failing) {
			t.Fatalf("%s with an unreadable membership = %v; want ErrClusterMembershipUnreadable", mode, err)
		}
		if reason, ok := restoreConflictReason(err); !ok || reason != reasonClusterMembershipUnreadable {
			t.Fatalf("%s: unreadable membership maps to %q, %v; want its own reason", mode, reason, ok)
		}
	}
	others = nil
	svc.SetLiveNodes(func(context.Context) ([]string, error) { return others, nil })
	if err := svc.refuseWhileClustered(ctx, core.ModeFull); err != nil {
		t.Fatalf("a lone node was refused: %v", err)
	}
	svc.SetLiveNodes(nil)
	if err := svc.refuseWhileClustered(ctx, core.ModeFull); err != nil {
		t.Fatalf("a build without clustering was refused: %v", err)
	}
}

// TestMigrationRestoreHoldsTheMaintenanceGate: a migration restore replaces the whole database like a
// full one, so the gate that pauses the re-encryption worker and the ring reload is closed while it
// writes and stays closed into the restart.
func TestMigrationRestoreHoldsTheMaintenanceGate(t *testing.T) {
	ctx := context.Background()
	t.Cleanup(quiesce.End)
	src, _ := newTestService(t)
	started, err := src.StartExport(ctx, "admin", "manual", nil, CreateExportInput{Passphrase: "long enough passphrase"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	exp := waitFor(t, src, started.ID)
	p, _, err := src.FilePath(ctx, exp.ID)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	dst, _ := newTestService(t)
	gateAtRestart := make(chan bool, 1)
	dst.SetRestoreHooks(RestoreHooks{
		Restart: func(context.Context) error { gateAtRestart <- quiesce.Active(); return nil },
		Plugins: &fakePlugins{},
		Emit:    func(context.Context, core.Intent) error { return nil },
	})
	dst.SetLiveNodes(func(context.Context) ([]string, error) { return nil, nil })
	up, err := dst.SaveUpload(ctx, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	in := RestoreInput{Source: RestoreSource{UploadID: up.UploadID}, Passphrase: "long enough passphrase", Mode: core.ModeMigration}
	if _, err := dst.StartRestore(ctx, "admin", in); err != nil {
		t.Fatal(err)
	}
	select {
	case closed := <-gateAtRestart:
		if !closed {
			t.Fatal("the maintenance gate was open when the migration restore committed")
		}
	case <-time.After(30 * time.Second):
		st, err := dst.RestoreStatus()
		t.Fatalf("the migration restore never reached the restart: %+v, %v", st, err)
	}
}

// TestLiveOtherNodes keeps only other nodes with a current heartbeat.
func TestLiveOtherNodes(t *testing.T) {
	got := liveOtherNodes([]clusterc.Instance{
		{ID: "self", Hostname: "a", Alive: true, Self: true},
		{ID: "b", Hostname: "b-host", Alive: true},
		{ID: "c", Hostname: "c-host", Alive: false},
	})
	if len(got) != 1 || got[0] != "b-host" {
		t.Fatalf("liveOtherNodes = %v; want only the live other node", got)
	}
}
