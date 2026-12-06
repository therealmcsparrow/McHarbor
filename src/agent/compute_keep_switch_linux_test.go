// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/therealmcsparrow/mcharbor-agent/compute/imagefetch"
)

// pathMove is one path_moved frame and the image root in force when it was sent.
type pathMove struct{ from, to, root string }

// keptImages copies an image root holding an ISO with the source kept, recording every
// path_moved frame together with the image root at the moment it left the agent.
func keptImages(t *testing.T) (*keepFixture, string, string, *[]pathMove) {
	t.Helper()
	requireRoot(t)
	f := newKeepFixture(t)
	oldImg, newImg := filepath.Join(f.base, "old", "images"), filepath.Join(f.base, "new", "images")
	f.write(t, filepath.Join(oldImg, "debian.iso"), "iso", 0o644)
	images, err := imagefetch.New(oldImg, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.rt.images = images
	moves := &[]pathMove{}
	f.rt.send = func(m WSMessage) error {
		if m.Type == MsgVMEvent && m.VM != nil && m.VM.Event != nil && m.VM.Event.Kind == "path_moved" {
			*moves = append(*moves, pathMove{m.VM.Event.Detail["from"], m.VM.Event.Detail["to"], f.rt.images.Root()})
		}
		return nil
	}
	return f, oldImg, newImg, moves
}

func (f *keepFixture) configureRoots(t *testing.T, roots ComputeRoots) {
	t.Helper()
	f.rt.handleComputeConfig(context.Background(), f.a, WSMessage{Type: MsgComputeConfigRequest, ID: "c1",
		Compute: &ComputePayload{EnvID: "env-1", Roots: &roots}})
	if got := f.rt.images.Root(); got != roots.ImageRoot {
		t.Fatalf("image root = %q, want %q", got, roots.ImageRoot)
	}
}

func isoMoves(moves []pathMove, from, to string) []pathMove {
	var out []pathMove
	for _, m := range moves {
		if filepath.Base(m.from) == "debian.iso" && filepath.Dir(m.from) == from && filepath.Dir(m.to) == to {
			out = append(out, m)
		}
	}
	return out
}

func TestComputeKeepSourceAnnouncesPathsOnlyWhenTheRootsSwitch(t *testing.T) {
	f, oldImg, newImg, moves := keptImages(t)
	out, err := f.migrate(t, ComputeMigrate{Roots: &ComputeRoots{ImageRoot: newImg}, ImageFrom: oldImg, KeepSource: true})
	if err != nil || len(out.Failures) > 0 {
		t.Fatalf("keep image move: %v %+v", err, out)
	}
	fwd := isoMoves(*moves, oldImg, newImg)
	if len(fwd) != 1 {
		t.Fatalf("want one forward path_moved for the ISO, got %+v", *moves)
	}
	for _, m := range *moves {
		if m.root != newImg {
			t.Fatalf("path_moved %s -> %s sent while the image root was still %s", m.from, m.to, m.root)
		}
	}
	rec, ok, err := newKeepStore(f.a.cfg.DataDir).load(oldImg)
	if err != nil || !ok || len(rec.PathMoves) == 0 || rec.RowsAt != keepRowsAtTo {
		t.Fatalf("keep record = %+v ok=%v err=%v", rec, ok, err)
	}

	// The same roots again announce nothing twice.
	*moves = nil
	f.configureRoots(t, ComputeRoots{ImageRoot: newImg})
	if len(*moves) != 0 {
		t.Fatalf("an unchanged root re-announced: %+v", *moves)
	}
}

func TestComputeKeepSourceRollbackAnnouncesTheReversePairs(t *testing.T) {
	f, oldImg, newImg, moves := keptImages(t)
	if _, err := f.migrate(t, ComputeMigrate{Roots: &ComputeRoots{ImageRoot: newImg}, ImageFrom: oldImg, KeepSource: true}); err != nil {
		t.Fatal(err)
	}
	*moves = nil
	f.configureRoots(t, ComputeRoots{ImageRoot: oldImg})
	back := isoMoves(*moves, newImg, oldImg)
	if len(back) != 1 || len(*moves) != len(back) || back[0].root != oldImg {
		t.Fatalf("rollback did not announce exactly the reverse pair: %+v", *moves)
	}
	rec, _, err := newKeepStore(f.a.cfg.DataDir).load(oldImg)
	if err != nil || rec.RowsAt != keepRowsAtFrom {
		t.Fatalf("record after rollback = %+v %v", rec, err)
	}
	*moves = nil
	f.configureRoots(t, ComputeRoots{ImageRoot: oldImg})
	if len(*moves) != 0 {
		t.Fatalf("a repeated rollback re-announced: %+v", *moves)
	}
	f.configureRoots(t, ComputeRoots{ImageRoot: newImg})
	if len(isoMoves(*moves, oldImg, newImg)) != 1 {
		t.Fatalf("switching forward again did not re-announce: %+v", *moves)
	}
}
