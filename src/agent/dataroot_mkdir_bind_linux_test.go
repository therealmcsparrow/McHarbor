// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"encoding/json"
	"os"
	"path"
	"strings"
	"testing"
)

// runMkdirBind runs the helper's mkdir: validation reads the fake host view at origin, creation
// the fake bound root at "/"; the bind itself is verified on the real filesystem.
func runMkdirBind(t *testing.T, origin, root string) (int, DataRootPayload, map[string]*fakeDataRootFS) {
	t.Helper()
	views := map[string]*fakeDataRootFS{}
	newFS := func(hostRoot string) (dataRootFS, error) {
		if views[hostRoot] == nil {
			f := newFakeDataRootFS()
			f.dir(root, 0, 0o755)
			views[hostRoot] = f
		}
		return views[hostRoot], nil
	}
	var out, errOut strings.Builder
	args := []string{OpMkdir, "--root", root, "--bind-origin", origin, "--verify-bind", root}
	code := runDataRootCLIWith(args, strings.NewReader(`{"root":"`+root+`","rel":"web"}`), &out, &errOut, newFS)
	var p DataRootPayload
	if err := json.Unmarshal([]byte(out.String()), &p); err != nil {
		t.Fatalf("stdout %q: %v (stderr %s)", out.String(), err, errOut.String())
	}
	return code, p, views
}

func TestMkdirBindCreatesInTheVerifiedRoot(t *testing.T) {
	v := newBindView(t)
	code, p, views := runMkdirBind(t, "/", v.root)
	if code != 0 || p.ErrorCode != "" {
		t.Fatalf("matching root: exit %d %+v", code, p)
	}
	if info, err := views["/"].lstat(path.Join(v.root, "web")); err != nil || !info.Exists || !info.Dir {
		t.Fatal("mkdir did not create the folder in the bound root")
	}
}

func TestMkdirBindRefusesASymlinkSwappedRootBeforeCreating(t *testing.T) {
	v := newBindView(t)
	if err := os.Symlink(t.TempDir(), v.originPath()); err != nil {
		t.Fatal(err)
	}
	code, p, views := runMkdirBind(t, v.origin, v.root)
	if code != 1 || p.ErrorCode != dataRootCodeRootMismatch {
		t.Fatalf("swapped root: exit %d %+v, want %s", code, p, dataRootCodeRootMismatch)
	}
	for hostRoot, f := range views {
		if info, err := f.lstat(path.Join(v.root, "web")); err != nil || info.Exists {
			t.Fatalf("mkdir created the folder in view %s before the bind was verified", hostRoot)
		}
	}
	if left, err := os.ReadDir(v.root); err != nil || len(left) != 0 {
		t.Fatalf("mkdir wrote into the bound root: %v", left)
	}
}
