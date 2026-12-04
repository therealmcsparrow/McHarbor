// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeSystemctl records every command, answers the state `show` with the states it holds
// and the unit-file `show` with the units it holds; any other unit is not-found.
type fakeSystemctl struct {
	mu     sync.Mutex
	calls  []string
	states map[string]string
	units  map[string]fakeUnit
	fail   bool
}

// fakeUnit is what `systemctl show -p LoadState,FragmentPath,SourcePath` says of a unit.
type fakeUnit struct{ load, fragment, source string }

func (f *fakeSystemctl) run(_ context.Context, _ time.Duration, name string, args ...string) ([]byte, bool, error) {
	f.mu.Lock()
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	f.mu.Unlock()
	if f.fail {
		return []byte("Failed to start web.service: Unit not found."), false, errors.New("exit status 5")
	}
	var out strings.Builder
	if slices.Contains(args, "--property=LoadState,FragmentPath,SourcePath") {
		for _, a := range args[slices.Index(args, "--")+1:] {
			u, ok := f.units[a]
			if !ok {
				u = fakeUnit{load: "not-found"}
			}
			out.WriteString("LoadState=" + u.load + "\nFragmentPath=" + u.fragment + "\nSourcePath=" + u.source + "\n\n")
		}
		return []byte(out.String()), false, nil
	}
	for _, a := range args {
		if st, ok := f.states[a]; ok {
			out.WriteString("Id=" + a + "\nActiveState=" + st + "\n\n")
		}
	}
	return []byte(out.String()), false, nil
}

func newTestQuadlets(t *testing.T, user bool) (*quadletExecutor, *fakeSystemctl, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "containers", "systemd")
	fake := &fakeSystemctl{states: map[string]string{"web.service": "active", "db-pod.service": "inactive"}}
	return &quadletExecutor{dir: dir, user: user, run: fake.run}, fake, dir
}

func TestQuadletServiceName(t *testing.T) {
	cases := map[string]string{"web.container": "web.service", "db.pod": "db-pod.service", "app.kube": "app.service"}
	for in, want := range cases {
		if got := quadletServiceName(in); got != want {
			t.Errorf("%s -> %s, want %s", in, got, want)
		}
	}
}

func TestQuadletWriteListReadRemove(t *testing.T) {
	q, _, dir := newTestQuadlets(t, false)
	ctx := t.Context()

	reply := q.execute(ctx, PodmanPayload{Operation: "list"})
	if !reply.Success || len(reply.Units) != 0 {
		t.Fatalf("empty list %+v", reply)
	}
	for _, name := range []string{"web.container", "db.pod"} {
		if r := q.execute(ctx, PodmanPayload{Operation: "write", Name: name, Content: "[Container]\nImage=x\n"}); !r.Success {
			t.Fatalf("write %s: %+v", name, r)
		}
	}
	info, err := os.Stat(filepath.Join(dir, "web.container"))
	if err != nil || info.Size() == 0 {
		t.Fatalf("written file %v %v", info, err)
	}
	// A file that is not a quadlet the plugin manages is left out of the list.
	if err := os.WriteFile(filepath.Join(dir, "x.volume"), []byte("[Volume]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reply = q.execute(ctx, PodmanPayload{Operation: "list"})
	if !reply.Success || len(reply.Units) != 2 || reply.Rootless {
		t.Fatalf("list %+v", reply)
	}
	byName := map[string]QuadletUnit{}
	for _, u := range reply.Units {
		byName[u.Name] = u
	}
	if byName["web.container"].ActiveState != "active" || byName["db.pod"].Service != "db-pod.service" ||
		byName["db.pod"].ActiveState != "inactive" {
		t.Fatalf("units %+v", byName)
	}
	read := q.execute(ctx, PodmanPayload{Operation: "read", Name: "web.container"})
	if !read.Success || read.Content != "[Container]\nImage=x\n" {
		t.Fatalf("read %+v", read)
	}
	if r := q.execute(ctx, PodmanPayload{Operation: "remove", Name: "web.container"}); !r.Success {
		t.Fatalf("remove %+v", r)
	}
	if r := q.execute(ctx, PodmanPayload{Operation: "read", Name: "web.container"}); r.Success || r.ErrorCode != QuadletErrNotFound {
		t.Fatalf("read after remove %+v", r)
	}
	if r := q.execute(ctx, PodmanPayload{Operation: "remove", Name: "web.container"}); r.ErrorCode != QuadletErrNotFound {
		t.Fatalf("second remove %+v", r)
	}
}

func TestQuadletSystemctlCommands(t *testing.T) {
	for _, user := range []bool{false, true} {
		q, fake, _ := newTestQuadlets(t, user)
		ctx := t.Context()
		for _, op := range []string{"reload", "start", "stop"} {
			if r := q.execute(ctx, PodmanPayload{Operation: op, Name: "db.pod"}); !r.Success {
				t.Fatalf("%s: %+v", op, r)
			}
		}
		prefix := "systemctl "
		if user {
			prefix += "--user "
		}
		want := []string{prefix + "daemon-reload", prefix + "--no-block start -- db-pod.service", prefix + "--no-block stop -- db-pod.service"}
		if strings.Join(fake.calls, "|") != strings.Join(want, "|") {
			t.Errorf("user=%v calls %q, want %q", user, fake.calls, want)
		}
	}
}

func TestQuadletSystemctlFailureCarriesItsOutput(t *testing.T) {
	q, fake, _ := newTestQuadlets(t, false)
	fake.fail = true
	r := q.execute(t.Context(), PodmanPayload{Operation: "start", Name: "web.container"})
	if r.Success || r.ErrorCode != QuadletErrFailed || !strings.Contains(r.Error, "Unit not found") {
		t.Fatalf("reply %+v", r)
	}
}

func TestQuadletRefusesBadNamesAndContent(t *testing.T) {
	q, fake, _ := newTestQuadlets(t, false)
	bad := []PodmanPayload{
		{Operation: "read", Name: "../../etc/shadow"},
		{Operation: "write", Name: "web.service", Content: "x"},
		{Operation: "write", Name: "-web.container", Content: "x"},
		{Operation: "write", Name: "web.container", Content: strings.Repeat("x", QuadletMaxContent+1)},
		{Operation: "write", Name: "web.container", Content: "a\x00b"},
		{Operation: "start", Name: "web.volume"},
		{Operation: "exec", Name: "web.container"},
	}
	for _, in := range bad {
		if r := q.execute(t.Context(), in); r.Success || r.ErrorCode != QuadletErrInvalid {
			t.Errorf("%+v: %+v", in, r)
		}
	}
	if len(fake.calls) != 0 {
		t.Fatalf("systemctl ran for a refused request: %v", fake.calls)
	}
}

// A symlink planted at a unit's name must never be followed: the agent is root, so a write
// through it would overwrite whatever it points at.
func TestQuadletNeverFollowsASymlink(t *testing.T) {
	q, _, dir := newTestQuadlets(t, false)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(target, []byte("precious"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "web.container")); err != nil {
		t.Skipf("symlinks unavailable here: %v", err)
	}
	for _, op := range []string{"write", "read", "remove"} {
		r := q.execute(t.Context(), PodmanPayload{Operation: op, Name: "web.container", Content: "[Container]\n"})
		if r.Success || r.ErrorCode != QuadletErrInvalid {
			t.Errorf("%s through a symlink: %+v", op, r)
		}
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != "precious" {
		t.Fatalf("symlink target changed: %q %v", data, err)
	}
	if list := q.execute(t.Context(), PodmanPayload{Operation: "list"}); len(list.Units) != 0 {
		t.Fatalf("a symlink was listed: %+v", list.Units)
	}
}

// A quadlet named after a host unit would replace it: the generator's output in
// /run/systemd/generator outranks /usr/lib/systemd/system. The agent refuses unless the
// host says the caller holds host_self.manage, and asks systemd before touching the disk.
func TestQuadletWriteRefusesToShadowAHostUnit(t *testing.T) {
	for _, user := range []bool{false, true} {
		q, fake, dir := newTestQuadlets(t, user)
		fake.units = map[string]fakeUnit{
			"sshd.service":      {load: "loaded", fragment: "/usr/lib/systemd/system/sshd.service"},
			"masked.service":    {load: "masked", fragment: "/dev/null"},
			"other.service":     {load: "loaded", fragment: "/run/systemd/generator/other.service", source: "/usr/share/containers/systemd/other.container"},
			"web.service":       {load: "loaded", fragment: "/run/systemd/generator/web.service", source: filepath.Join(dir, "web.container")},
			"cache-pod.service": {load: "loaded", fragment: "/etc/systemd/system/cache-pod.service"},
		}
		for _, name := range []string{"sshd.container", "masked.kube", "other.container", "cache.pod"} {
			r := q.execute(t.Context(), PodmanPayload{Operation: "write", Name: name, Content: "[Container]\nImage=x\n"})
			if r.Success || r.ErrorCode != QuadletErrShadowsUnit {
				t.Errorf("user=%v %s: %+v", user, name, r)
			}
			if _, err := os.Lstat(filepath.Join(dir, name)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("user=%v %s was written: %v", user, name, err)
			}
		}
		want := "systemctl show --property=LoadState,FragmentPath,SourcePath -- sshd.service"
		if user {
			want = "systemctl --user show --property=LoadState,FragmentPath,SourcePath -- sshd.service"
		}
		if len(fake.calls) == 0 || fake.calls[0] != want {
			t.Errorf("user=%v calls %q, want %q first", user, fake.calls, want)
		}
		// Rewriting a unit this directory already generated is not shadowing.
		if r := q.execute(t.Context(), PodmanPayload{Operation: "write", Name: "web.container", Content: "[Container]\nImage=y\n"}); !r.Success {
			t.Errorf("user=%v rewrite of a managed unit: %+v", user, r)
		}
		if r := q.execute(t.Context(), PodmanPayload{Operation: "write", Name: "sshd.container", Content: "[Container]\nImage=x\n", AllowShadow: true}); !r.Success {
			t.Errorf("user=%v with AllowShadow: %+v", user, r)
		}
	}
}

// A systemd that cannot answer leaves the agent unable to tell, so the write is refused.
func TestQuadletWriteFailsClosedWhenSystemdCannotSay(t *testing.T) {
	q, fake, dir := newTestQuadlets(t, false)
	fake.fail = true
	r := q.execute(t.Context(), PodmanPayload{Operation: "write", Name: "web.container", Content: "[Container]\nImage=x\n"})
	if r.Success || r.ErrorCode != QuadletErrFailed {
		t.Fatalf("reply %+v", r)
	}
	if _, err := os.Lstat(filepath.Join(dir, "web.container")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("written anyway: %v", err)
	}
}
