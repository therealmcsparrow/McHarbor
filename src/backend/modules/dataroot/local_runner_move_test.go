// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
)

// localMoveRunner is a containerised McHarbor whose data dir /app/data is bound from /opt/mcharbor.
func localMoveRunner(t *testing.T) (*hostRunner, []container.MountPoint) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the local runner serves Linux hosts only; these run in the golang Linux container")
	}
	dir := filepath.ToSlash(t.TempDir())
	mounts := []container.MountPoint{{Type: "bind", Source: "/opt/mcharbor", Destination: dir}}
	return &hostRunner{dataDir: dir}, mounts
}

func argAfter(args []string, flag string) string {
	i := slices.Index(args, flag)
	if i < 0 || i+1 >= len(args) {
		return ""
	}
	return args[i+1]
}

// TestLocalRunnerPlanBindsBothRootsReadOnly: the plan helper only reads; the throughput probe runs
// afterwards in a probe helper that binds the new root alone, read-write (planThroughput).
func TestLocalRunnerPlanBindsBothRootsReadOnly(t *testing.T) {
	h, mounts := localMoveRunner(t)
	body, _ := json.Marshal(PlanBody{From: "/srv/old", To: "/srv/new", Items: []PlanItem{{ID: "x", Rel: "a"}}}) //nolint:errcheck // fixed input
	cfg, host, err := h.moveHelper("sha256:img", OpPlan, body, mounts, "/var/lib/docker")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(host.Binds, []string{"/:/host:ro", "/srv/old:/srv/old:ro", "/srv/new:/srv/new:ro"}) {
		t.Fatalf("plan binds = %v, want both roots at identical paths, read-only", host.Binds)
	}
	if argAfter(cfg.Entrypoint, "--host-root") != "/" || slices.Contains(cfg.Entrypoint, "--data-dir") || !slices.Contains(cfg.Entrypoint, "--no-write-probe") {
		t.Fatalf("plan args = %v", cfg.Entrypoint)
	}
	if !host.ReadonlyRootfs || host.NetworkMode != "none" || !slices.Equal(host.CapDrop, []string{"ALL"}) {
		t.Fatalf("the move helper is not confined: %+v", host)
	}
}

func TestLocalRunnerMoveOpsBindBothRootsAndTheJournalAtIdenticalPaths(t *testing.T) {
	h, mounts := localMoveRunner(t)
	body, _ := json.Marshal(CopyBody{MoveRef: MoveRef{MoveID: "m1", ItemID: "i1"}, From: "/srv/old", To: "/srv/new", Rel: "a"}) //nolint:errcheck // fixed input
	cfg, host, err := h.moveHelper("sha256:img", OpCopy, body, mounts, "")
	if err != nil {
		t.Fatal(err)
	}
	journal := h.dataDir + "/dataroot/journal"
	want := []string{"/:/host:ro", "/opt/mcharbor/dataroot/journal:" + journal + ":rw", "/srv/old:/srv/old:rw", "/srv/new:/srv/new:rw"}
	if !slices.Equal(host.Binds, want) {
		t.Fatalf("copy binds = %v, want %v", host.Binds, want)
	}
	if argAfter(cfg.Entrypoint, "--data-dir") != h.dataDir || argAfter(cfg.Entrypoint, "--host-root") != "/" {
		t.Fatalf("copy args = %v", cfg.Entrypoint)
	}
	if !slices.Contains(cfg.Entrypoint, "/opt/mcharbor") {
		t.Fatalf("McHarbor's data on the host is not denied: %v", cfg.Entrypoint)
	}
	if st, err := os.Stat(filepath.FromSlash(journal)); err != nil || !st.IsDir() {
		t.Fatalf("journal folder not created: %v", err)
	}
}

func TestLocalRunnerReadsTheRootsOfALaterOpFromTheLocalJournal(t *testing.T) {
	h, mounts := localMoveRunner(t)
	dir := filepath.Join(filepath.FromSlash(h.journalDir()), "m1")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(JournalItem{MoveRef: MoveRef{MoveID: "m1", ItemID: "i1"}, Phase: PhaseSwitched, From: "/srv/old", To: "/srv/new", Rel: "a"}) //nolint:errcheck // fixed input
	if err := os.WriteFile(filepath.Join(dir, "i1.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{OpVerify, OpSeal, OpSwitched, OpDelete, OpRollback} {
		body := `{"moveId":"m1","itemId":"i1","newRoot":"/srv/new"}`
		_, host, err := h.moveHelper("sha256:img", op, []byte(body), mounts, "")
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		if !slices.Contains(host.Binds, "/srv/old:/srv/old:rw") || !slices.Contains(host.Binds, "/srv/new:/srv/new:rw") {
			t.Fatalf("%s binds = %v", op, host.Binds)
		}
	}
	_, host, err := h.moveHelper("sha256:img", OpRollback, []byte(`{"moveId":"m1","itemId":"never"}`), mounts, "")
	if err != nil || len(host.Binds) != 2 || host.Binds[0] != "/:/host:ro" || !strings.HasSuffix(host.Binds[1], "/dataroot/journal:rw") {
		t.Fatalf("an item the journal does not hold needs only the journal: %v %v", host.Binds, err)
	}
	for _, bad := range []string{`{"moveId":"../x","itemId":"i1"}`, `{"moveId":"m1","itemId":"a/b"}`} {
		if _, _, err := h.moveHelper("sha256:img", OpVerify, []byte(bad), mounts, ""); err == nil {
			t.Fatalf("id %s accepted", bad)
		}
	}
	if _, _, err := h.moveHelper("sha256:img", OpCopy, []byte(`{"moveId":"m1","itemId":"i2","from":"/srv/a:/x","to":"/srv/new","rel":"a"}`), mounts, ""); err == nil {
		t.Fatal("a root a bind spec misreads was accepted")
	}
}

// verifiedBinds returns the roots the helper's argv asks the agent to check against the host view.
func verifiedBinds(args []string) []string {
	var out []string
	for i, a := range args {
		if a == "--verify-bind" && i+1 < len(args) {
			out = append(out, args[i+1])
		}
	}
	return out
}

// Sec B1: Docker resolves a symlinked bind source, so the helper must prove each bound root is the
// directory /host<root> names without following a symlink, on every op and not only the copy.
func TestLocalRunnerMoveHelpersCheckEveryBoundRootAgainstTheHostView(t *testing.T) {
	h, mounts := localMoveRunner(t)
	dir := filepath.Join(filepath.FromSlash(h.journalDir()), "m1")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(JournalItem{MoveRef: MoveRef{MoveID: "m1", ItemID: "i1"}, Phase: PhaseSwitched, From: "/srv/old", To: "/srv/new", Rel: "a"}) //nolint:errcheck // fixed input
	if err := os.WriteFile(filepath.Join(dir, "i1.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	plan, _ := json.Marshal(PlanBody{From: "/srv/old", To: "/srv/new", Items: []PlanItem{{ID: "x", Rel: "a"}}})               //nolint:errcheck // fixed input
	cp, _ := json.Marshal(CopyBody{MoveRef: MoveRef{MoveID: "m1", ItemID: "i1"}, From: "/srv/old", To: "/srv/new", Rel: "a"}) //nolint:errcheck // fixed input
	ref := []byte(`{"moveId":"m1","itemId":"i1","newRoot":"/srv/new"}`)
	for op, body := range map[string][]byte{OpPlan: plan, OpCopy: cp, OpVerify: ref, OpSeal: ref, OpSwitched: ref, OpDelete: ref, OpRollback: ref} {
		cfg, host, err := h.moveHelper("sha256:img", op, body, mounts, "")
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		if !slices.Contains(host.Binds, "/:/host:ro") {
			t.Fatalf("%s binds = %v, want the host's / read-only at /host", op, host.Binds)
		}
		if argAfter(cfg.Entrypoint, "--bind-origin") != "/host" || !slices.Equal(verifiedBinds(cfg.Entrypoint), []string{"/srv/old", "/srv/new"}) {
			t.Fatalf("%s args = %v, want both roots checked against /host", op, cfg.Entrypoint)
		}
	}
	cfg, _, err := h.moveHelper("sha256:img", OpJournal, []byte(`{}`), mounts, "")
	if err != nil || len(verifiedBinds(cfg.Entrypoint)) != 0 {
		t.Fatalf("journal binds no root: %v %v", cfg.Entrypoint, err)
	}
}

// The agent code refuses a move whose roots its config.json does not name, so every move op's
// helper sees McHarbor's copy of it, read-only, at the path --data-dir points to.
func TestLocalRunnerMoveHelpersSeeTheRootsConfig(t *testing.T) {
	h, mounts := localMoveRunner(t)
	body, _ := json.Marshal(CopyBody{MoveRef: MoveRef{MoveID: "m1", ItemID: "i1"}, From: "/srv/old", To: "/srv/new", Rel: "a"}) //nolint:errcheck // fixed input
	_, host, err := h.moveHelper("sha256:img", OpCopy, body, mounts, "")
	if err != nil || slices.ContainsFunc(host.Binds, func(b string) bool { return strings.Contains(b, "config.json") }) {
		t.Fatalf("no config yet, binds = %v %v", host.Binds, err)
	}
	for _, root := range []string{"/srv/old", "/srv/new"} {
		cfg, _ := json.Marshal(ConfigBody{Root: root}) //nolint:errcheck // fixed input
		if _, err := h.Run(context.Background(), envAgent, OpConfig, cfg); err != nil {
			t.Fatal(err)
		}
	}
	_, host, err = h.moveHelper("sha256:img", OpCopy, body, mounts, "")
	want := "/opt/mcharbor/dataroot/config.json:" + h.dataDir + "/dataroot/config.json:ro"
	if err != nil || !slices.Contains(host.Binds, want) {
		t.Fatalf("binds = %v, want %s", host.Binds, want)
	}
}

// TestLocalMoveOpIsAcceptedAfterARootChange runs the real one-shot agent natively (the Linux
// container builds it and names it in MCHARBOR_TEST_AGENT_BIN): a copy between the previous and
// the current root passes the agent's roots-history check once McHarbor wrote the config.
func TestLocalMoveOpIsAcceptedAfterARootChange(t *testing.T) {
	bin := os.Getenv("MCHARBOR_TEST_AGENT_BIN")
	if bin == "" || runtime.GOOS != "linux" || os.Geteuid() != 0 {
		t.Skip("needs the agent binary and root, in the golang Linux container")
	}
	base := filepath.Join("/srv", "dr-"+filepath.Base(t.TempDir()))
	oldRoot, newRoot := base+"/old", base+"/new"
	for _, d := range []string{oldRoot + "/app", newRoot} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) }) //nolint:errcheck // test teardown
	if err := os.WriteFile(oldRoot+"/app/data.txt", []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := &hostRunner{
		dataDir: filepath.ToSlash(t.TempDir()), inContainer: func() bool { return false }, binary: func() string { return bin },
		euid: os.Geteuid, exec: execAgent,
		info: func(context.Context, string) (daemonInfo, error) {
			return daemonInfo{ID: "d", DockerRootDir: "/var/lib/docker"}, nil
		},
		engineID: func(string) (string, error) { return "d", nil },
	}
	cp, _ := json.Marshal(CopyBody{MoveRef: MoveRef{MoveID: "m1", ItemID: "i1"}, From: oldRoot, To: newRoot, Rel: "app"}) //nolint:errcheck // fixed input
	push := func(root string) {
		body, _ := json.Marshal(ConfigBody{Root: root}) //nolint:errcheck // fixed input
		if _, err := h.Run(context.Background(), envAgent, OpConfig, body); err != nil {
			t.Fatal(err)
		}
	}
	push(oldRoot)
	if _, err := h.Run(context.Background(), envAgent, OpCopy, cp); err == nil {
		t.Fatal("a copy into a root that is not current was accepted")
	}
	push(newRoot)
	if _, err := h.Run(context.Background(), envAgent, OpCopy, cp); err != nil {
		t.Fatalf("copy after the root change: %v", err)
	}
	if b, err := os.ReadFile(newRoot + "/app/data.txt"); err != nil || string(b) != "payload" {
		t.Fatalf("copied file: %q %v", b, err)
	}
}

// TestHelperArgvRefusesASymlinkedRoot runs the real agent with the exact argv a move helper gets,
// in a container laid out like one (MCHARBOR_TEST_HELPER_VIEW): /srv/old and /srv/new are bound
// and seen again at /host/srv/{old,new}; /srv/lnk is the new volume too, but /host/srv/lnk is a
// symlink to it, which is what Docker resolves a symlinked bind source to (sec B1).
func TestHelperArgvRefusesASymlinkedRoot(t *testing.T) {
	bin := os.Getenv("MCHARBOR_TEST_AGENT_BIN")
	if bin == "" || os.Getenv("MCHARBOR_TEST_HELPER_VIEW") == "" {
		t.Skip("needs the agent binary and the helper layout, in the golang Linux container")
	}
	h := &hostRunner{dataDir: filepath.ToSlash(t.TempDir())}
	if err := os.MkdirAll("/srv/old/app", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("/srv/old/app/data.txt", []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	copyTo := func(item, to string) error {
		t.Helper()
		for _, root := range []string{"/srv/old", to} {
			cfg, _ := json.Marshal(ConfigBody{Root: root}) //nolint:errcheck // fixed input
			if _, err := h.Run(context.Background(), envAgent, OpConfig, cfg); err != nil {
				t.Fatal(err)
			}
		}
		body, _ := json.Marshal(CopyBody{MoveRef: MoveRef{MoveID: "m1", ItemID: item}, From: "/srv/old", To: to, Rel: "app"}) //nolint:errcheck // fixed input
		cfg, _, err := h.moveHelper("sha256:img", OpCopy, body, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		out, err := execAgent(context.Background(), bin, cfg.Entrypoint[4:], body)
		if err != nil {
			return err
		}
		_, err = decodeRunnerOutput(out)
		return err
	}
	if err := copyTo("i1", "/srv/new"); err != nil {
		t.Fatalf("matching roots: %v", err)
	}
	if b, err := os.ReadFile("/srv/new/app/data.txt"); err != nil || string(b) != "payload" {
		t.Fatalf("copied file: %q %v", b, err)
	}
	if err := os.RemoveAll("/srv/new/app"); err != nil {
		t.Fatal(err)
	}
	err := copyTo("i2", "/srv/lnk")
	if code := agentCode(err); code != "root_mismatch" {
		t.Fatalf("symlinked root: %v (code %q), want root_mismatch", err, code)
	}
	if CodeForAgent("root_mismatch") != ErrDataRootRootMismatch {
		t.Fatal("root_mismatch is not mapped")
	}
	if _, err := os.Stat("/srv/new/app"); !os.IsNotExist(err) {
		t.Fatalf("the refused copy wrote into the root: %v", err)
	}
}

func TestLocalTimeoutsFollowTheOp(t *testing.T) {
	if localTimeoutFor(OpCopy) != moveOpTimeout || localTimeoutFor(OpPlan) != planTimeout || localTimeoutFor(OpValidate) != localTimeout {
		t.Fatal("local op timeouts")
	}
}
