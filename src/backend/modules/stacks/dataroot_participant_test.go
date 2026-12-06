// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/selfguard"
)

// TestParticipantRewritesOnlyPathsUnderTheOldPrefix is § 8.1 step 4: every bind source under
// the old root moves, in every syntax compose accepts, while a sibling prefix, a relative bind,
// a named volume and the file's comments and layout stay byte for byte.
func TestParticipantRewritesOnlyPathsUnderTheOldPrefix(t *testing.T) {
	in := `# operator notes stay
services:
  web:
    image: nginx
    volumes:
      - /srv/data/web/html:/usr/share/nginx/html:ro   # trailing comment
      - "/srv/data/web/conf:/etc/nginx/conf.d"
      - '/srv/data:/all'
      - /srv/data2/other:/other
      - ./rel:/rel
      - named:/named
      - type: bind
        source: /srv/data/web/logs
        target: /logs
      - {type: bind, source: "/srv/data/web/x", target: /x}
    env_file: /srv/data/web/app.env
  db:
    image: postgres
    volumes: ["/srv/data/db:/var/lib/postgresql/data", "/srv/database:/keep"]
secrets:
  token:
    file: /srv/data/secrets/token
volumes:
  named: {}
`
	want := strings.NewReplacer(
		"- /srv/data/web/html", "- /mnt/new/web/html",
		`"/srv/data/web/conf`, `"/mnt/new/web/conf`,
		`'/srv/data:/all'`, `'/mnt/new:/all'`,
		"source: /srv/data/web/logs", "source: /mnt/new/web/logs",
		`source: "/srv/data/web/x"`, `source: "/mnt/new/web/x"`,
		"env_file: /srv/data/web/app.env", "env_file: /mnt/new/web/app.env",
		`["/srv/data/db:`, `["/mnt/new/db:`,
		"file: /srv/data/secrets/token", "file: /mnt/new/secrets/token",
	).Replace(in)
	got, err := rewriteComposeBinds([]byte(in), "/srv/data", "/mnt/new")
	if err != nil {
		t.Fatalf("rewriteComposeBinds: %v", err)
	}
	if string(got) != want {
		t.Fatalf("rewritten compose:\n%s\nwant:\n%s", got, want)
	}
	if strings.Contains(string(got), "/mnt/new2") || !strings.Contains(string(got), "/srv/data2/other:/other") || !strings.Contains(string(got), "/srv/database:/keep") {
		t.Fatalf("a sibling prefix was rewritten:\n%s", got)
	}

	back, err := rewriteComposeBinds(got, "/mnt/new", "/srv/data")
	if err != nil || string(back) != in {
		t.Fatalf("rolling back did not restore the original byte for byte (%v):\n%s", err, back)
	}
}

// TestParticipantRefusesComposeItCannotParse: a move must never redeploy a file it could
// only half understand, so each of these is refused and the stack row is left alone.
func TestParticipantRefusesComposeItCannotParse(t *testing.T) {
	cases := map[string]struct {
		compose string
		want    error
	}{
		"not yaml":            {"services: [\n  web: {", errComposeUnparsed},
		"not a mapping":       {"- a\n- b\n", errComposeUnparsed},
		"include":             {"include:\n  - /srv/data/other.yml\nservices:\n  a:\n    image: x\n", errComposeInclude},
		"extends file":        {"services:\n  a:\n    extends:\n      file: base.yml\n      service: b\n", errComposeInclude},
		"interpolated bind":   {"services:\n  a:\n    image: x\n    volumes:\n      - ${DATA}/a:/a\n", errComposeInterpolated},
		"block scalar":        {"services:\n  a:\n    image: x\n    volumes:\n      - >-\n        /srv/data/a:/a\n", errComposeUnparsed},
		"traversal in a bind": {"services:\n  a:\n    image: x\n    volumes:\n      - /srv/data/../etc:/a\n", errComposeUnparsed},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := rewriteComposeBinds([]byte(tc.compose), "/srv/data", "/mnt/new"); !errors.Is(err, tc.want) {
				t.Fatalf("rewriteComposeBinds error = %v, want %v", err, tc.want)
			}
		})
	}

	svc, _ := sgService(t)
	ran := false
	svc.composeRunner = func(*exec.Cmd) error { ran = true; return nil }
	id := createStackOn(t, svc, "broken", "envBBB", "include:\n  - x.yml\nservices:\n  a:\n    image: busybox\n")
	p := NewDataRootParticipant(svc)
	err := p.Repoint(context.Background(), "envBBB", dr.Workload{Kind: "stack", Ref: id, Name: "broken"}, "/srv/data", "/mnt/new")
	if !errors.Is(err, errComposeInclude) {
		t.Fatalf("Repoint error = %v, want the include refusal", err)
	}
	if ran {
		t.Fatal("a refused repoint still ran compose")
	}
}

// TestParticipantRepointRedeploysThroughTheGuardedPath: the redeploy is the v1 `up -d`, run
// from a McHarbor-only snapshot of the rewritten file (F1/F1b), with the row's data_dir moved.
func TestParticipantRepointRedeploysThroughTheGuardedPath(t *testing.T) {
	svc, _ := sgService(t)
	compose := "services:\n  a:\n    image: busybox\n    volumes:\n      - /srv/data/app:/data\n      - /srv/data2/keep:/keep\n"
	id := createStackOn(t, svc, "app", "envBBB", compose)
	if _, err := svc.db.Exec("UPDATE stacks SET data_dir = '/srv/data/app' WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	var argv []string
	var ranCompose []byte
	svc.composeRunner = func(cmd *exec.Cmd) error {
		argv = cmd.Args
		f, _ := argAfter(cmd.Args, "-f")
		var err error
		ranCompose, err = os.ReadFile(f)
		return err
	}
	p := NewDataRootParticipant(svc)
	w := dr.Workload{Kind: "stack", Ref: id, Name: "app"}
	if err := p.Repoint(context.Background(), "envBBB", w, "/srv/data", "/mnt/new"); err != nil {
		t.Fatalf("Repoint: %v", err)
	}
	wantCompose := "services:\n  a:\n    image: busybox\n    volumes:\n      - /mnt/new/app:/data\n      - /srv/data2/keep:/keep\n"
	if string(ranCompose) != wantCompose {
		t.Fatalf("compose ran with:\n%s\nwant:\n%s", ranCompose, wantCompose)
	}
	if n := len(argv); n < 2 || argv[n-2] != "up" || argv[n-1] != "-d" {
		t.Fatalf("redeploy argv = %v, want ... up -d", argv)
	}
	if f, _ := argAfter(argv, "-f"); !strings.HasPrefix(f, filepath.Join(svc.dataDir, "compose-runs")) {
		t.Fatalf("compose did not run from the snapshot: -f %q", f)
	}
	var dataDir, projectPath string
	if err := svc.db.QueryRow("SELECT data_dir, project_path FROM stacks WHERE id = ?", id).Scan(&dataDir, &projectPath); err != nil {
		t.Fatal(err)
	}
	if dataDir != "/mnt/new/app" {
		t.Fatalf("data_dir = %q, want /mnt/new/app", dataDir)
	}
	stored, err := os.ReadFile(filepath.Join(projectPath, "docker-compose.yml"))
	if err != nil || string(stored) != wantCompose {
		t.Fatalf("stored compose = %q, %v", stored, err)
	}
}

// TestParticipantRepointStillRefusesASocketBind is F2/B2 for stacks: after the rewrite the
// host-access guard reads the final file on McHarbor's own environment, and a move running
// with nobody behind it cannot vouch for a docker socket bind.
func TestParticipantRepointStillRefusesASocketBind(t *testing.T) {
	svc, _ := sgService(t)
	compose := "services:\n  a:\n    image: busybox\n    volumes:\n      - /srv/data/app:/data\n      - /var/run/docker.sock:/var/run/docker.sock\n"
	id := createStackOn(t, svc, "sock", "envAAA", compose)
	ran := false
	svc.composeRunner = func(*exec.Cmd) error { ran = true; return nil }
	p := NewDataRootParticipant(svc)
	w := dr.Workload{Kind: "stack", Ref: id, Name: "sock"}
	for name, ctx := range map[string]context.Context{
		"no decision":     context.Background(),
		"denied decision": selfguard.WithDecision(context.Background(), false),
	} {
		err := p.Repoint(ctx, "envAAA", w, "/srv/data", "/mnt/new")
		var ref *selfguard.Refusal
		if !errors.As(err, &ref) {
			t.Fatalf("%s: Repoint error = %v, want a host_self refusal", name, err)
		}
		if ran {
			t.Fatalf("%s: compose ran past the guard", name)
		}
	}
	var projectPath string
	if err := svc.db.QueryRow("SELECT project_path FROM stacks WHERE id = ?", id).Scan(&projectPath); err != nil {
		t.Fatal(err)
	}
	if stored, err := os.ReadFile(filepath.Join(projectPath, "docker-compose.yml")); err != nil || string(stored) != compose {
		t.Fatalf("a refused repoint left the rewritten file behind: %q, %v", stored, err)
	}
}

// TestParticipantListsStacksUnderTheRoot: a stack is listed by its data_dir or a bind under
// the root, never for a sibling prefix, and one whose binds it cannot read is listed as not
// movable rather than dropped.
func TestParticipantListsStacksUnderTheRoot(t *testing.T) {
	svc, _ := sgService(t)
	pinned := createStackOn(t, svc, "pinned", "envBBB", "services:\n  a:\n    image: x\n")
	if _, err := svc.db.Exec("UPDATE stacks SET data_dir = '/srv/data/pinned' WHERE id = ?", pinned); err != nil {
		t.Fatal(err)
	}
	bound := createStackOn(t, svc, "bound", "envBBB", "services:\n  a:\n    image: x\n    volumes:\n      - /srv/data/bound/db:/db\n      - /srv/data/bound/db/sub:/sub\n      - /opt/x:/x\n")
	createStackOn(t, svc, "sibling", "envBBB", "services:\n  a:\n    image: x\n    volumes:\n      - /srv/data2/s:/s\n")
	createStackOn(t, svc, "elsewhere", "envAAA", "services:\n  a:\n    image: x\n    volumes:\n      - /srv/data/e:/e\n")
	odd := createStackOn(t, svc, "odd", "envBBB", "services:\n  a:\n    image: x\n    volumes:\n      - /srv/data/odd:/o\n      - ${X}:/x\n")

	vol := createStackOn(t, svc, "vol", "envBBB", "services:\n  a:\n    image: x\n    volumes:\n      - db:/db\nvolumes:\n  db:\n    driver: local\n    driver_opts: {type: none, o: bind, device: /srv/data/vol/db}\n")

	got, err := NewDataRootParticipant(svc).List(context.Background(), "envBBB", "/srv/data/")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	byRef := map[string]dr.Workload{}
	for _, w := range got {
		byRef[w.Ref] = w
	}
	if len(got) != 4 {
		t.Fatalf("listed %d workloads, want pinned, bound, odd and vol: %+v", len(got), got)
	}
	if w := byRef[vol]; w.Movable || w.Reason != ReasonNamedVolume || !slices.Equal(w.Paths, []string{"/srv/data/vol/db"}) {
		t.Fatalf("vol = %+v, want not movable with %s", w, ReasonNamedVolume)
	}
	err = NewDataRootParticipant(svc).Repoint(context.Background(), "envBBB", dr.Workload{Kind: "stack", Ref: vol}, "/srv/data", "/mnt/new")
	if !errors.Is(err, errNamedVolumeUnderRoot) {
		t.Fatalf("Repoint of a bind-backed named volume = %v, want a refusal", err)
	}
	if w := byRef[pinned]; !w.Movable || w.Kind != "stack" || w.Name != "pinned" || !slices.Equal(w.Paths, []string{"/srv/data/pinned"}) {
		t.Fatalf("pinned = %+v", w)
	}
	if w := byRef[bound]; !w.Movable || !slices.Equal(w.Paths, []string{"/srv/data/bound/db"}) {
		t.Fatalf("bound = %+v", w)
	}
	if w := byRef[odd]; w.Movable || w.Reason != ReasonComposeInterpolated {
		t.Fatalf("odd = %+v, want not movable with %s", w, ReasonComposeInterpolated)
	}
}

// TestParticipantRebasesAPinnedStackFolder: a local pinned stack's compose files live in its
// data folder, so the project path moves with data_dir; an agent's mirror stays where it is.
func TestParticipantRebasesAPinnedStackFolder(t *testing.T) {
	cases := []struct {
		name                     string
		project, dataDir         string
		agent                    bool
		wantProject, wantDataDir string
	}{
		{"local pinned", "/srv/data/web", "/srv/data/web", false, "/mnt/new/web", "/mnt/new/web"},
		{"agent pinned", "/app/data/stacks/web", "/srv/data/web", true, "/app/data/stacks/web", "/mnt/new/web"},
		{"legacy", "/app/data/stacks/web", "", false, "/app/data/stacks/web", ""},
		{"sibling", "/srv/data2/web", "/srv/data2/web", false, "/srv/data2/web", "/srv/data2/web"},
	}
	for _, tc := range cases {
		project, dataDir := repointStackPaths(tc.project, tc.dataDir, tc.agent, "/srv/data", "/mnt/new")
		if project != tc.wantProject || dataDir != tc.wantDataDir {
			t.Fatalf("%s: got %q, %q; want %q, %q", tc.name, project, dataDir, tc.wantProject, tc.wantDataDir)
		}
	}
}

// createStackOn creates a stack named name on envID from compose and returns its id.
func createStackOn(t *testing.T, svc *Service, name, envID, compose string) string {
	t.Helper()
	env := envID
	if _, err := svc.Create(context.Background(), CreateRequest{Name: name, Compose: compose, EnvironmentID: &env}); err != nil {
		t.Fatalf("Create %s: %v", name, err)
	}
	var id string
	if err := svc.db.QueryRow("SELECT id FROM stacks WHERE name = ?", name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
