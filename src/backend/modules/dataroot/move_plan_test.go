// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/contracts/backup"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// fakeParticipant lists a fixed set of workloads; the move ops are T2.9's and unused here.
type fakeParticipant struct {
	kind string
	list []dr.Workload
	err  error
}

func (p *fakeParticipant) Kind() string { return p.kind }
func (p *fakeParticipant) List(context.Context, string, string) ([]dr.Workload, error) {
	return p.list, p.err
}
func (p *fakeParticipant) Stop(context.Context, string, dr.Workload) error { return nil }
func (p *fakeParticipant) Repoint(context.Context, string, dr.Workload, string, string) error {
	return nil
}
func (p *fakeParticipant) Start(context.Context, string, dr.Workload) error { return nil }
func (p *fakeParticipant) Healthy(context.Context, string, dr.Workload) (bool, error) {
	return true, nil
}

// planLink answers plan from a table and every other op through the fixture's fakeLink.
type planLink struct {
	*fakeLink
	plan     PlanResult
	planErr  error
	planBody PlanBody
	planned  int
}

func (l *planLink) DataRoot(ctx context.Context, op string, body []byte, timeout time.Duration, onProgress func([]byte)) ([]byte, error) {
	if op != OpPlan {
		return l.fakeLink.DataRoot(ctx, op, body, timeout, onProgress)
	}
	l.planned++
	if err := json.Unmarshal(body, &l.planBody); err != nil {
		return nil, err
	}
	if l.planErr != nil {
		return nil, l.planErr
	}
	return json.Marshal(l.plan)
}

type fakePlans map[string]string

func (f fakePlans) PlanFor(_ context.Context, _, containerID string) (string, bool, error) {
	id, ok := f[containerID]
	return id, ok, nil
}

const userMover = "user-mover"

// newPlanFixture is the route fixture with a committed root /srv/data, a mover holding both keys
// globally, and the agent link answering plan.
func newPlanFixture(t *testing.T) (*routeFixture, *planLink) {
	t.Helper()
	f := newRouteFixture(t)
	for _, q := range []string{
		`INSERT INTO roles (id, name, permissions) VALUES ('mover', 'mover', '["environments.view","environments.manage","data_root.move"]')`,
		`INSERT INTO users (id, username, password_hash) VALUES ('` + userMover + `', '` + userMover + `', 'x')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur-m', '` + userMover + `', 'mover', NULL)`,
	} {
		if _, err := f.svc.db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	mustPut(t, f.svc.store, envAgent, "/srv/data", 24)
	f.link.validate = ValidateResult{Resolved: "/mnt/new", OK: true, Errors: []Check{}, Warnings: []Check{}, FsType: "ext4", FreeBytes: 1 << 40}
	pl := &planLink{fakeLink: f.link, plan: PlanResult{FreeBytes: 1 << 40, SameFS: true, FsType: "ext4", ThroughputBps: 100}}
	f.svc.agents = func(string) agentLink { return pl }
	return f, pl
}

func decodePlan(t *testing.T, body []byte) MovePlan {
	t.Helper()
	var env struct {
		Data MovePlan `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatal(err)
	}
	return env.Data
}

func itemOf(t *testing.T, p MovePlan, kind, ref string) PlannedWorkload {
	t.Helper()
	for _, it := range p.Items {
		if it.Kind == kind && it.Ref == ref {
			return it
		}
	}
	t.Fatalf("no %s %s in %+v", kind, ref, p.Items)
	return PlannedWorkload{}
}

func hasWarning(ws []Check, code string) bool {
	return slices.ContainsFunc(ws, func(c Check) bool { return c.Code == code })
}

func TestMovePlanListsEveryWorkloadWithSizeDowntimeAndReasons(t *testing.T) {
	f, pl := newPlanFixture(t)
	f.svc.useMoveDeps([]dr.Participant{
		&fakeParticipant{kind: "stack", list: []dr.Workload{
			{Ref: "s1", Name: "app", Paths: []string{"/srv/data/app", "/srv/data/app/db", "/etc/localtime"}, Movable: true},
		}},
		&fakeParticipant{kind: "container", list: []dr.Workload{
			{Ref: "c1", Name: "web", Paths: []string{"/srv/data/web/html"}, Movable: true},
			{Ref: "c2", Name: "foreign", Paths: []string{"/srv/data/foreign"}, Movable: false, Reason: ReasonComposeProject},
			{Ref: "web", Name: "web_cache", Movable: false, Reason: ReasonNamedVolume},
		}},
	}, fakePlans{"c1": "plan-1"})
	pl.plan.Items = []PlanItemResult{
		{ID: "stack:s1", Bytes: 1000, AllocBytes: 1200, Entries: 7, Skipped: []string{"app/fifo"}},
		{ID: "container:c1", Bytes: 250, AllocBytes: 300, Entries: 2},
	}
	rec := f.call(t, userMover, http.MethodPost, envAgent+"/move-plan", MovePlanInput{ToRoot: "/mnt/new"})
	wantStatus(t, rec, http.StatusOK, "plan")
	p := decodePlan(t, rec.Body.Bytes())

	if p.FromRoot != "/srv/data" || p.ToRoot != "/mnt/new" || p.ThroughputBps != 100 || p.FsType != "ext4" {
		t.Fatalf("plan header = %+v", p)
	}
	app := itemOf(t, p, "stack", "s1")
	if !app.Movable || app.Folder != "app" || app.OldPath != "/srv/data/app" || app.NewPath != "/mnt/new/app" ||
		app.Bytes != 1000 || app.AllocBytes != 1200 || app.Entries != 7 || app.DowntimeSeconds != 10 || len(app.Skipped) != 1 {
		t.Fatalf("stack item = %+v", app)
	}
	web := itemOf(t, p, "container", "c1")
	if web.DowntimeSeconds != 3 || !web.HasBackupPlan || web.Folder != "web" {
		t.Fatalf("container item = %+v (250 B at 100 B/s rounds up to 3 s)", web)
	}
	foreign := itemOf(t, p, "container", "c2")
	if foreign.Movable || foreign.NotMovable != ReasonComposeProject || foreign.Bytes != 0 {
		t.Fatalf("compose-labelled container = %+v", foreign)
	}
	if slices.ContainsFunc(p.Items, func(w PlannedWorkload) bool { return w.Name == "web_cache" }) {
		t.Fatal("a named volume is listed as a movable item")
	}
	if len(p.Volumes) != 1 || p.Volumes[0].Name != "web_cache" || p.Volumes[0].Workload != "web" {
		t.Fatalf("volumes = %+v", p.Volumes)
	}
	// Only movable folders are measured, one component each, from the committed root to the resolved target.
	if pl.planBody.From != "/srv/data" || pl.planBody.To != "/mnt/new" || len(pl.planBody.Items) != 2 ||
		pl.planBody.Items[0] != (PlanItem{ID: "stack:s1", Rel: "app"}) || pl.planBody.Items[1] != (PlanItem{ID: "container:c1", Rel: "web"}) {
		t.Fatalf("plan body = %+v", pl.planBody)
	}
	if p.DowntimeSeconds != 0 || p.RequiredBytes != 0 || !p.SpaceOK {
		t.Fatalf("nothing ticked, yet downtime %d required %d spaceOk %v", p.DowntimeSeconds, p.RequiredBytes, p.SpaceOK)
	}
}

func TestMovePlanRefusesTickedItemsBeyondFreeOverOnePointTwo(t *testing.T) {
	f, pl := newPlanFixture(t)
	f.svc.useMoveDeps([]dr.Participant{&fakeParticipant{kind: "stack", list: []dr.Workload{
		{Ref: "s1", Name: "a", Paths: []string{"/srv/data/a"}, Movable: true},
		{Ref: "s2", Name: "b", Paths: []string{"/srv/data/b"}, Movable: true},
	}}}, nil)
	pl.plan.FreeBytes = 1200
	pl.plan.Items = []PlanItemResult{{ID: "stack:s1", Bytes: 500, AllocBytes: 500}, {ID: "stack:s2", Bytes: 500, AllocBytes: 501}}

	rec := f.call(t, userMover, http.MethodPost, envAgent+"/move-plan", MovePlanInput{ToRoot: "/mnt/new", Items: []Selection{{Kind: "stack", Ref: "s1"}, {Kind: "stack", Ref: "s2"}}})
	wantStatus(t, rec, http.StatusConflict, "1001 B x 1.2 > 1200 B free")
	if got := codeOf(t, rec); got != string(ErrDataRootNoSpace) {
		t.Fatalf("code = %q", got)
	}
	if p := decodePlan(t, rec.Body.Bytes()); p.SpaceOK || p.RequiredBytes != 1202 || len(p.Items) != 2 {
		t.Fatalf("a refused plan still carries the plan: %+v", p)
	}

	pl.plan.Items[1].AllocBytes = 500
	rec = f.call(t, userMover, http.MethodPost, envAgent+"/move-plan", MovePlanInput{ToRoot: "/mnt/new", Items: []Selection{{Kind: "stack", Ref: "s1"}, {Kind: "stack", Ref: "s2"}}})
	wantStatus(t, rec, http.StatusOK, "1000 B x 1.2 = 1200 B free")
	p := decodePlan(t, rec.Body.Bytes())
	if !p.SpaceOK || p.RequiredBytes != 1200 || p.DowntimeSeconds != 10 || !itemOf(t, p, "stack", "s1").Ticked {
		t.Fatalf("plan = %+v", p)
	}
}

func TestMovePlanWarnsOnNetworkAndCrossFilesystemTargets(t *testing.T) {
	f, pl := newPlanFixture(t)
	f.svc.useMoveDeps([]dr.Participant{&fakeParticipant{kind: "stack", list: []dr.Workload{
		{Ref: "s1", Name: "a", Paths: []string{"/srv/data/a"}, Movable: true},
	}}}, nil)
	pl.plan.Items = []PlanItemResult{{ID: "stack:s1", Bytes: 1}}
	pl.plan.SameFS, pl.plan.FsType, pl.plan.ThroughputBps = false, "nfs4", 0
	f.link.validate.Warnings = []Check{{Code: "not_root_owned", Detail: "/mnt/new"}}

	rec := f.call(t, userMover, http.MethodPost, envAgent+"/move-plan", MovePlanInput{ToRoot: "/mnt/new"})
	wantStatus(t, rec, http.StatusOK, "plan")
	p := decodePlan(t, rec.Body.Bytes())
	for _, code := range []string{WarnCrossFilesystem, WarnNetworkFilesystem, WarnThroughputUnmeasured, "not_root_owned"} {
		if !hasWarning(p.Warnings, code) {
			t.Fatalf("warning %s missing from %+v", code, p.Warnings)
		}
	}
	if p.SameFS || itemOf(t, p, "stack", "s1").DowntimeSeconds != 0 {
		t.Fatalf("an unmeasured throughput must not invent a downtime: %+v", p)
	}

	pl.plan.SameFS, pl.plan.FsType, pl.plan.ThroughputBps = true, "ext4", 100
	f.link.validate.Warnings = []Check{}
	p = decodePlan(t, f.call(t, userMover, http.MethodPost, envAgent+"/move-plan", MovePlanInput{ToRoot: "/mnt/new"}).Body.Bytes())
	if len(p.Warnings) != 0 {
		t.Fatalf("a local same-filesystem target warned: %+v", p.Warnings)
	}
}

func TestMovePlanRefusesATargetTheContainerAgentCannotSee(t *testing.T) {
	f, pl := newPlanFixture(t)
	f.link.validate = ValidateResult{Resolved: "/mnt/new", OK: false, Errors: []Check{{Code: "not_mounted_in_agent", Detail: "/mnt/new"}}, Warnings: []Check{}}
	rec := f.call(t, userMover, http.MethodPost, envAgent+"/move-plan", MovePlanInput{ToRoot: "/mnt/new"})
	wantStatus(t, rec, http.StatusBadRequest, "unmounted target")
	if got := codeOf(t, rec); got != string(ErrDataRootNotMounted) {
		t.Fatalf("code = %q", got)
	}
	if pl.planned != 0 {
		t.Fatal("an unusable target was still measured")
	}
}

func TestMovePlanWithNoParticipantsListsNothing(t *testing.T) {
	f, pl := newPlanFixture(t)
	f.svc.useMoveDeps([]dr.Participant{nil, nil}, nil)
	rec := f.call(t, userMover, http.MethodPost, envAgent+"/move-plan", MovePlanInput{ToRoot: "/mnt/new"})
	wantStatus(t, rec, http.StatusOK, "plan without participants")
	p := decodePlan(t, rec.Body.Bytes())
	if len(p.Items) != 0 || pl.planned != 0 || p.FreeBytes != 1<<40 || p.FsType != "ext4" || !p.SpaceOK {
		t.Fatalf("plan = %+v, agent plan calls = %d", p, pl.planned)
	}
}

func TestMovePlanMarksFoldersItCannotMoveAlone(t *testing.T) {
	f, pl := newPlanFixture(t)
	f.svc.useMoveDeps([]dr.Participant{&fakeParticipant{kind: "container", list: []dr.Workload{
		{Ref: "root", Name: "root", Paths: []string{"/srv/data"}, Movable: true},
		{Ref: "two", Name: "two", Paths: []string{"/srv/data/x", "/srv/data/y"}, Movable: true},
		{Ref: "s1", Name: "s1", Paths: []string{"/srv/data/shared/a"}, Movable: true},
		{Ref: "s2", Name: "s2", Paths: []string{"/srv/data/shared/b"}, Movable: true},
		{Ref: "res", Name: "res", Paths: []string{"/srv/data/compute/vm"}, Movable: true},
		{Ref: "gone", Name: "gone", Paths: []string{"/srv/data/gone"}, Movable: true},
		{Ref: "taken", Name: "taken", Paths: []string{"/srv/data/taken"}, Movable: true},
	}}}, nil)
	pl.plan.Items = []PlanItemResult{{ID: "container:gone", ErrorCode: "missing"}, {ID: "container:taken", Bytes: 5, TargetExists: true}}
	rec := f.call(t, userMover, http.MethodPost, envAgent+"/move-plan", MovePlanInput{ToRoot: "/mnt/new"})
	wantStatus(t, rec, http.StatusOK, "plan")
	p := decodePlan(t, rec.Body.Bytes())
	for ref, reason := range map[string]string{
		"root": ReasonBindsRoot, "two": ReasonMultipleFolders, "s1": ReasonSharedFolder, "s2": ReasonSharedFolder,
		"res": ReasonReservedFolder, "gone": "missing", "taken": ReasonTargetExists,
	} {
		if it := itemOf(t, p, "container", ref); it.Movable || it.NotMovable != reason {
			t.Fatalf("%s = %+v, want not movable (%s)", ref, it, reason)
		}
	}
	if len(pl.planBody.Items) != 2 {
		t.Fatalf("only gone and taken may be measured: %+v", pl.planBody.Items)
	}

	rec = f.call(t, userMover, http.MethodPost, envAgent+"/move-plan", MovePlanInput{ToRoot: "/mnt/new", Items: []Selection{{Kind: "container", Ref: "taken"}}})
	wantStatus(t, rec, http.StatusBadRequest, "ticking an unmovable workload")
	if got := codeOf(t, rec); got != string(ErrDataRootNotMovable) {
		t.Fatalf("code = %q", got)
	}
	rec = f.call(t, userMover, http.MethodPost, envAgent+"/move-plan", MovePlanInput{ToRoot: "/mnt/new", Items: []Selection{{Kind: "stack", Ref: "nope"}}})
	wantStatus(t, rec, http.StatusBadRequest, "ticking an unknown workload")
}

func TestMovePlanRefusesWithoutARootAndOverlappingRoots(t *testing.T) {
	f, _ := newPlanFixture(t)
	for _, to := range []string{"/srv/data", "/srv/data/inner", "/srv"} {
		f.link.validate.Resolved = to
		rec := f.call(t, userMover, http.MethodPost, envAgent+"/move-plan", MovePlanInput{ToRoot: to})
		wantStatus(t, rec, http.StatusBadRequest, "overlap "+to)
		if got := codeOf(t, rec); got != string(ErrDataRootRootsOverlap) {
			t.Fatalf("%s: code = %q", to, got)
		}
	}
	rec := f.call(t, userMover, http.MethodPost, envAgent+"/move-plan", MovePlanInput{ToRoot: "relative"})
	wantStatus(t, rec, http.StatusBadRequest, "relative target")

	mustPut(t, f.svc.store, envAgent, "", 24)
	f.link.validate.Resolved = "/mnt/new"
	rec = f.call(t, userMover, http.MethodPost, envAgent+"/move-plan", MovePlanInput{ToRoot: "/mnt/new"})
	wantStatus(t, rec, http.StatusConflict, "no current root")
	if got := codeOf(t, rec); got != string(ErrDataRootNotSet) {
		t.Fatalf("code = %q", got)
	}
}

func TestMovePlanReportsAParticipantFailure(t *testing.T) {
	f, _ := newPlanFixture(t)
	f.svc.useMoveDeps([]dr.Participant{&fakeParticipant{kind: "stack", err: errors.New("compose parse")}}, nil)
	rec := f.call(t, userMover, http.MethodPost, envAgent+"/move-plan", MovePlanInput{ToRoot: "/mnt/new"})
	wantStatus(t, rec, http.StatusInternalServerError, "participant failure")
	if got := codeOf(t, rec); got != string(ErrDataRootPlanFailed) {
		t.Fatalf("code = %q", got)
	}
}

func TestMovePlanNeedsTheMoveKeyAndAGlobalManageGrant(t *testing.T) {
	f, _ := newPlanFixture(t)
	for _, q := range []string{
		`INSERT INTO roles (id, name, permissions) VALUES ('mover-only', 'mover-only', '["data_root.move"]')`,
		`INSERT INTO users (id, username, password_hash) VALUES ('scoped-mover', 'scoped-mover', 'x')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur-sm1', 'scoped-mover', 'mover-only', NULL)`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur-sm2', 'scoped-mover', 'env-admin', '` + envAgent + `')`,
	} {
		if _, err := f.svc.db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	body := MovePlanInput{ToRoot: "/mnt/new"}
	wantStatus(t, f.call(t, userGlob, http.MethodPost, envAgent+"/move-plan", body), http.StatusForbidden, "manage without data_root.move")
	wantStatus(t, f.call(t, "scoped-mover", http.MethodPost, envAgent+"/move-plan", body), http.StatusForbidden, "data_root.move with manage on the environment only")
	wantStatus(t, f.call(t, userMover, http.MethodPost, envAgent+"/move-plan", body), http.StatusOK, "both keys globally")
}

// stacksLike stands in for a consumer that takes the resolver and provides a participant.
func stacksLike(name string, key *module.Key[dr.Participant]) module.Module {
	return module.New(name, func(r module.Registrar) error {
		module.Optional(r, dr.Key)
		module.Provide(r, key)
		return nil
	})
}

func TestTheMoveHalfMountsAfterTheParticipantsWithoutACycle(t *testing.T) {
	h := module.NewHost()
	if err := module.Supply(h, router.AppKey, (*router.AppDeps)(nil)); err != nil {
		t.Fatal(err)
	}
	lookup := module.New("container_backups_like", func(r module.Registrar) error {
		module.Provide(r, backup.PlanLookupKey)
		return nil
	})
	if err := h.Add(coreModule(), moveModule(), stacksLike("stacks_like", dr.StacksParticipantKey), stacksLike("containers_like", dr.ContainersParticipantKey), lookup); err != nil {
		t.Fatal(err)
	}
	order, err := h.Plan()
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	pos := func(n string) int { return slices.Index(order, n) }
	move := pos("dataroot.move")
	if pos("dataroot") >= pos("stacks_like") || pos("stacks_like") >= move || pos("containers_like") >= move || pos("container_backups_like") >= move {
		t.Fatalf("order = %s", strings.Join(order, ", "))
	}
}
