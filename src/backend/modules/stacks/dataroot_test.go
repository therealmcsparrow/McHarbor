// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// fakeResolver is the data-root contract with a fixed root; it records every claim.
type fakeResolver struct {
	root     dr.Root
	allocs   []dr.Allocation
	released []string
	allocFn  func(a dr.Allocation) (string, error)
}

func (f *fakeResolver) Release(_ context.Context, envID, kind, name string) error {
	f.released = append(f.released, envID+"|"+kind+"|"+name)
	return nil
}

func (f *fakeResolver) Root(context.Context, string) (dr.Root, error) { return f.root, nil }

func (f *fakeResolver) Allocate(_ context.Context, _ string, a dr.Allocation) (string, error) {
	f.allocs = append(f.allocs, a)
	if f.allocFn != nil {
		return f.allocFn(a)
	}
	return f.root.Path + "/" + a.Name, nil
}

func storedDataDir(t *testing.T, svc *Service, name string) string {
	t.Helper()
	var dir string
	if err := svc.db.QueryRow("SELECT data_dir FROM stacks WHERE name = ?", name).Scan(&dir); err != nil {
		t.Fatalf("reading data_dir of %s: %v", name, err)
	}
	return dir
}

func createReq(name string) CreateRequest {
	env := "envAAA"
	return CreateRequest{Name: name, Compose: "services:\n  a:\n    image: busybox\n", EnvironmentID: &env}
}

// TestCreatePinsDataDirToTheRootAtCreation is AC 4: a stack created while a root is set is
// pinned to <root>/<stack> and keeps it when the root later changes (AC 5).
func TestCreatePinsDataDirToTheRootAtCreation(t *testing.T) {
	svc := newListTestService(t)
	rootA := t.TempDir()
	res := &fakeResolver{root: dr.Root{Path: rootA, Set: true}}
	svc.SetDataRoot(res)

	if _, err := svc.Create(context.Background(), createReq("web")); err != nil {
		t.Fatalf("Create: %v", err)
	}
	want := rootA + "/web"
	if got := storedDataDir(t, svc, "web"); got != want {
		t.Fatalf("data_dir = %q, want %s", got, want)
	}
	wantAllocs := []dr.Allocation{{Name: "web", Kind: "stack", Ref: "web"}}
	if !reflect.DeepEqual(res.allocs, wantAllocs) {
		t.Fatalf("allocations = %+v, want %+v", res.allocs, wantAllocs)
	}

	res.root.Path = t.TempDir()
	if got := storedDataDir(t, svc, "web"); got != want {
		t.Fatalf("data_dir moved with the root: %q", got)
	}
	if got := svc.stackDataDir(context.Background(), want); got != want {
		t.Fatalf("stackDataDir = %q, want the pinned %s", got, want)
	}
}

// TestCreateWithoutRootStaysLegacy is the regression for AC 4's "a stack created before stays
// data_dir = ”": no Resolver, and a Resolver with no root, must never claim a folder.
func TestCreateWithoutRootStaysLegacy(t *testing.T) {
	for name, res := range map[string]dr.Resolver{"nil": nil, "unset": &fakeResolver{}} {
		t.Run(name, func(t *testing.T) {
			svc := newListTestService(t)
			svc.SetDataRoot(res)
			if _, err := svc.Create(context.Background(), createReq("legacy")); err != nil {
				t.Fatalf("Create: %v", err)
			}
			if got := storedDataDir(t, svc, "legacy"); got != "" {
				t.Fatalf("data_dir = %q, want empty", got)
			}
			if f, ok := res.(*fakeResolver); ok && len(f.allocs) != 0 {
				t.Fatalf("claimed %+v with no root set", f.allocs)
			}
			if got := svc.stackDataDir(context.Background(), svc.getProjectPath("legacy")); got != "" {
				t.Fatalf("stackDataDir = %q, want empty", got)
			}
		})
	}
}

// TestCreateKeepsADataDirTheCallerPinned covers the App Store, which allocates before it
// installs: the stack must store that directory and not claim a second one.
func TestCreateKeepsADataDirTheCallerPinned(t *testing.T) {
	svc := newListTestService(t)
	res := &fakeResolver{root: dr.Root{Path: "/srv/a", Set: true}}
	svc.SetDataRoot(res)
	req := createReq("app")
	req.DataDir = filepath.Join(t.TempDir(), "app")
	if _, err := svc.Create(context.Background(), req); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if got := storedDataDir(t, svc, "app"); got != req.DataDir {
		t.Fatalf("data_dir = %q", got)
	}
	if len(res.allocs) != 0 {
		t.Fatalf("claimed again: %+v", res.allocs)
	}
}

// TestCreateRefusesATakenNameAndWritesNothing keeps a clash from leaving a half-made stack.
func TestCreateRefusesATakenNameAndWritesNothing(t *testing.T) {
	svc := newListTestService(t)
	svc.SetDataRoot(&fakeResolver{
		root:    dr.Root{Path: "/srv/a", Set: true},
		allocFn: func(dr.Allocation) (string, error) { return "", dr.ErrNameTaken },
	})
	_, err := svc.Create(context.Background(), createReq("web"))
	if !errors.Is(err, dr.ErrNameTaken) {
		t.Fatalf("err = %v, want ErrNameTaken", err)
	}
	var n int
	if err := svc.db.QueryRow("SELECT COUNT(*) FROM stacks WHERE name = 'web'").Scan(&n); err != nil || n != 0 {
		t.Fatalf("stack rows = %d (err %v), want 0", n, err)
	}
	if _, statErr := os.Stat(filepath.Join(svc.dataDir, "stacks", "web")); !os.IsNotExist(statErr) {
		t.Fatalf("project directory was created: %v", statErr)
	}
}

// TestComposeCommandArgs pins the argument list: the project directory is the stack folder,
// and the compose file and .env are named explicitly (the run's private snapshot).
func TestComposeCommandArgs(t *testing.T) {
	got := composeCommandArgs("/srv/a/web", "/data/compose-runs/run-1/docker-compose.yml", "/data/compose-runs/run-1/.env", []string{"up", "-d"})
	want := []string{"compose", "--project-directory", "/srv/a/web", "-f", "/data/compose-runs/run-1/docker-compose.yml", "--env-file", "/data/compose-runs/run-1/.env", "up", "-d"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("args = %v, want %v", got, want)
	}
}

// TestAgentComposePayloadProjectDirectory: the field is sent only for a pinned stack, so an
// unpinned deploy's frame is unchanged.
func TestAgentComposePayloadProjectDirectory(t *testing.T) {
	p := agentComposePayload("/data/stacks/web", "", nil, nil, []string{"up"})
	if p.ProjectDirectory != "" || p.ProjectName != "web" {
		t.Fatalf("legacy payload = %+v", p)
	}
	p = agentComposePayload("/data/stacks/web", "/srv/a/web", nil, nil, []string{"up"})
	if p.ProjectDirectory != "/srv/a/web" || p.ProjectName != "web" {
		t.Fatalf("pinned payload = %+v", p)
	}
}

// TestPinnedStackNeedsADataRootAgent: an older agent would ignore ProjectDirectory and
// deploy into its own compose directory, so the deploy is refused instead.
func TestPinnedStackNeedsADataRootAgent(t *testing.T) {
	if projectDirectoryRefused("", "1.0.0", "") {
		t.Fatal("an unpinned stack must never be refused")
	}
	if !projectDirectoryRefused("/srv/a/web", "2026.09.01", "202609181858") {
		t.Fatal("a pinned stack on an old agent must be refused")
	}
	if !projectDirectoryRefused("/srv/a/web", "2026.12.01", "dev") {
		t.Fatal("a dev build must be refused")
	}
	if projectDirectoryRefused("/srv/a/web", "2027.01.01", "") {
		t.Fatal("a newer release must clear the floor")
	}
}

// TestHandleCreateAnswers409WhenTheNameIsTaken is AC 7 for stacks: a clash is a 409 with the
// data-root code, not the generic create failure.
func TestHandleCreateAnswers409WhenTheNameIsTaken(t *testing.T) {
	svc := newListTestService(t)
	svc.SetDataRoot(&fakeResolver{
		root:    dr.Root{Path: "/srv/a", Set: true},
		allocFn: func(dr.Allocation) (string, error) { return "", dr.ErrNameTaken },
	})
	h := &Handler{service: svc, app: &router.AppDeps{}}
	body := `{"name":"web","compose":"services:\n  a:\n    image: busybox\n","environmentId":"envAAA"}`
	req := httptest.NewRequest(http.MethodPost, "/stacks", strings.NewReader(body))
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{Username: "u"}))
	rec := httptest.NewRecorder()
	h.HandleCreate(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), string(ErrDataRootNameTaken)) {
		t.Fatalf("status %d body %s, want 409 %s", rec.Code, rec.Body.String(), ErrDataRootNameTaken)
	}
}
