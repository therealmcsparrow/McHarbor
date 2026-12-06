// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// bindView builds what the helper sees: root is the bound path, and origin+root is the same path
// through the host's read-only view, here a plain folder tree the test lays out.
type bindView struct{ origin, root string }

func newBindView(t *testing.T) bindView {
	t.Helper()
	requireRoot(t)
	v := bindView{origin: t.TempDir(), root: filepath.Join(t.TempDir(), "data")}
	if err := os.MkdirAll(v.root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(v.originPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	return v
}

func (v bindView) originPath() string { return filepath.Join(v.origin, v.root) }

func runVerifyBind(t *testing.T, origin string, roots ...string) (int, DataRootPayload) {
	t.Helper()
	args := []string{OpJournal, "--data-dir", t.TempDir(), "--bind-origin", origin}
	for _, r := range roots {
		args = append(args, "--verify-bind", r)
	}
	var out, errOut strings.Builder
	code := runDataRootCLIWith(args, strings.NewReader("{}"), &out, &errOut, newDataRootFS)
	var p DataRootPayload
	if code != 2 {
		if err := json.Unmarshal([]byte(out.String()), &p); err != nil {
			t.Fatalf("stdout %q: %v (stderr %s)", out.String(), err, errOut.String())
		}
	}
	return code, p
}

func TestVerifyBindAcceptsTheSameDirectory(t *testing.T) {
	v := newBindView(t)
	if code, p := runVerifyBind(t, "/", v.root, filepath.Dir(v.root)); code != 0 {
		t.Fatalf("matching roots: exit %d %+v", code, p)
	}
}

// TestVerifyBindRefusesASymlinkedRoot is the swapped root: Docker followed the link when it bound
// the root, so the bound path is a real folder, but the host's own path is a symlink.
func TestVerifyBindRefusesASymlinkedRoot(t *testing.T) {
	v := newBindView(t)
	elsewhere := t.TempDir()
	if err := os.Symlink(elsewhere, v.originPath()); err != nil {
		t.Fatal(err)
	}
	if code, p := runVerifyBind(t, v.origin, v.root); code != 1 || p.ErrorCode != dataRootCodeRootMismatch {
		t.Fatalf("symlinked host root: exit %d %+v, want %s", code, p, dataRootCodeRootMismatch)
	}
	parent := newBindView(t)
	if err := os.Mkdir(filepath.Join(elsewhere, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Dir(parent.originPath())); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Dir(parent.originPath())); err != nil {
		t.Fatal(err)
	}
	if code, p := runVerifyBind(t, parent.origin, parent.root); code != 1 || p.ErrorCode != dataRootCodeRootMismatch {
		t.Fatalf("symlinked host parent: exit %d %+v", code, p)
	}
}

func TestVerifyBindRefusesADifferentDirectory(t *testing.T) {
	v := newBindView(t)
	if err := os.MkdirAll(v.originPath(), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, p := runVerifyBind(t, v.origin, v.root); code != 1 || p.ErrorCode != dataRootCodeRootMismatch {
		t.Fatalf("different inode: exit %d %+v", code, p)
	}
}

func TestVerifyBindRefusesASymlinkAtTheBoundPath(t *testing.T) {
	v := newBindView(t)
	link := filepath.Join(filepath.Dir(v.root), "link")
	if err := os.Symlink(v.root, link); err != nil {
		t.Fatal(err)
	}
	if code, p := runVerifyBind(t, "/", link); code != 1 || p.ErrorCode != dataRootCodeRootMismatch {
		t.Fatalf("symlink at the bound path: exit %d %+v", code, p)
	}
}

func TestVerifyBindUsage(t *testing.T) {
	for _, args := range [][]string{
		{OpJournal, "--verify-bind", "/srv"},
		{OpJournal, "--bind-origin", "host", "--verify-bind", "/srv"},
		{OpJournal, "--bind-origin", "/host", "--verify-bind", "srv"},
		{OpJournal, "--bind-origin", "/host", "--verify-bind", "/srv/../etc"},
		{OpJournal, "--bind-origin", "/host", "--verify-bind", "/"},
	} {
		var out, errOut strings.Builder
		if code := runDataRootCLIWith(args, strings.NewReader("{}"), &out, &errOut, newDataRootFS); code != 2 || out.Len() != 0 {
			t.Errorf("%v: exit %d stdout %q", args, code, out.String())
		}
	}
}
