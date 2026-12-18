// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// envAuthz grants imports.manage only on the listed environments ("" is the global grant) and
// every other key everywhere.
type envAuthz map[string]bool

func (a envAuthz) HasPermission(_ context.Context, _, envID string, perm rbac.Permission) (bool, error) {
	if perm == PermImportsManage {
		return a[envID], nil
	}
	return true, nil
}

// TestSessionsArePinnedToTheirEnvironment: a caller with imports.manage on env1 lists and opens
// only env1's sessions; env2's session and a Portainer session (no environment) read as not
// found for every session route, so neither their existence nor their compose text leaks.
func TestSessionsArePinnedToTheirEnvironment(t *testing.T) {
	h := newHarness(t, dockgeStaged())
	other := dockgeStaged()
	other.SourceEnvironmentID = "env2"
	portainer := &Staged{Kind: SourcePortainer, Label: "p", Version: "2.21.0", Items: []StagedItem{
		{Kind: KindStack, Name: "remote", StackType: StackCompose, Compose: "services:\n  r:\n    image: r\n"},
	}}
	h.svc.d.Sources[SourceArcane] = stagedSource{st: other}
	h.svc.d.Sources[SourcePortainer] = stagedSource{st: portainer}
	mine := h.scan(t, SourceDockge)
	theirs := h.scan(t, SourceArcane)
	global := h.scan(t, SourcePortainer)

	h.svc.d.Authz = envAuthz{"env1": true}
	ctx := context.Background()
	list, err := h.svc.List(ctx, "u2")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != mine.ID {
		t.Fatalf("only env1's session may be listed, got %+v", list)
	}
	if _, err := h.svc.Get(ctx, "u2", mine.ID, i18n.EN); err != nil {
		t.Fatalf("env1 session: %v", err)
	}
	for _, id := range []string{theirs.ID, global.ID} {
		if _, err := h.svc.Get(ctx, "u2", id, i18n.EN); !errors.Is(err, ErrSessionNotFound) {
			t.Fatalf("get %s: %v", id, err)
		}
		name := "x"
		if err := h.svc.UpdateItem(ctx, "u2", id, "any", ItemUpdate{Name: &name}); !errors.Is(err, ErrSessionNotFound) {
			t.Fatalf("update %s: %v", id, err)
		}
		if _, err := h.svc.Apply(ctx, "u2", id, ApplyRequest{}, i18n.EN); !errors.Is(err, ErrSessionNotFound) {
			t.Fatalf("apply %s: %v", id, err)
		}
		if _, err := h.svc.Discard(ctx, "u2", id); !errors.Is(err, ErrSessionNotFound) {
			t.Fatalf("discard %s: %v", id, err)
		}
	}
	h.svc.d.Authz = envAuthz{"": true}
	if _, err := h.svc.Get(ctx, "u3", global.ID, i18n.EN); err != nil {
		t.Fatalf("the global grant opens a Portainer session: %v", err)
	}
}

// TestDetectedFoldersAreAuditedAsHostPathReads: a scan that found its folders from the tool's
// mounts reports them, and the audit entry names every path; no paths, no entry.
func TestDetectedFoldersAreAuditedAsHostPathReads(t *testing.T) {
	d := toolEnv("dockge", "louislam/dockge:1", nil, []container.MountPoint{{Source: "/srv/stacks", Destination: "/opt/stacks"}}, true)
	fr := &fakeFolder{files: map[string]map[string]string{"/srv/stacks": {"web/compose.yaml": "services: {}\n"}}}
	st, err := source(SourceDockge, d, fr).Scan(context.Background(), ScanInput{EnvironmentID: "e1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Roots) != 1 || st.Roots[0] != "/srv/stacks" {
		t.Fatalf("a detected folder must be reported as read: %v", st.Roots)
	}
	h := newHarness(t, st)
	sess, err := h.svc.Scan(context.Background(), "u1", SourceDockge, ScanInput{EnvironmentID: "e1"})
	if err != nil {
		t.Fatal(err)
	}
	entry, ok := hostPathAudit(SourceDockge, "e1", sess.ReadPaths)
	if !ok || entry.Action != "import.host_path_read" || !strings.Contains(entry.Details, "/srv/stacks") || entry.EnvironmentID != "e1" {
		t.Fatalf("audit entry: %+v %v", entry, ok)
	}
	if _, ok := hostPathAudit(SourceDockge, "e1", nil); ok {
		t.Fatal("a scan that read no folder records no host-path read")
	}
}

// TestCopySpecCreatesNestedParentsInsideTheDataFolder: the stack's data folder is the only
// writable bind, a nested bind's path is created inside it, and nothing can climb out.
func TestCopySpecCreatesNestedParentsInsideTheDataFolder(t *testing.T) {
	spec, cmd, err := copySpec("img", "/opt/stacks/web/data/db", "/data/root/web", "./data/db")
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Binds) != 2 || spec.Binds[0].Writable || spec.Binds[0].Target != "/src" ||
		!spec.Binds[1].Writable || spec.Binds[1].Source != "/data/root/web" || spec.Binds[1].Target != "/dst" {
		t.Fatalf("binds: %+v", spec.Binds)
	}
	if cmd[len(cmd)-1] != "/dst/data/db" || !strings.Contains(cmd[2], "mkdir -p") {
		t.Fatalf("the nested target must be created under /dst: %v", cmd)
	}
	if _, cmd, err := copySpec("img", "/opt/stacks/web", "/data/root/web", "."); err != nil || cmd[len(cmd)-1] != "/dst" {
		t.Fatalf("a bind of the whole folder copies into the data folder itself: %v %v", cmd, err)
	}
	for _, c := range []struct{ src, dir, rel string }{
		{"/opt/x", "/data/root/web", "../escape"},
		{"/opt/x", "/etc", "data"},
		{"/proc/1", "/data/root/web", "data"},
		{"/opt/x", "/data/root/web", "a/../../b"},
	} {
		if _, _, err := copySpec("img", c.src, c.dir, c.rel); !errors.Is(err, ErrPathRefused) {
			t.Fatalf("%+v must be refused: %v", c, err)
		}
	}
}
