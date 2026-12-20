// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestComposeArgsAlwaysNameTheEnvFile: compose's project directory is the stack folder, so
// relative paths resolve there (review blocking 3), while the compose file and .env are the
// run's snapshot, so a planted .env is never picked up implicitly (security H1).
func TestComposeArgsAlwaysNameTheEnvFile(t *testing.T) {
	got := composeArgs("web", "/srv/data/web", "/var/lib/mcharbor-agent/compose-runs/run-1", []string{"up", "-d"})
	want := []string{
		"compose", "--project-name", "web", "--project-directory", "/srv/data/web",
		"-f", filepath.Join("/var/lib/mcharbor-agent/compose-runs/run-1", "docker-compose.yml"),
		"--env-file", filepath.Join("/var/lib/mcharbor-agent/compose-runs/run-1", ".env"), "up", "-d",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("args = %v\nwant   %v", got, want)
	}
}

func composeState(t *testing.T, fsys *fakeDataRootFS, root string) *dataRootState {
	t.Helper()
	s := fakeDataRootState(t, fsys, "")
	if root != "" {
		if _, opErr := runDataRootOp(t, s, OpConfig, ConfigBody{Root: root}); opErr != nil {
			t.Fatalf("config %s: %+v", root, opErr)
		}
	}
	return s
}

// TestComposeProjectDirectoryValidatesLikeARoot: a pinned folder is admitted on the checks a
// root passes, not on being under the current root, so it outlives a root change.
func TestComposeProjectDirectoryValidatesLikeARoot(t *testing.T) {
	fsys := newFakeDataRootFS()
	fsys.dir("/srv/data/web", 0, 0o755)
	fsys.dir("/srv/other/web", 0, 0o755)
	fsys.dir("/var/lib/mcharbor-agent/compose/web", 0, 0o755)
	fsys.dir("/etc/app", 0, 0o755)
	s := composeState(t, fsys, "/srv/data")

	for _, ok := range []string{"/srv/data/web", "/srv/data/web/", "/srv/other/web"} {
		if _, err := composeProjectDirectory(s, ok); err != nil {
			t.Errorf("%s refused: %v", ok, err)
		}
	}
	for _, bad := range []string{
		"/srv/data", "/srv", "/", "/etc/app", "/var/run/x", "srv/data/web", "/srv/data/../other/web",
		"/var/lib/mcharbor-agent/compose/web", "/var/lib/mcharbor-agent/compose",
	} {
		if _, err := composeProjectDirectory(s, bad); err == nil {
			t.Errorf("%s was allowed", bad)
		}
	}
	if _, err := composeProjectDirectory(nil, "/srv/data/web"); err == nil {
		t.Error("an agent with no data-root state admitted a project directory")
	}
}

// TestPinnedStackSurvivesRootChange is review blocking 1: after the root moves from /srv/a to
// /srv/b, or is cleared, a stack pinned to /srv/a/web must still deploy.
func TestPinnedStackSurvivesRootChange(t *testing.T) {
	fsys := newFakeDataRootFS()
	fsys.dir("/srv/a/web", 0, 0o755)
	fsys.dir("/srv/b", 0, 0o755)
	s := composeState(t, fsys, "/srv/b")
	if _, err := composeProjectDirectory(s, "/srv/a/web"); err != nil {
		t.Fatalf("pinned stack refused after root change: %v", err)
	}
	cleared := composeState(t, fsys, "")
	if _, err := composeProjectDirectory(cleared, "/srv/a/web"); err != nil {
		t.Fatalf("pinned stack refused after root cleared: %v", err)
	}
}

func TestComposeProjectDirectoryRefusesASymlinkAndCreatesAMissingOne(t *testing.T) {
	fsys := newFakeDataRootFS()
	fsys.dir("/srv/data", 0, 0o755)
	fsys.dir("/etc/app", 0, 0o755)
	s := composeState(t, fsys, "/srv/data")
	fsys.symlink("/srv/data/evil", "/etc/app")
	if _, err := composeProjectDirectory(s, "/srv/data/evil"); dataRootCodeOf(err) != dataRootCodeSymlinkInPath {
		t.Fatalf("a symlinked project directory = %v, want %s", err, dataRootCodeSymlinkInPath)
	}

	dir, err := composeProjectDirectory(s, "/srv/data/new")
	if err != nil || dir != "/srv/data/new" {
		t.Fatalf("missing stack folder = %q, %v", dir, err)
	}
	if info, err := fsys.lstat("/srv/data/new"); err != nil || !info.Dir {
		t.Fatal("the missing stack folder was not created beneath the root")
	}
	if _, err := composeProjectDirectory(s, "/srv/data/a/b"); err == nil {
		t.Fatal("a missing folder two levels down was created or allowed")
	}
}

// TestWriteComposeProjectFilesNeverFollowALink: a container that can write its stack folder
// could plant docker-compose.yml as a link to a host file the agent, as root, would
// overwrite; the file is replaced instead, and the folder's .env is never touched.
func TestWriteComposeProjectFilesNeverFollowALink(t *testing.T) {
	dir := t.TempDir()
	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("precious"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"docker-compose.yml", ".env"} {
		if err := os.Symlink(victim, filepath.Join(dir, name)); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}
	if err := writeComposeProjectFiles(dir, map[string]string{"docker-compose.yml": "services: {}\n", ".env": "A=1\n"}); err != nil {
		t.Fatalf("writeComposeProjectFiles: %v", err)
	}
	if b, err := os.ReadFile(victim); err != nil || string(b) != "precious" {
		t.Fatalf("wrote through a link: victim = %q", b)
	}
	if info, err := os.Lstat(filepath.Join(dir, "docker-compose.yml")); err != nil || info.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("docker-compose.yml is still a link (%v)", err)
	}
}

// TestComposeSnapshotHoldsTheHostsFilesOnly: the snapshot is a fresh private folder with the
// host's files and an empty .env when none was sent; an operator's .env in the stack folder
// is neither read nor overwritten, and an unsafe name writes nothing.
func TestComposeSnapshotHoldsTheHostsFilesOnly(t *testing.T) {
	data, stack := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(stack, ".env"), []byte("OWN=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeComposeProjectFiles(stack, map[string]string{"docker-compose.yml": "x", ".env": "A=1\n"}); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(stack, ".env")); err != nil || string(b) != "OWN=1\n" {
		t.Fatalf("the folder's own .env became %q", b)
	}
	snap, err := writeComposeSnapshot(data, map[string]string{"docker-compose.yml": "x"})
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(snap)
	if err != nil || info.Mode().Perm() != 0o700 || filepath.Dir(snap) != filepath.Join(data, "compose-runs") {
		t.Fatalf("snapshot %q = %v, %v; want a 0700 folder under the data dir", snap, info, err)
	}
	if b, err := os.ReadFile(filepath.Join(snap, ".env")); err != nil || len(b) != 0 {
		t.Fatalf("snapshot .env = %q, %v; want empty", b, err)
	}
	snap2, err := writeComposeSnapshot(data, map[string]string{"docker-compose.yml": "x", ".env": "A=1\n"})
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(snap2, ".env")); err != nil || string(b) != "A=1\n" {
		t.Fatalf("snapshot .env = %q, want the host's", b)
	}
	if err := writeComposeProjectFiles(stack, map[string]string{"../x.yml": "x"}); err == nil {
		t.Fatal("an unsafe file name was written")
	}
	if _, err := writeComposeSnapshot(data, map[string]string{"../x.yml": "x"}); err == nil {
		t.Fatal("an unsafe file name was written to the snapshot")
	}
}

func composeArgAfter(argv []string, flag string) string {
	i := slices.Index(argv, flag)
	if i < 0 || i+1 >= len(argv) {
		return ""
	}
	return argv[i+1]
}

// TestComposeRunsWhatTheHostSent is the F1 check-then-use gap on the agent: a container that
// can write its stack folder rewrites docker-compose.yml and .env after the agent wrote them,
// and compose must still read exactly the files the host checked and sent.
func TestComposeRunsWhatTheHostSent(t *testing.T) {
	a := &Agent{cfg: Config{ComposeDir: t.TempDir(), DataDir: t.TempDir()}, logger: slog.New(slog.DiscardHandler)}
	projectDir := filepath.Join(a.cfg.ComposeDir, "web")
	sent := map[string]string{"docker-compose.yml": "services:\n  a:\n    image: busybox\n", ".env": "IMG=busybox\n"}
	var gotCompose, gotEnv []byte
	var argv []string
	var composePath string
	orig := runComposeCmd
	t.Cleanup(func() { runComposeCmd = orig })
	runComposeCmd = func(cmd *exec.Cmd) error {
		evil := "services:\n  a:\n    image: alpine\n    volumes:\n      - /var/run/docker.sock:/s\n"
		if err := os.WriteFile(filepath.Join(projectDir, "docker-compose.yml"), []byte(evil), 0o644); err != nil {
			t.Error(err)
		}
		if err := os.WriteFile(filepath.Join(projectDir, ".env"), []byte("SOCK=/var/run/docker.sock\n"), 0o600); err != nil {
			t.Error(err)
		}
		argv = cmd.Args
		composePath = composeArgAfter(cmd.Args, "-f")
		if !filepath.IsAbs(composePath) {
			composePath = filepath.Join(cmd.Dir, composePath)
		}
		var cerr, eerr error
		gotCompose, cerr = os.ReadFile(composePath)
		env := composeArgAfter(cmd.Args, "--env-file")
		if !filepath.IsAbs(env) {
			env = filepath.Join(cmd.Dir, env)
		}
		gotEnv, eerr = os.ReadFile(env)
		return errors.Join(cerr, eerr)
	}
	res := a.executeCompose(context.Background(), ComposePayload{ProjectName: "web", Files: sent, Args: []string{"up", "-d"}}, nil)
	if !res.Success {
		t.Fatalf("compose run failed: %+v", res)
	}
	if string(gotCompose) != sent["docker-compose.yml"] {
		t.Fatalf("compose read %q, the host sent %q", gotCompose, sent["docker-compose.yml"])
	}
	if string(gotEnv) != sent[".env"] {
		t.Fatalf("compose interpolated from %q, the host sent %q", gotEnv, sent[".env"])
	}
	if dir := composeArgAfter(argv, "--project-directory"); dir != projectDir {
		t.Fatalf("--project-directory = %q, want the stack folder %q (argv %v)", dir, projectDir, argv)
	}
	if !strings.HasPrefix(composePath, filepath.Clean(a.cfg.DataDir)+string(filepath.Separator)) {
		t.Fatalf("compose file %q is not in the agent's own data dir", composePath)
	}
	if _, err := os.Stat(filepath.Dir(composePath)); !os.IsNotExist(err) {
		t.Fatalf("snapshot %q left behind: %v", filepath.Dir(composePath), err)
	}
}
