// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// fakeDataRootState builds a state whose filesystem is the in-memory fake, so the op
// dispatcher is tested on every OS; the real filesystem is covered by the Linux tests.
func fakeDataRootState(t *testing.T, fsys *fakeDataRootFS, envRoot string) *dataRootState {
	t.Helper()
	cfg := Config{DataDir: t.TempDir(), ComposeDir: "/var/lib/mcharbor-agent/compose", DataRoot: envRoot}
	s := newDataRootState(cfg, InstallKindNative, quietLogger())
	s.newFS = func(string) (dataRootFS, error) { return fsys, nil }
	return s
}

func runDataRootOp(t *testing.T, s *dataRootState, op string, body any) ([]byte, *dataRootOpError) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return s.handle(context.Background(), op, raw)
}

func TestDataRootConfigPersistsAndReloads(t *testing.T) {
	fsys := newFakeDataRootFS()
	fsys.dir("/srv/data", 0, 0o755)
	s := fakeDataRootState(t, fsys, "")

	out, opErr := runDataRootOp(t, s, OpConfig, ConfigBody{Root: "/srv/data/", GraceHours: 6})
	if opErr != nil {
		t.Fatalf("config refused: %+v", opErr)
	}
	var res ConfigResult
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatal(err)
	}
	if !res.Active || res.Resolved != "/srv/data" {
		t.Fatalf("config result = %+v, want active /srv/data", res)
	}

	raw, err := os.ReadFile(filepath.Join(s.dataDir, "dataroot", "config.json"))
	if err != nil {
		t.Fatalf("config not persisted: %v", err)
	}
	var saved dataRootConfig
	if err := json.Unmarshal(raw, &saved); err != nil || saved.Root != "/srv/data" || saved.GraceHours != 6 {
		t.Fatalf("persisted %s (%v), want root /srv/data grace 6", raw, err)
	}

	again := newDataRootState(Config{DataDir: s.dataDir}, InstallKindNative, quietLogger())
	if got := again.active(); got != "/srv/data" {
		t.Fatalf("a restarted agent applies %q, want the pushed /srv/data", got)
	}
}

func TestDataRootConfigRefusesADeniedRootAndKeepsTheOld(t *testing.T) {
	fsys := newFakeDataRootFS()
	fsys.dir("/srv/data", 0, 0o755)
	fsys.dir("/etc", 0, 0o755)
	s := fakeDataRootState(t, fsys, "")
	if _, opErr := runDataRootOp(t, s, OpConfig, ConfigBody{Root: "/srv/data"}); opErr != nil {
		t.Fatalf("first config refused: %+v", opErr)
	}
	_, opErr := runDataRootOp(t, s, OpConfig, ConfigBody{Root: "/etc"})
	if opErr == nil || opErr.Code != dataRootCodeDeniedPath {
		t.Fatalf("config /etc = %+v, want %s", opErr, dataRootCodeDeniedPath)
	}
	if got := s.active(); got != "/srv/data" {
		t.Fatalf("a refused config changed the active root to %q", got)
	}
}

func TestDataRootConfigClearOverridesTheEnvRoot(t *testing.T) {
	fsys := newFakeDataRootFS()
	fsys.dir("/srv/env", 0, 0o755)
	s := fakeDataRootState(t, fsys, "/srv/env")
	if got := s.active(); got != "/srv/env" {
		t.Fatalf("with nothing pushed the active root is %q, want MCHARBOR_DATA_ROOT /srv/env", got)
	}
	out, opErr := runDataRootOp(t, s, OpConfig, ConfigBody{Root: ""})
	if opErr != nil {
		t.Fatalf("clear refused: %+v", opErr)
	}
	var res ConfigResult
	if err := json.Unmarshal(out, &res); err != nil || res.Active || res.Resolved != "" {
		t.Fatalf("clear result %s (%v), want inactive", out, err)
	}
	if got := s.active(); got != "" {
		t.Fatalf("after an explicit clear the active root is %q, want none", got)
	}
}

func TestDataRootEnvRootThatIsDeniedIsNotActive(t *testing.T) {
	s := fakeDataRootState(t, newFakeDataRootFS(), "/var")
	if got := s.active(); got != "" {
		t.Fatalf("MCHARBOR_DATA_ROOT=/var became active as %q", got)
	}
}

func TestDataRootUnknownOpsAreUnsupported(t *testing.T) {
	s := fakeDataRootState(t, newFakeDataRootFS(), "")
	for _, op := range []string{OpCancel, "bogus", ""} {
		_, opErr := runDataRootOp(t, s, op, map[string]string{})
		if opErr == nil || opErr.Code != dataRootCodeUnsupported {
			t.Errorf("op %q = %+v, want %s", op, opErr, dataRootCodeUnsupported)
		}
	}
}

func TestDataRootValidateOpReturnsTheResultNotAnOpError(t *testing.T) {
	s := fakeDataRootState(t, newFakeDataRootFS(), "")
	out, opErr := runDataRootOp(t, s, OpValidate, ValidateBody{Path: "/srv/missing"})
	if opErr != nil {
		t.Fatalf("validate of a missing path is an op error %+v; it must be a result", opErr)
	}
	var res ValidateResult
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatal(err)
	}
	if res.OK || !hasCheck(res.Errors, dataRootCodeMissing) {
		t.Fatalf("validate result %+v, want not ok with %s", res, dataRootCodeMissing)
	}
}

func TestDataRootMkdirOnlyBeneathTheActiveRoot(t *testing.T) {
	fsys := newFakeDataRootFS()
	fsys.dir("/srv/data", 0, 0o755)
	fsys.dir("/srv/other", 0, 0o755)
	s := fakeDataRootState(t, fsys, "")
	if _, opErr := runDataRootOp(t, s, OpConfig, ConfigBody{Root: "/srv/data"}); opErr != nil {
		t.Fatalf("config refused: %+v", opErr)
	}

	out, opErr := runDataRootOp(t, s, OpMkdir, MkdirBody{Root: "/srv/data", Rel: "nextcloud"})
	if opErr != nil {
		t.Fatalf("mkdir refused: %+v", opErr)
	}
	var res MkdirResult
	if err := json.Unmarshal(out, &res); err != nil || res.Path != "/srv/data/nextcloud" {
		t.Fatalf("mkdir result %s (%v)", out, err)
	}
	if _, opErr := runDataRootOp(t, s, OpMkdir, MkdirBody{Root: "/srv/data/nextcloud", Rel: "config"}); opErr != nil {
		t.Fatalf("mkdir one level below a workload folder refused: %+v", opErr)
	}

	for _, bad := range []MkdirBody{
		{Root: "/srv/other", Rel: "x"},
		{Root: "/srv", Rel: "data"},
		{Root: "/srv/data", Rel: "../other"},
		{Root: "/srv/data", Rel: "a/b"},
		{Root: "/srv/data", Rel: ".."},
		{Root: "/srv/data", Rel: ""},
		{Root: "/srv/data/../other", Rel: "x"},
	} {
		if _, opErr := runDataRootOp(t, s, OpMkdir, bad); opErr == nil {
			t.Errorf("mkdir %+v was allowed", bad)
		}
	}
}

func TestDataRootMkdirWithoutAnActiveRootIsRefused(t *testing.T) {
	fsys := newFakeDataRootFS()
	fsys.dir("/srv/data", 0, 0o755)
	s := fakeDataRootState(t, fsys, "")
	if _, opErr := runDataRootOp(t, s, OpMkdir, MkdirBody{Root: "/srv/data", Rel: "x"}); opErr == nil {
		t.Fatal("mkdir with no active root was allowed")
	}
}

func TestDataRootHello(t *testing.T) {
	fsys := newFakeDataRootFS()
	fsys.dir("/srv/data", 0, 0o755)
	s := fakeDataRootState(t, fsys, "")
	nas := func() (string, string) { return "/mnt/user/appdata", dataRootPlatformUnraid }

	h := s.hello(nas)
	if h.Active != "" || h.Suggested != "/mnt/user/appdata" || h.Platform != dataRootPlatformUnraid || h.InstallKind != InstallKindNative {
		t.Fatalf("hello before config = %+v", h)
	}
	if _, opErr := runDataRootOp(t, s, OpConfig, ConfigBody{Root: "/srv/data"}); opErr != nil {
		t.Fatal(opErr)
	}
	if h := s.hello(nas); h.Active != "/srv/data" || h.Suggested != "/mnt/user/appdata" {
		t.Fatalf("hello after config = %+v; the suggestion must never replace or become the active root", h)
	}

	env := fakeDataRootState(t, fsys, "/srv/data")
	if h := env.hello(nas); h.Active != "/srv/data" || h.Suggested != "/srv/data" || h.Platform != dataRootPlatformAgentEnv {
		t.Fatalf("hello with MCHARBOR_DATA_ROOT = %+v", h)
	}
}

func TestDataRootCapabilityIsLinuxOnly(t *testing.T) {
	if caps := dataRootCapabilities("linux"); !slices.Equal(caps, []string{CapabilityDataRoot, CapabilityDataRootMove}) {
		t.Fatalf("linux capabilities %v, want %s and %s", caps, CapabilityDataRoot, CapabilityDataRootMove)
	}
	for _, goos := range []string{"windows", "darwin", "freebsd"} {
		if caps := dataRootCapabilities(goos); len(caps) != 0 {
			t.Errorf("%s reports %v", goos, caps)
		}
	}
}

func TestDataRootRequestsRunAndCancel(t *testing.T) {
	fsys := newFakeDataRootFS()
	fsys.dir("/srv/data", 0, 0o755)
	block := make(chan struct{})
	fsys.statfsHook = func() { <-block }
	s := fakeDataRootState(t, fsys, "")
	reqs := newDataRootRequests()

	replies := make(chan *DataRootPayload, 2)
	send := func(id string, p *DataRootPayload) { replies <- p }
	body, err := json.Marshal(ValidateBody{Path: "/srv/data"})
	if err != nil {
		t.Fatal(err)
	}
	reqs.start(context.Background(), s, "r1", &DataRootPayload{Op: OpValidate, Body: body}, send, nil)
	reqs.start(context.Background(), s, "r1", &DataRootPayload{Op: OpCancel}, send, nil)

	select {
	case p := <-replies:
		if p.ErrorCode != dataRootCodeCancelled {
			t.Fatalf("cancelled request answered %+v, want %s", p, dataRootCodeCancelled)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a cancelled request never answered")
	}
	close(block)
	reqs.wait()
	if n := reqs.running(); n != 0 {
		t.Fatalf("%d requests still tracked after they ended", n)
	}
}

// TestDataRootValidateAndConfigAskTheDaemonForItsRoot: both ops refuse a root inside the
// daemon's DockerRootDir, and a daemon that cannot answer leaves the static list in force.
func TestDataRootValidateAndConfigAskTheDaemonForItsRoot(t *testing.T) {
	fsys := newFakeDataRootFS()
	fsys.dir("/srv/docker/volumes", 0, 0o755)
	fsys.dir("/srv/data", 0, 0o755)
	s := fakeDataRootState(t, fsys, "")
	asked := 0
	s.dockerRoot = func(ctx context.Context) string {
		asked++
		if ctx == nil {
			t.Fatal("the daemon must be asked with the request context")
		}
		return "/srv/docker"
	}
	out, opErr := runDataRootOp(t, s, OpValidate, ValidateBody{Path: "/srv/docker/volumes"})
	if opErr != nil {
		t.Fatal(opErr)
	}
	var res ValidateResult
	if err := json.Unmarshal(out, &res); err != nil || res.OK || !hasCheck(res.Errors, dataRootCodeDeniedPath) {
		t.Fatalf("validate = %s (%v), want denied_path", out, err)
	}
	if _, opErr := runDataRootOp(t, s, OpConfig, ConfigBody{Root: "/srv"}); opErr == nil || opErr.Code != dataRootCodeDeniedPath {
		t.Fatalf("config above the Docker root = %+v, want denied_path", opErr)
	}
	if _, opErr := runDataRootOp(t, s, OpConfig, ConfigBody{Root: "/srv/data"}); opErr != nil {
		t.Fatalf("config of a sibling refused: %+v", opErr)
	}
	if asked < 3 {
		t.Fatalf("daemon asked %d times, want once per op", asked)
	}
	s.dockerRoot = func(context.Context) string { return "" }
	if _, opErr := runDataRootOp(t, s, OpConfig, ConfigBody{Root: "/srv/docker/volumes"}); opErr != nil {
		t.Fatalf("an unknown Docker root must not refuse on its own: %+v", opErr)
	}
}

func TestParseDockerRootDir(t *testing.T) {
	cases := map[string]string{
		`{"ID":"x","DockerRootDir":"/mnt/user/system/docker"}`: "/mnt/user/system/docker",
		`{"DockerRootDir":"relative"}`:                         "",
		`{"DockerRootDir":"/a/../b"}`:                          "",
		`{}`:                                                   "",
		`not json`:                                             "",
	}
	for in, want := range cases {
		if got := parseDockerRootDir([]byte(in)); got != want {
			t.Errorf("parseDockerRootDir(%s) = %q, want %q", in, got, want)
		}
	}
}

// An env root is held to the same wildcard rule as a validated one: /mnt/data is kept, and
// /mnt/tank is dropped only because ix-applications sits beneath it.
func TestEnvRootWildcardDenyLooksOnDisk(t *testing.T) {
	fsys := newFakeDataRootFS()
	fsys.dir("/mnt/data", 0, 0o755)
	fsys.dir("/mnt/tank/ix-applications", 0, 0o755)

	if got := fakeDataRootState(t, fsys, "/mnt/data").envActive(); got != "/mnt/data" {
		t.Fatalf("env root /mnt/data dropped: envActive() = %q", got)
	}
	if got := fakeDataRootState(t, fsys, "/mnt/tank").envActive(); got != "" {
		t.Fatalf("env root /mnt/tank kept although ix-applications is beneath it: %q", got)
	}
}

// TestDataRootConfigKeepsTheRootsHistory pins what the move ops trust: each root the agent was
// configured with before the current one, kept across a restart, a grace change and a clear.
func TestDataRootConfigKeepsTheRootsHistory(t *testing.T) {
	fsys := newFakeDataRootFS()
	for _, d := range []string{"/srv/a", "/srv/b", "/srv/c"} {
		fsys.dir(d, 0, 0o755)
	}
	s := fakeDataRootState(t, fsys, "")
	for _, root := range []string{"/srv/a", "/srv/b", "/srv/c", "/srv/c"} {
		if _, opErr := runDataRootOp(t, s, OpConfig, ConfigBody{Root: root, GraceHours: 1}); opErr != nil {
			t.Fatalf("config %s: %+v", root, opErr)
		}
	}
	cur, prev := s.moveRootsConfig()
	if cur != "/srv/c" || !slices.Equal(prev, []string{"/srv/a", "/srv/b"}) {
		t.Fatalf("roots = %q %q, want /srv/c with previous /srv/a /srv/b", cur, prev)
	}
	again := newDataRootState(Config{DataDir: s.dataDir}, InstallKindNative, quietLogger())
	if cur, prev := again.moveRootsConfig(); cur != "/srv/c" || !slices.Equal(prev, []string{"/srv/a", "/srv/b"}) {
		t.Fatalf("after a restart roots = %q %q", cur, prev)
	}
	if _, opErr := runDataRootOp(t, s, OpConfig, ConfigBody{Root: "/srv/a"}); opErr != nil {
		t.Fatal(opErr)
	}
	if cur, prev := s.moveRootsConfig(); cur != "/srv/a" || !slices.Equal(prev, []string{"/srv/b", "/srv/c"}) {
		t.Fatalf("back to /srv/a: roots = %q %q", cur, prev)
	}
	if _, opErr := runDataRootOp(t, s, OpConfig, ConfigBody{}); opErr != nil {
		t.Fatal(opErr)
	}
	if cur, prev := s.moveRootsConfig(); cur != "" || !slices.Equal(prev, []string{"/srv/b", "/srv/c", "/srv/a"}) {
		t.Fatalf("cleared: roots = %q %q", cur, prev)
	}
}

// TestDataRootEnvRootJoinsTheHistory covers an agent started with MCHARBOR_DATA_ROOT and no push
// yet: the env root is what workloads were placed under, so it is a previous root once replaced.
func TestDataRootEnvRootJoinsTheHistory(t *testing.T) {
	fsys := newFakeDataRootFS()
	fsys.dir("/srv/env", 0, 0o755)
	fsys.dir("/srv/new", 0, 0o755)
	s := fakeDataRootState(t, fsys, "/srv/env")
	if _, opErr := runDataRootOp(t, s, OpConfig, ConfigBody{Root: "/srv/new"}); opErr != nil {
		t.Fatal(opErr)
	}
	if cur, prev := s.moveRootsConfig(); cur != "/srv/new" || !slices.Equal(prev, []string{"/srv/env"}) {
		t.Fatalf("roots = %q %q", cur, prev)
	}
}

// TestDataRootHistoryIsBoundedButKeepsRootsOfOpenMoves: the oldest roots drop out after 16, except
// one an unfinished journal item still names, which a later delete or rollback must be able to use.
func TestDataRootHistoryIsBoundedButKeepsRootsOfOpenMoves(t *testing.T) {
	fsys := newFakeDataRootFS()
	roots := make([]string, 0, 22)
	for i := range 22 {
		r := fmt.Sprintf("/srv/r%02d", i)
		fsys.dir(r, 0, 0o755)
		roots = append(roots, r)
	}
	s := fakeDataRootState(t, fsys, "")
	for i, r := range roots {
		if _, opErr := runDataRootOp(t, s, OpConfig, ConfigBody{Root: r}); opErr != nil {
			t.Fatalf("config %s: %+v", r, opErr)
		}
		if i == 1 {
			// r00 -> r01 is still in its grace window; r01 -> r02 finished.
			for _, j := range []JournalItem{
				{MoveRef: MoveRef{MoveID: "open", ItemID: "i"}, Phase: PhaseSwitched, From: roots[0], To: roots[1], Rel: "app"},
				{MoveRef: MoveRef{MoveID: "done", ItemID: "i"}, Phase: PhaseDone, From: roots[2], To: roots[3], Rel: "app"},
			} {
				if err := s.writeJournal(j); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	_, prev := s.moveRootsConfig()
	if len(prev) != dataRootMaxPreviousRoots {
		t.Fatalf("history holds %d roots, want %d: %v", len(prev), dataRootMaxPreviousRoots, prev)
	}
	for _, r := range roots[:2] {
		if !slices.Contains(prev, r) {
			t.Errorf("%s dropped while a journal item still names it: %v", r, prev)
		}
	}
	if slices.Contains(prev, roots[2]) || !slices.Contains(prev, roots[20]) || slices.Contains(prev, roots[21]) {
		t.Errorf("history %v: want the oldest finished roots dropped, the newest kept, the current one out", prev)
	}
}
