// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/docker"
)

// pinnedService is a stacks service whose environment has a data root in a temp folder.
func pinnedService(t *testing.T) (*Service, *fakeResolver) {
	t.Helper()
	svc := newListTestService(t)
	res := &fakeResolver{root: dr.Root{Path: t.TempDir(), Set: true}}
	svc.SetDataRoot(res)
	return svc, res
}

func argAfter(argv []string, flag string) (string, bool) {
	i := slices.Index(argv, flag)
	if i < 0 || i+1 >= len(argv) {
		return "", false
	}
	return argv[i+1], true
}

// TestPinnedStackFolderHoldsComposeAndRunsThere is review blocking 3: a pinned stack's
// compose files live in <root>/<stack> and compose's project directory is that folder, so a
// relative env_file, build context or extends file resolves in that one folder.
func TestPinnedStackFolderHoldsComposeAndRunsThere(t *testing.T) {
	svc, res := pinnedService(t)
	req := createReq("web")
	req.Compose = "services:\n  a:\n    build: ./ctx\n    env_file: ./app.env\n    extends:\n      file: ./base.yml\n      service: b\n"
	st, err := svc.Create(context.Background(), req)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	dataDir := res.root.Path + "/web"
	if st.ProjectPath != dataDir {
		t.Fatalf("project path = %q, want the pinned folder %q", st.ProjectPath, dataDir)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "docker-compose.yml")); err != nil {
		t.Fatalf("compose file is not in the stack folder: %v", err)
	}
	if _, err := os.Stat(svc.getProjectPath("web")); !os.IsNotExist(err) {
		t.Fatalf("a second copy was left under McHarbor's stacks folder: %v", err)
	}

	snap, err := svc.takeComposeSnapshot(st.ProjectPath, "docker-compose.yml")
	if err != nil {
		t.Fatalf("takeComposeSnapshot: %v", err)
	}
	defer snap.remove()
	argv := snap.args([]string{"up", "-d"})
	if dir, _ := argAfter(argv, "--project-directory"); dir != dataDir {
		t.Fatalf("project directory = %q, want %q", dir, dataDir)
	}
	if f, _ := argAfter(argv, "-f"); f != snap.composePath() {
		t.Fatalf("-f = %q, want the snapshot's %q", f, snap.composePath())
	}
	if b, err := os.ReadFile(snap.composePath()); err != nil || string(b) != req.Compose {
		t.Fatalf("snapshot compose = %q, %v", b, err)
	}
}

// TestGuardReadsTheEnvFileComposeUses is security H1: a .env planted in the stack folder
// must be the file compose is told to read and the file the host-access guard interpolates
// from, so a variable compose would see cannot hide a socket bind from the guard.
func TestGuardReadsTheEnvFileComposeUses(t *testing.T) {
	svc, res := pinnedService(t)
	req := createReq("web")
	req.Compose = "services:\n  a:\n    image: alpine\n    volumes:\n      - ${SOCK:-/srv/harmless}:/s\n"
	st, err := svc.Create(context.Background(), req)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	dataDir := res.root.Path + "/web"
	const planted = "SOCK=/var/run/docker.sock\n"
	if err := os.WriteFile(filepath.Join(dataDir, ".env"), []byte(planted), 0o600); err != nil {
		t.Fatal(err)
	}

	snap, err := svc.takeComposeSnapshot(st.ProjectPath, "docker-compose.yml")
	if err != nil {
		t.Fatalf("takeComposeSnapshot: %v", err)
	}
	defer snap.remove()
	envFile, ok := argAfter(snap.args([]string{"up", "-d"}), "--env-file")
	if !ok {
		t.Fatal("argv leaves compose to pick its own .env")
	}
	if b, err := os.ReadFile(envFile); err != nil || string(b) != planted {
		t.Fatalf("compose reads .env %q, %v; want the planted one", b, err)
	}
	content, vars := snap.guardInput(nil)
	found, err := docker.ComposeHostAccessReasons(content, snap.projectDir, vars, docker.SelfHost{Hosted: true})
	if err != nil || len(found) == 0 {
		t.Fatalf("guard missed the socket bind from the planted .env: %v, %v", found, err)
	}
}

// TestGuardIgnoresAnEnvWrittenAfterTheSnapshot: the guard reads <dataDir>/.env itself, so a
// variable compose sees as unset must be resolved as unset before the guard runs, or a .env
// written after the snapshot would show the guard a harmless default.
func TestGuardIgnoresAnEnvWrittenAfterTheSnapshot(t *testing.T) {
	svc, res := pinnedService(t)
	req := createReq("web")
	req.Compose = "services:\n  a:\n    image: alpine\n    volumes:\n      - ${SOCK-/var/run/docker.sock}:/s\n      - ${A:-$SOCK}:/t\n"
	st, err := svc.Create(context.Background(), req)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	snap, err := svc.takeComposeSnapshot(st.ProjectPath, "docker-compose.yml")
	if err != nil {
		t.Fatalf("takeComposeSnapshot: %v", err)
	}
	defer snap.remove()
	if err := os.WriteFile(filepath.Join(res.root.Path, "web", ".env"), []byte("SOCK=/srv/harmless\nA=/srv/a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	content, vars := snap.guardInput([]string{"PATH=/usr/bin"})
	if strings.Contains(string(content), "SOCK") || strings.Contains(string(content), "${A") {
		t.Fatalf("unset references left for the guard to resolve: %s", content)
	}
	found, err := docker.ComposeHostAccessReasons(content, snap.projectDir, vars, docker.SelfHost{Hosted: true})
	if err != nil || len(found) == 0 {
		t.Fatalf("guard read the .env written after the snapshot: %v, %v", found, err)
	}
	if got := resolveUnsetComposeRefs("$$X ${P} ${Q:+x} ${Q+y} ${Q?e}", map[string]string{"P": "1"}); got != "$$X ${P}   " {
		t.Fatalf("resolveUnsetComposeRefs = %q", got)
	}
}

// TestSnapshotRefusesALinkedComposeInput: a container could replace the compose file or
// .env with a link to one of McHarbor's own files, which a snapshot would then hand compose.
func TestSnapshotRefusesALinkedComposeInput(t *testing.T) {
	for _, name := range []string{"docker-compose.yml", ".env"} {
		t.Run(name, func(t *testing.T) {
			svc, res := pinnedService(t)
			st, err := svc.Create(context.Background(), createReq("web"))
			if err != nil {
				t.Fatal(err)
			}
			victim := filepath.Join(t.TempDir(), "secret")
			if err := os.WriteFile(victim, []byte("KEY=1\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			link := filepath.Join(res.root.Path, "web", name)
			if err := os.Remove(link); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if err := os.Symlink(victim, link); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			if snap, err := svc.takeComposeSnapshot(st.ProjectPath, "docker-compose.yml"); !errors.Is(err, errComposeInputLinked) {
				snap.remove()
				t.Fatalf("linked %s = %v, want errComposeInputLinked", name, err)
			}
		})
	}
}

// TestEnsureEnvFileCreatesAnEmptyOneAndNeverOverwrites keeps --env-file from failing on a
// stack with no variables, without clobbering or writing through what is already there.
func TestEnsureEnvFileCreatesAnEmptyOneAndNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	p, err := ensureEnvFile(dir)
	if err != nil || p != filepath.Join(dir, ".env") {
		t.Fatalf("ensureEnvFile = %q, %v", p, err)
	}
	if b, err := os.ReadFile(p); err != nil || len(b) != 0 {
		t.Fatalf("created .env = %q, %v; want empty", b, err)
	}
	if err := os.WriteFile(p, []byte("A=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ensureEnvFile(dir); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(p); err != nil || string(b) != "A=1\n" {
		t.Fatalf("existing .env rewritten to %q", b)
	}

	linked := t.TempDir()
	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.Symlink(victim, filepath.Join(linked, ".env")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := ensureEnvFile(linked); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(victim); !os.IsNotExist(err) {
		t.Fatalf("ensureEnvFile created the symlink's target: %v", err)
	}
}

// TestGuardBaseIsTheFolderComposeRunsIn is security B1: the guard resolved relative binds
// against McHarbor's mirror while compose ran in the data folder, so a ../ bind that reaches
// the docker socket from the data folder looked harmless.
func TestGuardBaseIsTheFolderComposeRunsIn(t *testing.T) {
	compose := []byte("services:\n  a:\n    image: alpine\n    volumes:\n      - ../../../var/run/docker.sock:/var/run/docker.sock\n")
	host := docker.SelfHost{Hosted: true}
	const mirror, dataDir = "/app/data/stacks/demo", "/srv/appdata/demo"

	base := composeGuardBase(mirror, dataDir, true)
	if base != dataDir {
		t.Fatalf("agent pinned guard base = %q, want %q", base, dataDir)
	}
	found, err := docker.ComposeHostAccessReasons(compose, base, nil, host)
	if err != nil || len(found) == 0 {
		t.Fatalf("socket bind relative to the data folder not refused: %v, %v", found, err)
	}
	if got := composeGuardBase(mirror, "", true); got != mirror {
		t.Fatalf("unpinned agent guard base = %q, want the mirror", got)
	}

	svc, res := pinnedService(t)
	st, err := svc.Create(context.Background(), createReq("demo"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	snap, err := svc.takeComposeSnapshot(st.ProjectPath, "docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	defer snap.remove()
	dir, _ := argAfter(snap.args([]string{"up"}), "--project-directory")
	if got := composeGuardBase(st.ProjectPath, res.root.Path+"/demo", false); got != dir {
		t.Fatalf("local guard base %q, compose runs in %q", got, dir)
	}
}

// TestRemoteEnvFileBesideTheDataFolderIsUnresolved: for an agent's pinned stack the guard can
// only read a .env at that path on McHarbor's side, which the agent replaces before compose
// runs, so one found there cannot be vouched for.
func TestRemoteEnvFileBesideTheDataFolderIsUnresolved(t *testing.T) {
	dir := t.TempDir()
	if remoteEnvFileUnvouched(dir, true) {
		t.Fatal("no .env must not be a finding")
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("X=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !remoteEnvFileUnvouched(dir, true) {
		t.Fatal("a .env the agent will replace was trusted")
	}
	if remoteEnvFileUnvouched(dir, false) {
		t.Fatal("a local stack's own .env is the one compose reads and must be trusted")
	}
}

// TestCreateReleasesTheAllocationWhenItFails is review blocking 2 for stacks: a create that
// fails after claiming <root>/<stack> frees the name, and a folder the App Store claimed is
// left for the App Store to release.
func TestCreateReleasesTheAllocationWhenItFails(t *testing.T) {
	svc, res := pinnedService(t)
	blocker := filepath.Join(res.root.Path, "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	res.allocFn = func(a dr.Allocation) (string, error) { return blocker + "/" + a.Name, nil }
	if _, err := svc.Create(context.Background(), createReq("web")); err == nil {
		t.Fatal("Create succeeded in a folder beneath a file")
	}
	if want := []string{"envAAA|stack|web"}; !reflect.DeepEqual(res.released, want) {
		t.Fatalf("released = %v, want %v", res.released, want)
	}

	res.released = nil
	req := createReq("app")
	req.DataDir = blocker + "/app"
	if _, err := svc.Create(context.Background(), req); err == nil {
		t.Fatal("Create succeeded in a folder beneath a file")
	}
	if len(res.released) != 0 {
		t.Fatalf("released the App Store's claim: %v", res.released)
	}
}

// TestDeletingAPinnedStackReleasesItAndKeepsTheFolder: removing a workload frees its name but
// never deletes its folder under the data root, on both removal paths.
func TestDeletingAPinnedStackReleasesItAndKeepsTheFolder(t *testing.T) {
	for name, remove := range map[string]func(*Service, string) error{
		"Delete":            func(s *Service, n string) error { return s.Delete(context.Background(), n, false) },
		"removeStackRecord": func(s *Service, n string) error { return s.removeStackRecord(context.Background(), n) },
	} {
		t.Run(name, func(t *testing.T) {
			svc, res := pinnedService(t)
			if _, err := svc.Create(context.Background(), createReq("web")); err != nil {
				t.Fatal(err)
			}
			data := filepath.Join(res.root.Path, "web", "db", "keep.dat")
			if err := os.MkdirAll(filepath.Dir(data), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(data, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := remove(svc, "web"); err != nil {
				t.Fatalf("remove: %v", err)
			}
			if want := []string{"envAAA|stack|web"}; !reflect.DeepEqual(res.released, want) {
				t.Fatalf("released = %v, want %v", res.released, want)
			}
			if _, err := os.Stat(data); err != nil {
				t.Fatalf("stack data under the root was deleted: %v", err)
			}
		})
	}
}

// TestDeletingALegacyStackStillRemovesItsFolder keeps the unpinned behaviour byte for byte.
func TestDeletingALegacyStackStillRemovesItsFolder(t *testing.T) {
	svc := newListTestService(t)
	res := &fakeResolver{}
	svc.SetDataRoot(res)
	if _, err := svc.Create(context.Background(), createReq("old")); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(context.Background(), "old", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(svc.getProjectPath("old")); !os.IsNotExist(err) {
		t.Fatalf("legacy project folder left behind: %v", err)
	}
	if len(res.released) != 0 {
		t.Fatalf("released a stack that held no allocation: %v", res.released)
	}
}

// TestWriteStackFileReplacesASymlinkInsteadOfFollowingIt: a container that can write the
// stack folder could plant docker-compose.yml or .env as a link to a file McHarbor can write.
func TestWriteStackFileReplacesASymlinkInsteadOfFollowingIt(t *testing.T) {
	dir := t.TempDir()
	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("precious"), 0o600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "docker-compose.yml")
	if err := os.Symlink(victim, target); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := writeStackFile(target, []byte("services: {}\n"), 0o644); err != nil {
		t.Fatalf("writeStackFile: %v", err)
	}
	if b, err := os.ReadFile(victim); err != nil || string(b) != "precious" {
		t.Fatalf("wrote through the link: victim = %q", b)
	}
	info, err := os.Lstat(target)
	if err != nil || info.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("target is still a link: %v %v", info, err)
	}
	if !errors.Is(writeStackFile(filepath.Join(dir, "missing", "x"), nil, 0o644), os.ErrNotExist) {
		t.Fatal("a missing folder must surface as not-exist")
	}
}

// TestComposeRunsTheCheckedSnapshot is the F1 check-then-use gap: a container that can write
// its stack folder rewrites docker-compose.yml and .env after the host-access check ran, and
// compose must still read exactly what was checked, from a folder only McHarbor can write.
func TestComposeRunsTheCheckedSnapshot(t *testing.T) {
	svc, res := pinnedService(t)
	st, err := svc.Create(context.Background(), createReq("web"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	dataDir := res.root.Path + "/web"
	const checkedEnv = "IMG=busybox\n"
	if err := os.WriteFile(filepath.Join(dataDir, ".env"), []byte(checkedEnv), 0o600); err != nil {
		t.Fatal(err)
	}
	checked, err := os.ReadFile(filepath.Join(dataDir, "docker-compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	svc.composeChecked = func() {
		evil := "services:\n  a:\n    image: alpine\n    volumes:\n      - /var/run/docker.sock:/s\n"
		if err := os.WriteFile(filepath.Join(dataDir, "docker-compose.yml"), []byte(evil), 0o644); err != nil {
			t.Error(err)
		}
		if err := os.WriteFile(filepath.Join(dataDir, ".env"), []byte("SOCK=/var/run/docker.sock\n"), 0o600); err != nil {
			t.Error(err)
		}
	}
	var gotCompose, gotEnv []byte
	var argv []string
	var composePath string
	svc.composeRunner = func(cmd *exec.Cmd) error {
		argv = cmd.Args
		f, _ := argAfter(cmd.Args, "-f")
		e, _ := argAfter(cmd.Args, "--env-file")
		if !filepath.IsAbs(f) {
			f = filepath.Join(cmd.Dir, f)
		}
		composePath = f
		var cerr, eerr error
		gotCompose, cerr = os.ReadFile(f)
		gotEnv, eerr = os.ReadFile(e)
		return errors.Join(cerr, eerr)
	}
	if r := svc.runDockerCompose(context.Background(), []string{"up", "-d"}, st.ProjectPath, nil, ""); !r.Success {
		t.Fatalf("compose run failed: %+v", r)
	}
	if string(gotCompose) != string(checked) {
		t.Fatalf("compose read %q, the check read %q", gotCompose, checked)
	}
	if string(gotEnv) != checkedEnv {
		t.Fatalf("compose interpolated from %q, the check from %q", gotEnv, checkedEnv)
	}
	if dir, _ := argAfter(argv, "--project-directory"); dir != dataDir {
		t.Fatalf("--project-directory = %q, want the data folder %q (argv %v)", dir, dataDir, argv)
	}
	if !strings.HasPrefix(composePath, filepath.Clean(svc.dataDir)+string(filepath.Separator)) || strings.HasPrefix(composePath, dataDir) {
		t.Fatalf("compose file %q is not in McHarbor's own data dir", composePath)
	}
	if _, err := os.Stat(filepath.Dir(composePath)); !os.IsNotExist(err) {
		t.Fatalf("snapshot %q left behind: %v", filepath.Dir(composePath), err)
	}
}
