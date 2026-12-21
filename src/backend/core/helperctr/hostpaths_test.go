// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package helperctr

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/moby/moby/client"
)

func onlyCreated(t *testing.T, d *fakeDocker) client.ContainerCreateOptions {
	t.Helper()
	if len(d.created) != 1 {
		t.Fatalf("created %d helpers, want 1", len(d.created))
	}
	for _, o := range d.created {
		return o
	}
	return client.ContainerCreateOptions{}
}

// TestEnsureHostPathsCreatesOnlyCleanPathsWithoutAShell: system, relative and duplicate paths are
// dropped, the rest reach mkdir as argv (no shell parses a path), the host root is the only
// writable bind, and the helper is labelled, capped and removed.
func TestEnsureHostPathsCreatesOnlyCleanPathsWithoutAShell(t *testing.T) {
	d := newFake()
	quoted := "/srv/x'; touch /pwned'"
	paths := []string{"/srv/app/data", "/srv/app/data/", "relative", "/etc", "/", " ", quoted}
	if err := EnsureHostPaths(context.Background(), d, paths); err != nil {
		t.Fatal(err)
	}
	o := onlyCreated(t, d)
	want := []string{"mkdir", "-p", "--", "/host/srv/app/data", "/host" + quoted}
	if !slices.Equal(o.Config.Cmd, want) {
		t.Fatalf("cmd = %q, want %q", o.Config.Cmd, want)
	}
	if o.Config.Labels[Label] != PurposeBindPath {
		t.Fatalf("labels = %v", o.Config.Labels)
	}
	m := o.HostConfig.Mounts
	if len(m) != 1 || m[0].Source != "/" || m[0].Target != hostRoot || m[0].ReadOnly {
		t.Fatalf("mounts = %+v, want the host root writable at %s", m, hostRoot)
	}
	if o.HostConfig.Privileged || !slices.Equal(o.HostConfig.CapDrop, []string{"ALL"}) || !slices.Equal(o.HostConfig.CapAdd, hostPathCaps) {
		t.Fatalf("privileged %v capdrop %v capadd %v", o.HostConfig.Privileged, o.HostConfig.CapDrop, o.HostConfig.CapAdd)
	}
	if d.removedCount() != 1 {
		t.Fatalf("removed %d helpers, want 1", d.removedCount())
	}
}

// TestEnsureHostPathsReportsAFailedHelper: a non-zero exit is an error that carries the output.
func TestEnsureHostPathsReportsAFailedHelper(t *testing.T) {
	d := newFake()
	d.exitCode = 1
	d.logs = frame(2, "mkdir: permission denied\n")
	err := EnsureHostPaths(context.Background(), d, []string{"/data/a"})
	if err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("err = %v, want the helper's output", err)
	}
}

// TestRemoveHostPathsMountsEachPathAndNamesNoHostPath: every clean path is its own writable bind,
// the script names only the helper's mount points, and nothing runs for system paths alone.
func TestRemoveHostPathsMountsEachPathAndNamesNoHostPath(t *testing.T) {
	d := newFake()
	if err := RemoveHostPaths(context.Background(), d, []string{"/", "/usr", "relative"}); err != nil || len(d.created) != 0 {
		t.Fatalf("system paths alone: err %v, created %d", err, len(d.created))
	}
	quoted := "/data/b'; touch /pwned'"
	if err := RemoveHostPaths(context.Background(), d, []string{"/data/a", quoted, "/data/a/"}); err != nil {
		t.Fatal(err)
	}
	o := onlyCreated(t, d)
	m := o.HostConfig.Mounts
	if len(m) != 2 || m[0].Source != "/data/a" || m[1].Source != quoted || m[0].ReadOnly || m[1].ReadOnly {
		t.Fatalf("mounts = %+v", m)
	}
	script := strings.Join(o.Config.Cmd, " ")
	if strings.Contains(script, "/data/") || strings.Contains(script, "pwned") || !strings.Contains(script, "/mnt/cleanup_1/*") {
		t.Fatalf("script = %q", script)
	}
	if o.Config.Labels[Label] != PurposeBindCleanup || d.removedCount() != 1 {
		t.Fatalf("labels %v removed %d", o.Config.Labels, d.removedCount())
	}
}
