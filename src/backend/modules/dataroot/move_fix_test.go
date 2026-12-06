// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/contracts/agentws"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// flakyPart is engPart behind a connection that can drop: offline, every call the engine makes to
// the environment fails the way an unreachable agent does. dropAfterUnhealthy reports one
// unhealthy sample and then drops, so the rollback that sample starts meets an outage.
type flakyPart struct {
	*engPart
	agent              *moveAgent
	mu                 sync.Mutex
	offline            bool
	dropAfterUnhealthy bool
	samples            int
}

var errAgentOffline = errors.New("agent offline")

func (p *flakyPart) down() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.offline
}

func (p *flakyPart) setOffline(v bool) {
	p.mu.Lock()
	p.offline = v
	p.mu.Unlock()
	p.agentDown(v)
}

// agentDown makes the agent itself unanswerable too, the way a dropped connection does.
func (p *flakyPart) agentDown(v bool) {
	p.agent.mu.Lock()
	defer p.agent.mu.Unlock()
	if v {
		p.agent.fail[OpJournal+":"] = errAgentOffline
		return
	}
	delete(p.agent.fail, OpJournal+":")
}

func (p *flakyPart) Healthy(ctx context.Context, env string, w dr.Workload) (bool, error) {
	p.mu.Lock()
	p.samples++
	if p.offline {
		p.mu.Unlock()
		return false, errAgentOffline
	}
	if p.dropAfterUnhealthy {
		p.dropAfterUnhealthy, p.offline = false, true
		p.mu.Unlock()
		p.agentDown(true)
		return false, nil
	}
	p.mu.Unlock()
	return p.engPart.Healthy(ctx, env, w)
}

func (p *flakyPart) Stop(ctx context.Context, env string, w dr.Workload) error {
	if p.down() {
		return errAgentOffline
	}
	return p.engPart.Stop(ctx, env, w)
}

func (p *flakyPart) Start(ctx context.Context, env string, w dr.Workload) error {
	if p.down() {
		return errAgentOffline
	}
	return p.engPart.Start(ctx, env, w)
}

func (p *flakyPart) Repoint(ctx context.Context, env string, w dr.Workload, o, n string) error {
	if p.down() {
		return errAgentOffline
	}
	return p.engPart.Repoint(ctx, env, w, o, n)
}

func flaky(ef *engineFixture) *flakyPart {
	fp := &flakyPart{engPart: ef.part, agent: ef.agent}
	ef.svc.useMoveDeps([]dr.Participant{fp}, ef.plans)
	return fp
}

// R1: unhealthy for most of the window and healthy only at its end used to pass; every sample
// counts now, so the first unhealthy one rolls the workload back.
func TestHealthWindowRollsBackOnTheFirstUnhealthySample(t *testing.T) {
	ef := newEngineFixture(t, "a")
	ef.part.healthy["a"] = false
	n := 0
	ef.svc.engine.sleep = func(_ context.Context, d time.Duration) error {
		ef.clock.advance(d)
		n++
		if n == 58 {
			ef.part.mu.Lock()
			ef.part.healthy["a"] = true
			ef.part.mu.Unlock()
		}
		return nil
	}
	m, _ := ef.start(t, 24, Actor{UserID: userMover}, "a")
	start := ef.clock.now()
	ef.drive(t, m)
	it := ef.items(t, m)["a"]
	if it.Phase != ItemRolledBack || it.ErrorCode != ItemReasonUnhealthy {
		t.Fatalf("item = %s/%s, want rolled_back/unhealthy after 29 unhealthy minutes", it.Phase, it.ErrorCode)
	}
	if waited := ef.clock.now().Sub(start); waited >= healthSampleEvery {
		t.Fatalf("rolled back after %s; the first unhealthy sample decides", waited)
	}
	if ef.part.path["a"] != oldRoot+"/a" {
		t.Fatalf("workload points at %s", ef.part.path["a"])
	}
}

// R2: the agent drops at the end of the window. A health check that cannot run is not an
// unhealthy workload: the item keeps its phase, and after the reconnect a full window is observed.
func TestHealthCheckErrorsKeepThePhaseAndRestartTheWindow(t *testing.T) {
	ef := newEngineFixture(t, "a")
	fp := flaky(ef)
	n := 0
	ef.svc.engine.sleep = func(_ context.Context, d time.Duration) error {
		ef.clock.advance(d)
		n++
		if n >= 59 {
			fp.setOffline(true)
		}
		return nil
	}
	m, _ := ef.start(t, 24, Actor{UserID: userMover}, "a")
	if err := ef.svc.engine.Drive(context.Background(), m.ID); err == nil {
		t.Fatal("an unanswered health check let the drive finish")
	}
	it := ef.items(t, m)["a"]
	if it.Phase != ItemSwitched || it.ErrorCode != "" || ef.part.path["a"] != newRoot+"/a" {
		t.Fatalf("after the outage: %s/%s at %s, want switched with no reason on the new path", it.Phase, it.ErrorCode, ef.part.path["a"])
	}
	if it.ErrorDetail == "" {
		t.Fatal("the outage is not shown on the item")
	}
	if st := ef.move(t, m.ID).State; st != MoveRunning {
		t.Fatalf("move state = %s, want running", st)
	}
	fp.setOffline(false)
	ef.svc.engine.sleep = ef.clock.sleep
	resumed := ef.clock.now()
	ef.drive(t, m)
	it = ef.items(t, m)["a"]
	if it.Phase != ItemGrace || it.ErrorDetail != "" {
		t.Fatalf("after the reconnect: %s (%s)", it.Phase, it.ErrorDetail)
	}
	if waited := ef.clock.now().Sub(resumed); waited < healthWindow {
		t.Fatalf("the window after the outage lasted %s, want a full %s", waited, healthWindow)
	}
}

// A rollback whose Stop and Repoint cannot reach the environment keeps a retryable phase with the
// decision on it; the next drive finishes the rollback instead of sampling health again.
func TestARollbackThatCannotReachTheEnvironmentStaysRetryable(t *testing.T) {
	ef := newEngineFixture(t, "a")
	fp := flaky(ef)
	fp.dropAfterUnhealthy = true
	m, _ := ef.start(t, 24, Actor{UserID: userMover}, "a")
	if err := ef.svc.engine.Drive(context.Background(), m.ID); err == nil {
		t.Fatal("a rollback that could not run reported success")
	}
	it := ef.items(t, m)["a"]
	if it.Phase == ItemFailed || it.Phase == ItemRolledBack || it.ErrorCode != ItemReasonUnhealthy {
		t.Fatalf("after the outage: %s/%s, want a retryable phase carrying unhealthy", it.Phase, it.ErrorCode)
	}
	fp.setOffline(false)
	samples := fp.samples
	ef.part.healthy["a"] = true
	ef.drive(t, m)
	it = ef.items(t, m)["a"]
	if it.Phase != ItemRolledBack || it.ErrorCode != ItemReasonUnhealthy || ef.part.path["a"] != oldRoot+"/a" {
		t.Fatalf("after the reconnect: %s/%s at %s, want rolled_back/unhealthy on the old path", it.Phase, it.ErrorCode, ef.part.path["a"])
	}
	if got := ef.allocationPath(t, "a"); got != oldRoot+"/a" {
		t.Fatalf("allocation = %s", got)
	}
	if fp.samples > samples+1 {
		t.Fatalf("the decided rollback sampled health again (%d samples)", fp.samples-samples)
	}
}

// A rollback the environment answers but refuses is final, as before.
func TestARollbackTheEnvironmentRefusesIsFinal(t *testing.T) {
	ef := newEngineFixture(t, "a")
	ef.part.healthy["a"] = false
	ef.part.fail["repoint:a:"+oldRoot+"/a"] = errors.New("recreate refused")
	m, _ := ef.start(t, 24, Actor{UserID: userMover}, "a")
	ef.drive(t, m)
	if it := ef.items(t, m)["a"]; it.Phase != ItemFailed || it.ErrorCode != ItemReasonRollbackFailed {
		t.Fatalf("item = %s/%s, want failed/rollback_failed", it.Phase, it.ErrorCode)
	}
}

func TestAMoveInGraceDoesNotHoldTheEnvironment(t *testing.T) {
	ef := newEngineFixture(t, "a")
	m, _ := inGrace(t, ef, 24)
	if st := ef.move(t, m.ID).State; st != MoveWaiting {
		t.Fatalf("setup: move state = %s", st)
	}
	set, _, err := ef.svc.Set(context.Background(), envAgent, SettingsUpdate{DataRoot: newRoot})
	if err != nil || set.MoveRunning {
		t.Fatalf("root PUT during grace: %+v %v", set, err)
	}
	ef.link.validate.Resolved = "/mnt/third"
	if _, _, err := ef.svc.StartMove(context.Background(), envAgent, MoveStartInput{ToRoot: "/mnt/third", Items: []Selection{{Kind: "container", Ref: "a"}}}, Actor{UserID: userMover}); err != nil {
		t.Fatalf("a new move during grace: %v", err)
	}
}

func TestAMoveWithAnItemMovingHoldsTheEnvironment(t *testing.T) {
	ef := newEngineFixture(t, "a", "b")
	m, items := ef.start(t, 24, Actor{UserID: userMover}, "a", "b")
	if _, err := ef.svc.moves.SetItemPhase(context.Background(), items[0].ID, ItemPending, ItemStopping, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ef.svc.Set(context.Background(), envAgent, SettingsUpdate{DataRoot: newRoot}); !isRefusal(err, ErrDataRootMoveRunning) {
		t.Fatalf("root PUT while %s moves: %v", m.ID, err)
	}
	if _, _, err := ef.svc.StartMove(context.Background(), envAgent, MoveStartInput{ToRoot: "/mnt/third", Items: []Selection{{Kind: "container", Ref: "b"}}}, Actor{UserID: userMover}); !isRefusal(err, ErrDataRootMoveRunning) {
		t.Fatalf("a second move while an item moves: %v", err)
	}
}

// oldCopiesFixture leaves a in grace, b rolled back before the switch and c failed after it with
// both copies on disk (the repoint back was refused), all in one move.
func oldCopiesFixture(t *testing.T) (*engineFixture, Move) {
	t.Helper()
	ef := newEngineFixture(t, "a", "b", "c")
	ef.agent.fail["copy:b"] = refusal("no_space")
	ef.part.healthy["c"] = false
	ef.part.fail["repoint:c:"+oldRoot+"/c"] = errors.New("recreate refused")
	m, _ := ef.start(t, 24, Actor{UserID: userMover}, "a", "b", "c")
	ef.drive(t, m)
	items := ef.items(t, m)
	if items["a"].Phase != ItemGrace || items["b"].Phase != ItemRolledBack || items["c"].Phase != ItemFailed {
		t.Fatalf("setup: a=%s b=%s c=%s", items["a"].Phase, items["b"].Phase, items["c"].Phase)
	}
	return ef, m
}

func TestOldCopiesListsEveryItemStillHoldingOneFailedIncluded(t *testing.T) {
	ef, _ := oldCopiesFixture(t)
	sudo := true
	newMoveRoutes(t, ef, &sudo)
	wantStatus(t, ef.call(t, userView, http.MethodGet, envAgent+"/old-copies", nil), http.StatusForbidden, "old copies with environments.view only")
	rec := ef.call(t, userGlob, http.MethodGet, envAgent+"/old-copies", nil)
	wantStatus(t, rec, http.StatusOK, "old copies")
	var list struct {
		Data []MoveItemView `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	var refs []string
	for _, it := range list.Data {
		refs = append(refs, it.Ref)
	}
	if !slices.Equal(refs, []string{"a", "c"}) || rec.Header().Get("X-Total-Count") != "2" {
		t.Fatalf("old copies = %v (total %s), want a and c", refs, rec.Header().Get("X-Total-Count"))
	}
	rec = ef.call(t, userGlob, http.MethodGet, envAgent+"/old-copies?page=2&per_page=1", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Data) != 1 || list.Data[0].Ref != "c" {
		t.Fatalf("page 2 = %s", rec.Body.String())
	}
	wantStatus(t, ef.call(t, userGlob, http.MethodGet, envTCP+"/old-copies", nil), http.StatusOK, "another environment")
}

func TestOldCopiesAreNewestFirstAcrossMoves(t *testing.T) {
	ef := newEngineFixture(t, "a")
	first, _ := inGrace(t, ef, 24)
	ef.link.validate.Resolved = "/mnt/third"
	second, _, err := ef.svc.StartMove(context.Background(), envAgent, MoveStartInput{ToRoot: "/mnt/third", Items: []Selection{{Kind: "container", Ref: "a"}}}, Actor{UserID: userMover})
	if err != nil {
		t.Fatal(err)
	}
	ef.drive(t, second)
	got, total, err := ef.svc.OldCopies(context.Background(), envAgent, 1, 25, "en")
	if err != nil || total != 2 || len(got) != 2 || got[0].MoveID != second.ID || got[1].MoveID != first.ID {
		t.Fatalf("old copies = %+v total %d err %v", got, total, err)
	}
}

func TestDeleteNowAcceptsAFailedItemThatHoldsAnOldCopy(t *testing.T) {
	ef, m := oldCopiesFixture(t)
	c := ef.items(t, m)["c"]
	if _, err := ef.svc.DeleteItemNow(context.Background(), envAgent, m.ID, c.ID, Actor{UserID: userMover}); err != nil {
		t.Fatalf("delete-now of a failed item's old copy: %v", err)
	}
	ef.svc.engine.wg.Wait()
	if got := ef.items(t, m)["c"]; got.Phase != ItemDone || !ef.oldCopyGone(c) {
		t.Fatalf("item c = %s", got.Phase)
	}
	b := ef.items(t, m)["b"]
	if _, err := ef.svc.DeleteItemNow(context.Background(), envAgent, m.ID, b.ID, Actor{UserID: userMover}); !isRefusal(err, ErrDataRootItemNotDeletable) {
		t.Fatalf("delete-now of a rolled-back item: %v", err)
	}
}

func TestDeleteNowAnswers202AndDeletesInTheBackground(t *testing.T) {
	ef := newEngineFixture(t, "a")
	sudo := true
	newMoveRoutes(t, ef, &sudo)
	m, it := inGrace(t, ef, 24)
	path := envAgent + "/moves/" + m.ID + "/items/" + it.ID + "/delete-now"
	if !ef.svc.engine.claim(it.ID) {
		t.Fatal("claim")
	}
	wantStatus(t, ef.call(t, userMover, http.MethodPost, path, nil), http.StatusConflict, "delete-now while the copy is being deleted")
	ef.svc.engine.release(it.ID)
	gate := make(chan struct{})
	ef.runner.block = gate
	ef.plans["a-0"] = "plan-a"
	if _, err := ef.svc.moves.SetItemPhase(context.Background(), it.ID, ItemGrace, ItemGrace, func(x *MoveItem) { x.BackupPlanIDs = "plan-a" }); err != nil {
		t.Fatal(err)
	}
	rec := ef.call(t, userMover, http.MethodPost, path, nil)
	wantStatus(t, rec, http.StatusAccepted, "delete-now")
	var accepted struct {
		Data MoveItemView `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &accepted); err != nil || accepted.Data.ID != it.ID {
		t.Fatalf("202 body = %s", rec.Body.String())
	}
	waitPhase(t, ef, m, ItemBackingUp)
	close(gate)
	ef.svc.engine.wg.Wait()
	if got := ef.items(t, m)["a"]; got.Phase != ItemDone || !ef.oldCopyGone(it) || !slices.Contains(ef.audit.actions(), AuditActionOldCopyDeleted) {
		t.Fatalf("after the background delete: %s", got.Phase)
	}
}

func TestSudoDoesNotReplaceTheMoveKey(t *testing.T) {
	ef := newEngineFixture(t, "a")
	sudo := true
	newMoveRoutes(t, ef, &sudo)
	m, it := inGrace(t, ef, 24)
	ef.link.validate.Resolved = "/mnt/third"
	wantStatus(t, ef.call(t, userGlob, http.MethodPost, envAgent+"/moves", MoveStartInput{ToRoot: "/mnt/third", Items: []Selection{{Kind: "container", Ref: "a"}}}),
		http.StatusForbidden, "start with a step-up window but no data_root.move")
	rec := ef.call(t, userGlob, http.MethodPost, envAgent+"/moves/"+m.ID+"/items/"+it.ID+"/delete-now", nil)
	wantStatus(t, rec, http.StatusForbidden, "delete-now with a step-up window but no data_root.move")
	ef.svc.engine.wg.Wait()
	if ef.oldCopyGone(it) || codeOf(t, rec) == string(i18n.ErrSudoRequired) {
		t.Fatal("the move key was not what refused")
	}
}

func TestAgentConnectedRunsTheEnvironmentsRecoveryAtOnce(t *testing.T) {
	ef := newEngineFixture(t, "a")
	if err := ef.svc.FollowConnections(ef.bus); err != nil {
		t.Fatal(err)
	}
	m, _ := ef.start(t, 24, Actor{UserID: userMover}, "a")
	ef.svc.holds = func(env string) bool { return env == envAgent }
	if !hooks.Publish(ef.bus, agentws.ConnectedEvent, agentws.Connected{EnvID: envAgent}) {
		t.Fatal("publish")
	}
	waitPhase(t, ef, m, ItemGrace)
}

// What the copy dropped (file capabilities, setuid/setgid) and warned about stays on the item, so
// the operator can see the new copy is not byte-for-byte the old one in those respects.
func TestTheCopysStrippedFilesAndWarningsStayOnTheItem(t *testing.T) {
	ef := newEngineFixture(t, "a", "b")
	ef.agent.notes = map[string]CopyResult{"a": {Stripped: []string{"a/bin/tool"}, Warnings: []Check{{Code: "xattrs_dropped", Detail: "a/x"}}}}
	m, _ := ef.start(t, 24, Actor{UserID: userMover}, "a", "b")
	ef.drive(t, m)
	items := ef.items(t, m)
	a, b := items["a"].View("en"), items["b"].View("en")
	if !slices.Equal(a.Stripped, []string{"a/bin/tool"}) || len(a.CopyWarnings) != 1 || a.CopyWarnings[0].Code != "xattrs_dropped" {
		t.Fatalf("item a view = stripped %v warnings %v", a.Stripped, a.CopyWarnings)
	}
	if b.Stripped == nil || b.CopyWarnings == nil || len(b.Stripped)+len(b.CopyWarnings) != 0 {
		t.Fatalf("item b view = stripped %v warnings %v, want empty lists", b.Stripped, b.CopyWarnings)
	}
}

// The local host keeps no agent process, so McHarbor writes the config.json the one-shot agent
// reads: the current root and the roots before it, which a move may copy from.
func TestTheLocalRunnerKeepsTheRootsHistoryTheAgentReads(t *testing.T) {
	h := &hostRunner{dataDir: filepath.ToSlash(t.TempDir())}
	push := func(root string) ConfigResult {
		t.Helper()
		body, _ := json.Marshal(ConfigBody{Root: root, GraceHours: 24}) //nolint:errcheck // fixed input
		out, err := h.Run(context.Background(), envAgent, OpConfig, body)
		if err != nil {
			t.Fatalf("config %q: %v", root, err)
		}
		var res ConfigResult
		if err := json.Unmarshal(out, &res); err != nil {
			t.Fatal(err)
		}
		return res
	}
	read := func() localConfig {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(filepath.FromSlash(h.dataDir), "dataroot", "config.json"))
		if err != nil {
			t.Fatal(err)
		}
		var c localConfig
		if err := json.Unmarshal(raw, &c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	if res := push("/srv/a"); !res.Active || res.Resolved != "/srv/a" {
		t.Fatalf("config reply = %+v", res)
	}
	push("/srv/b")
	if c := read(); c.Root != "/srv/b" || !slices.Equal(c.Previous, []string{"/srv/a"}) || c.GraceHours != 24 {
		t.Fatalf("after a root change: %+v", c)
	}
	push("/srv/a")
	if c := read(); c.Root != "/srv/a" || !slices.Equal(c.Previous, []string{"/srv/b"}) {
		t.Fatalf("back to a: %+v", c)
	}
	if res := push(""); res.Active {
		t.Fatalf("a cleared root is active: %+v", res)
	}
	if c := read(); c.Root != "" || !slices.Equal(c.Previous, []string{"/srv/b", "/srv/a"}) {
		t.Fatalf("cleared: %+v", c)
	}
	for i := range localMaxPreviousRoots + 4 {
		push(fmt.Sprintf("/srv/r%d", i))
	}
	if c := read(); len(c.Previous) != localMaxPreviousRoots {
		t.Fatalf("history = %d roots, want it bounded at %d", len(c.Previous), localMaxPreviousRoots)
	}
	body, _ := json.Marshal(ConfigBody{Root: "relative/x"}) //nolint:errcheck // fixed input
	if _, err := h.Run(context.Background(), envAgent, OpConfig, body); err == nil {
		t.Fatal("a relative root was written")
	}
}

// A root set on the local environment reaches the config the helper reads.
func TestSettingTheLocalRootPushesItsConfig(t *testing.T) {
	f := newRouteFixture(t)
	if _, err := f.svc.db.Exec(`UPDATE environments SET connection_type = 'socket' WHERE id = ?`, envAgent); err != nil {
		t.Fatal(err)
	}
	var pushed []ConfigBody
	f.svc.local = localFunc(func(_ context.Context, _, op string, body []byte) ([]byte, error) {
		if op == OpConfig {
			var c ConfigBody
			if err := json.Unmarshal(body, &c); err != nil {
				return nil, err
			}
			pushed = append(pushed, c)
			return json.Marshal(ConfigResult{Active: c.Root != "", Resolved: c.Root})
		}
		return json.Marshal(ValidateResult{Resolved: "/srv/local", OK: true})
	})
	wantStatus(t, f.call(t, userGlob, http.MethodPut, envAgent, SettingsUpdate{DataRoot: "/srv/local"}), http.StatusOK, "local PUT")
	if len(pushed) != 1 || pushed[0].Root != "/srv/local" {
		t.Fatalf("config pushed = %+v", pushed)
	}
	row, err := f.svc.store.Get(context.Background(), envAgent)
	if err != nil || row.AppliedRoot != "/srv/local" {
		t.Fatalf("row = %+v, %v", row, err)
	}
}

// driveOnce runs one drive and ignores the outage it pauses on, as the recovery job does.
func driveOnce(ef *engineFixture, m Move) {
	_ = ef.svc.engine.Drive(context.Background(), m.ID) //nolint:errcheck // an outage pauses the drive by design
}

// A workload whose health cannot be read for 24 hours (its container was deleted, say) stops
// holding the environment: the item is kept with health_unknown, and its old copy waits for an
// operator, never for the sweeper.
func TestTwentyFourHoursOfHealthErrorsKeepTheItemAndReleaseTheEnvironment(t *testing.T) {
	ef := newEngineFixture(t, "a")
	fp := flaky(ef)
	m, _ := ef.start(t, 0, Actor{UserID: userMover}, "a")
	n := 0
	ef.svc.engine.sleep = func(_ context.Context, d time.Duration) error {
		ef.clock.advance(d)
		if n++; n == 10 {
			fp.setOffline(true)
		}
		return nil
	}
	driveOnce(ef, m)
	for range 47 {
		ef.clock.advance(30 * time.Minute)
		driveOnce(ef, m)
		if it := ef.items(t, m)["a"]; it.Phase != ItemSwitched {
			t.Fatalf("before 24 h of errors: %s/%s", it.Phase, it.ErrorCode)
		}
	}
	ef.clock.advance(31 * time.Minute)
	driveOnce(ef, m)
	it := ef.items(t, m)["a"]
	if it.Phase != ItemKept || it.ErrorCode != ItemReasonHealthUnknown {
		t.Fatalf("after 24 h of errors: %s/%s, want kept/health_unknown", it.Phase, it.ErrorCode)
	}
	if st := ef.move(t, m.ID).State; st == MoveRunning {
		t.Fatal("the move still holds the environment")
	}
	if _, ok, err := ef.svc.moves.ActiveMove(context.Background(), envAgent); ok || err != nil {
		t.Fatalf("environment still held: %v %v", ok, err)
	}
	fp.setOffline(false)
	ef.clock.advance(72 * time.Hour)
	ef.sweep(t)
	if ef.oldCopyGone(it) || ef.items(t, m)["a"].Phase != ItemKept {
		t.Fatal("the old copy of an item whose health was never known was deleted automatically")
	}
	if got, _, err := ef.svc.OldCopies(context.Background(), envAgent, 1, 25, "en"); err != nil || len(got) != 1 || got[0].ErrorMessage == "" {
		t.Fatalf("old copies = %+v %v", got, err)
	}
	if !slices.Contains(ef.audit.actions(), AuditActionOldCopyKept) {
		t.Fatal("no kept audit row")
	}
}

// Only continuous errors count: one answered sample starts the 24 hours again.
func TestAnAnsweredHealthSampleResetsTheErrorClock(t *testing.T) {
	ef := newEngineFixture(t, "a")
	fp := flaky(ef)
	m, _ := ef.start(t, 0, Actor{UserID: userMover}, "a")
	// Every pause in the window drops the agent, so each drive answers once and then errors.
	ef.svc.engine.sleep = func(_ context.Context, d time.Duration) error {
		ef.clock.advance(d)
		fp.setOffline(true)
		return nil
	}
	driveOnce(ef, m)
	ef.clock.advance(20 * time.Hour)
	driveOnce(ef, m)
	fp.setOffline(false)
	driveOnce(ef, m)
	ef.clock.advance(5 * time.Hour)
	driveOnce(ef, m)
	if it := ef.items(t, m)["a"]; it.Phase != ItemSwitched {
		t.Fatalf("after 20 h of errors, one answer and 5 h more: %s/%s", it.Phase, it.ErrorCode)
	}
}
