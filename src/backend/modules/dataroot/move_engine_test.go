// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/audit"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/selfguard"
)

// eventLog is one ordered record of what the agent, the participants and the audit trail saw,
// so a test can assert that the audit row came before the delete.
type eventLog struct {
	mu  sync.Mutex
	evs []string
}

func (l *eventLog) add(e string) {
	l.mu.Lock()
	l.evs = append(l.evs, e)
	l.mu.Unlock()
}

func (l *eventLog) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.evs...)
}

func (l *eventLog) index(e string) int { return slices.Index(l.all(), e) }

// agentItem is the fake agent's journal record and the state of both copies on disk.
type agentItem struct {
	phase, from, to, rel, sha string
	newCopy, oldGone          bool
}

// moveAgent answers validate, config, mkdir and plan through planLink and runs the move ops on an
// in-memory journal; fail injects a refusal per "op:folder".
type moveAgent struct {
	*planLink
	mu    sync.Mutex
	items map[string]*agentItem
	rels  map[string]string
	fail  map[string]error
	log   *eventLog
	// notes is what a copy of the folder named by the key reports it stripped or warned about.
	notes map[string]CopyResult
}

func refusal(code string) error { return &coreagent.DataRootError{Code: code, Message: code} }

func (a *moveAgent) DataRoot(ctx context.Context, op string, body []byte, timeout time.Duration, onProgress func([]byte)) ([]byte, error) {
	switch op {
	case OpCopy, OpVerify, OpSeal, OpSwitched, OpDelete, OpRollback, OpJournal:
	default:
		return a.planLink.DataRoot(ctx, op, body, timeout, onProgress)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var ref MoveRef
	if err := json.Unmarshal(body, &ref); err != nil {
		return nil, err
	}
	it := a.items[ref.ItemID]
	if op == OpCopy {
		var b CopyBody
		if err := json.Unmarshal(body, &b); err != nil {
			return nil, err
		}
		a.rels[ref.ItemID] = b.Rel
	}
	rel := a.rels[ref.ItemID]
	if it != nil {
		rel = it.rel
	}
	a.log.add(op + ":" + rel)
	if err := a.fail[op+":"+rel]; err != nil {
		return nil, err
	}
	reply := json.Marshal
	switch op {
	case OpCopy:
		var b CopyBody
		_ = json.Unmarshal(body, &b) //nolint:errcheck // decoded above
		a.items[ref.ItemID] = &agentItem{phase: PhaseCopied, from: b.From, to: b.To, rel: b.Rel, newCopy: true}
		n := a.notes[b.Rel]
		return reply(CopyResult{Bytes: 100, Entries: 3, Skipped: []string{}, Stripped: n.Stripped, Warnings: n.Warnings})
	case OpVerify:
		it.phase, it.sha = PhaseVerified, "sha-"+ref.ItemID
		if a.fail["mismatch:"+rel] != nil {
			return reply(VerifyResult{ManifestSha256: it.sha, Mismatches: []string{"etc/x"}})
		}
		return reply(VerifyResult{ManifestSha256: it.sha, Entries: 3, Mismatches: []string{}})
	case OpSeal:
		it.phase = PhaseSealed
	case OpSwitched:
		it.phase = PhaseSwitched
	case OpRollback:
		if it == nil || it.phase == PhaseRolledBack {
			return reply(struct{}{})
		}
		if it.phase == PhaseDeleting || it.phase == PhaseDone {
			return nil, refusal("failed")
		}
		it.newCopy, it.phase = false, PhaseRolledBack
	case OpDelete:
		var b DeleteBody
		_ = json.Unmarshal(body, &b) //nolint:errcheck // decoded above
		if it == nil || (it.phase != PhaseSwitched && it.phase != PhaseDeleting && it.phase != PhaseDone) || b.NewRoot != it.to {
			return nil, refusal("failed")
		}
		it.oldGone, it.phase = true, PhaseDone
		return reply(DeleteResult{Removed: 3})
	case OpJournal:
		out := JournalResult{Items: []JournalItem{}}
		for id, it := range a.items {
			out.Items = append(out.Items, JournalItem{MoveRef: MoveRef{ItemID: id}, Phase: it.phase, From: it.from, To: it.to, Rel: it.rel, ManifestSha256: it.sha})
		}
		// The journal answers with the move id the host sent; the fake keys by item only.
		for i := range out.Items {
			out.Items[i].MoveID = a.moveOf(out.Items[i].ItemID)
		}
		return reply(out)
	}
	return reply(struct{}{})
}

// moveOf is filled by the fixture, since the fake journal is keyed by item id.
var moveOfItem sync.Map

func (a *moveAgent) moveOf(itemID string) string {
	v, _ := moveOfItem.Load(itemID)
	s, _ := v.(string)
	return s
}

// engPart is a participant over workloads whose data lives at /srv/data/<ref>: a repoint moves
// the workload's path and recreates its container (a new ID), as the containers participant does.
type engPart struct {
	kind    string
	mu      sync.Mutex
	path    map[string]string
	gen     map[string]int
	healthy map[string]bool
	fail    map[string]error
	hostOK  map[string]bool
	log     *eventLog
}

func (p *engPart) Kind() string { return p.kind }

func (p *engPart) List(_ context.Context, _, root string) ([]dr.Workload, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []dr.Workload
	for _, ref := range slices.Sorted(mapKeys(p.path)) {
		if under(p.path[ref], root) {
			out = append(out, dr.Workload{Kind: p.kind, Ref: ref, Name: ref, Paths: []string{p.path[ref]}, Movable: true})
		}
	}
	return out, nil
}

func mapKeys(m map[string]string) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

func (p *engPart) Stop(_ context.Context, _ string, w dr.Workload) error {
	p.log.add("stop:" + w.Ref)
	return p.fail["stop:"+w.Ref]
}

func (p *engPart) Start(_ context.Context, _ string, w dr.Workload) error {
	p.log.add("start:" + w.Ref)
	return p.fail["start:"+w.Ref]
}

func (p *engPart) Repoint(ctx context.Context, _ string, w dr.Workload, oldPrefix, newPrefix string) error {
	ok, _ := selfguard.Attended(ctx) //nolint:errcheck // WithDecision never fails
	p.mu.Lock()
	defer p.mu.Unlock()
	p.hostOK[w.Ref] = ok
	p.log.add("repoint:" + w.Ref + ":" + oldPrefix + "->" + newPrefix)
	if err := p.fail["repoint:"+w.Ref+":"+newPrefix]; err != nil {
		return err
	}
	if cur := p.path[w.Ref]; cur == oldPrefix || under(cur, oldPrefix) {
		p.path[w.Ref] = newPrefix + strings.TrimPrefix(cur, oldPrefix)
		p.gen[w.Ref]++
	}
	return nil
}

func (p *engPart) Healthy(_ context.Context, _ string, w dr.Workload) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	h, ok := p.healthy[w.Ref]
	return !ok || h, nil
}

// binders lists one container per workload, named after it, with an ID that changes on recreate.
func (p *engPart) binders(context.Context, string) ([]binder, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []binder
	for ref, src := range p.path {
		out = append(out, binder{ID: fmt.Sprintf("%s-%d", ref, p.gen[ref]), Name: ref, Sources: []string{src}})
	}
	return out, nil
}

type fakeAudit struct {
	mu      sync.Mutex
	entries []audit.Entry
	users   []string
	fail    error
	log     *eventLog
}

func (a *fakeAudit) RecordContext(_ context.Context, userID, _ string, e audit.Entry) error {
	if a.fail != nil {
		return a.fail
	}
	a.mu.Lock()
	a.entries = append(a.entries, e)
	a.users = append(a.users, userID)
	a.mu.Unlock()
	a.log.add("audit:" + e.Action)
	return nil
}

func (a *fakeAudit) actions() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []string
	for _, e := range a.entries {
		out = append(out, e.Action)
	}
	return out
}

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func (c *fakeClock) sleep(ctx context.Context, d time.Duration) error {
	c.advance(d)
	return ctx.Err()
}

type engineFixture struct {
	*routeFixture
	agent  *moveAgent
	part   *engPart
	clock  *fakeClock
	log    *eventLog
	audit  *fakeAudit
	runner *fakeRunner
	plans  fakePlans
}

const (
	oldRoot = "/srv/data"
	newRoot = "/mnt/new"
)

// newEngineFixture is an agent environment with root /srv/data and one movable container per
// ref at /srv/data/<ref>, each with an allocation, a move target /mnt/new, a fake clock, an
// audit trail and a backup runner.
func newEngineFixture(t *testing.T, refs ...string) *engineFixture {
	t.Helper()
	f, pl := newPlanFixture(t)
	log := &eventLog{}
	part := &engPart{kind: "container", path: map[string]string{}, gen: map[string]int{}, healthy: map[string]bool{}, fail: map[string]error{}, hostOK: map[string]bool{}, log: log}
	for _, ref := range refs {
		part.path[ref] = oldRoot + "/" + ref
		pl.plan.Items = append(pl.plan.Items, PlanItemResult{ID: itemID("container", ref), Bytes: 100, AllocBytes: 100, Entries: 3, Skipped: []string{}})
		if _, _, err := f.svc.store.Claim(context.Background(), envAgent, Allocation{Name: ref, Kind: "container", Ref: ref, Path: oldRoot + "/" + ref}); err != nil {
			t.Fatal(err)
		}
	}
	ef := &engineFixture{
		routeFixture: f, part: part, log: log, plans: fakePlans{},
		agent:  &moveAgent{planLink: pl, items: map[string]*agentItem{}, rels: map[string]string{}, fail: map[string]error{}, log: log},
		clock:  &fakeClock{t: time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)},
		audit:  &fakeAudit{log: log},
		runner: &fakeRunner{status: backupSucceeded, log: log},
	}
	f.svc.agents = func(string) agentLink { return ef.agent }
	f.svc.useMoveDeps([]dr.Participant{part}, ef.plans)
	f.svc.backups = ef.runner
	f.svc.binders = part.binders
	f.svc.audit = ef.audit
	f.svc.holds = func(string) bool { return false } // tests drive synchronously
	e := f.svc.engine
	e.now, e.sleep = ef.clock.now, ef.clock.sleep
	t.Cleanup(e.Stop)
	return ef
}

// start begins a move of refs as user with the given grace and returns it with its items.
func (ef *engineFixture) start(t *testing.T, grace int, actor Actor, refs ...string) (Move, []MoveItem) {
	t.Helper()
	var sel []Selection
	for _, r := range refs {
		sel = append(sel, Selection{Kind: "container", Ref: r})
	}
	m, items, err := ef.svc.StartMove(context.Background(), envAgent, MoveStartInput{ToRoot: newRoot, Items: sel, GraceHours: &grace}, actor)
	if err != nil {
		t.Fatalf("start move: %v", err)
	}
	for _, it := range items {
		moveOfItem.Store(it.ID, m.ID)
	}
	return m, items
}

func (ef *engineFixture) drive(t *testing.T, m Move) {
	t.Helper()
	if err := ef.svc.engine.Drive(context.Background(), m.ID); err != nil {
		t.Fatalf("drive: %v", err)
	}
}

func (ef *engineFixture) items(t *testing.T, m Move) map[string]MoveItem {
	t.Helper()
	its, err := ef.svc.moves.Items(context.Background(), m.ID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]MoveItem{}
	for _, it := range its {
		out[it.Ref] = it
	}
	return out
}

func (ef *engineFixture) move(t *testing.T, id string) Move {
	t.Helper()
	m, err := ef.svc.moves.Move(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func (ef *engineFixture) allocationPath(t *testing.T, name string) string {
	t.Helper()
	a, ok, err := ef.svc.store.Allocation(context.Background(), envAgent, name)
	if err != nil || !ok {
		t.Fatalf("allocation %s: %v %v", name, ok, err)
	}
	return a.Path
}

func TestEngineMovesEachTickedWorkloadInOrderAndLeavesTheRestAlone(t *testing.T) {
	ef := newEngineFixture(t, "a", "b", "c")
	changed := make(chan dr.Changed, 4)
	if _, err := hooks.Subscribe(ef.bus, dr.ChangedEvent, func(_ context.Context, c dr.Changed) { changed <- c }); err != nil {
		t.Fatal(err)
	}
	m, _ := ef.start(t, 24, Actor{UserID: userMover}, "a", "b")
	if got := storedRoot(t, ef.routeFixture, envAgent); got != newRoot {
		t.Fatalf("root committed = %q, want %s before anything moves", got, newRoot)
	}
	select {
	case c := <-changed:
		if c.MoveID != m.ID || c.DataRoot != newRoot || c.PreviousRoot != oldRoot || c.Reason != ChangeMoved {
			t.Fatalf("Changed = %+v", c)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no Changed event for the move")
	}
	ef.drive(t, m)
	items := ef.items(t, m)
	for _, ref := range []string{"a", "b"} {
		it := items[ref]
		if it.Phase != ItemGrace || it.ManifestSHA256 == "" || it.DeleteAfter == "" {
			t.Fatalf("item %s = %+v, want grace with a manifest and a delete time", ref, it)
		}
		if got := ef.allocationPath(t, ref); got != newRoot+"/"+ref {
			t.Fatalf("allocation %s = %s", ref, got)
		}
	}
	if _, ok := items["c"]; ok {
		t.Fatal("an unticked workload became a move item")
	}
	want := []string{
		"stop:a", "copy:a", "verify:a", "seal:a", "repoint:a:/srv/data/a->/mnt/new/a", "switched:a", "start:a",
		"stop:b", "copy:b", "verify:b", "seal:b", "repoint:b:/srv/data/b->/mnt/new/b", "switched:b", "start:b",
	}
	if got := ef.log.all(); !slices.Equal(got, want) {
		t.Fatalf("order\n got %v\nwant %v", got, want)
	}
	if st := ef.move(t, m.ID).State; st != MoveWaiting {
		t.Fatalf("move state = %s, want waiting while old copies are due", st)
	}
}

func TestEngineRollsBackTheFailedWorkloadAndContinues(t *testing.T) {
	for _, tc := range []struct{ name, key, reason string }{
		{"copy refused", "copy:b", "no_space"},
		{"verify mismatch", "mismatch:b", ItemReasonChecksumMismatch},
		{"seal refused", "seal:b", "failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ef := newEngineFixture(t, "a", "b", "c")
			ef.agent.fail[tc.key] = refusal(tc.reason)
			if tc.key == "mismatch:b" {
				ef.agent.fail[tc.key] = errors.New("mismatch")
			}
			m, _ := ef.start(t, 24, Actor{UserID: userMover}, "a", "b", "c")
			ef.drive(t, m)
			items := ef.items(t, m)
			if items["a"].Phase != ItemGrace || items["c"].Phase != ItemGrace {
				t.Fatalf("a=%s c=%s, want both moved", items["a"].Phase, items["c"].Phase)
			}
			b := items["b"]
			if b.Phase != ItemRolledBack || b.ErrorCode != tc.reason {
				t.Fatalf("b = %s/%s, want rolled_back/%s", b.Phase, b.ErrorCode, tc.reason)
			}
			if ef.log.index("rollback:b") < 0 || ef.log.index("start:b") < ef.log.index("rollback:b") {
				t.Fatalf("b not rolled back then restarted: %v", ef.log.all())
			}
			if slices.ContainsFunc(ef.log.all(), func(e string) bool { return strings.HasPrefix(e, "repoint:b") }) {
				t.Fatal("a workload that failed before the switch was repointed")
			}
			if ai := ef.agent.items[b.ID]; ai != nil && ai.newCopy {
				t.Fatal("the rollback left the new copy of b")
			}
			if got := ef.allocationPath(t, "b"); got != oldRoot+"/b" {
				t.Fatalf("allocation b = %s, want the old path", got)
			}
			if !slices.Contains(ef.audit.actions(), AuditActionMoveRolledBack) {
				t.Fatal("no rollback audit row")
			}
		})
	}
}

func TestEngineRollsBackAWorkloadUnhealthyInItsWindow(t *testing.T) {
	ef := newEngineFixture(t, "a")
	ef.part.healthy["a"] = false
	m, _ := ef.start(t, 24, Actor{UserID: userMover}, "a")
	start := ef.clock.now()
	ef.drive(t, m)
	it := ef.items(t, m)["a"]
	if it.Phase != ItemRolledBack || it.ErrorCode != ItemReasonUnhealthy {
		t.Fatalf("item = %s/%s, want rolled_back/unhealthy", it.Phase, it.ErrorCode)
	}
	if waited := ef.clock.now().Sub(start); waited >= healthWindow {
		t.Fatalf("rolled back after %s; an unhealthy sample must not wait for the window to end", waited)
	}
	if ef.log.index("repoint:a:/mnt/new/a->/srv/data/a") < 0 || ef.part.path["a"] != oldRoot+"/a" {
		t.Fatalf("not pointed back at the old copy: %v", ef.log.all())
	}
	if got := ef.allocationPath(t, "a"); got != oldRoot+"/a" {
		t.Fatalf("allocation = %s", got)
	}
	if ef.agent.items[it.ID].oldGone || ef.agent.items[it.ID].newCopy {
		t.Fatal("rollback after the switch must keep the old copy and remove the new one")
	}
	if st := ef.move(t, m.ID).State; st != MoveFailed {
		t.Fatalf("move state = %s, want failed when nothing moved", st)
	}
}

func TestEngineRepointCarriesTheStartersHostSelfDecision(t *testing.T) {
	for _, tc := range []struct {
		name    string
		started bool
		holds   bool
		want    bool
	}{
		{"allowed and still held", true, true, true},
		{"allowed then revoked", true, false, false},
		{"refused at the start", false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ef := newEngineFixture(t, "a")
			ef.svc.hostSelfFor = func(_ context.Context, userID string) (bool, error) { return userID == userMover && tc.holds, nil }
			m, _ := ef.start(t, 24, Actor{UserID: userMover, HostSelf: tc.started}, "a")
			ef.drive(t, m)
			if got := ef.part.hostOK["a"]; got != tc.want {
				t.Fatalf("repoint saw host_self %v, want %v", got, tc.want)
			}
		})
	}
}

func TestEngineReadsBackupPlansBeforeTheRepointChangesTheContainerID(t *testing.T) {
	ef := newEngineFixture(t, "a")
	ef.plans["a-0"] = "plan-a"
	m, _ := ef.start(t, 24, Actor{UserID: userMover}, "a")
	ef.drive(t, m)
	it := ef.items(t, m)["a"]
	if ef.part.gen["a"] == 0 {
		t.Fatal("the fake did not recreate the container")
	}
	if it.BackupPlanIDs != "plan-a" || !it.View("en").HasBackupPlan {
		t.Fatalf("plans kept on the item = %q", it.BackupPlanIDs)
	}
}

func TestStartMoveIsRefusedInDemoModeAndWithNothingTicked(t *testing.T) {
	ef := newEngineFixture(t, "a")
	if _, _, err := ef.svc.StartMove(context.Background(), envAgent, MoveStartInput{ToRoot: newRoot}, Actor{}); !isRefusal(err, ErrDataRootNothingTicked) {
		t.Fatalf("nothing ticked: %v", err)
	}
	ef.demo = true
	if _, _, err := ef.svc.StartMove(context.Background(), envAgent, MoveStartInput{ToRoot: newRoot, Items: []Selection{{Kind: "container", Ref: "a"}}}, Actor{}); !isRefusal(err, ErrDataRootDemoMode) {
		t.Fatalf("demo: %v", err)
	}
	if got := storedRoot(t, ef.routeFixture, envAgent); got != oldRoot {
		t.Fatalf("a refused start moved the root to %q", got)
	}
}

func isRefusal(err error, code i18n.MsgCode) bool {
	var r *Refusal
	return errors.As(err, &r) && r.Code == code
}

// TestEngineRecoversFromACrashAtEveryPhase is the crash-point property (§ 8.3, AC 7): whatever
// phase the process died in, one drive ends the item rolled back (before the switch) or moved
// (after it), the old copy is never gone while the new one is, and a second drive changes nothing.
func TestEngineRecoversFromACrashAtEveryPhase(t *testing.T) {
	type crash struct {
		dbPhase, journal string
		onNew            bool
		want             string
		noLister         bool
	}
	cases := []crash{
		{ItemStopping, "", false, ItemRolledBack, false},
		{ItemStopping, PhaseCopying, false, ItemRolledBack, false},
		{ItemStopping, PhaseCopied, false, ItemRolledBack, false},
		{ItemCopied, PhaseCopied, false, ItemRolledBack, false},
		{ItemCopied, PhaseVerified, false, ItemRolledBack, false},
		{ItemVerified, PhaseVerified, false, ItemRolledBack, false},
		{ItemVerified, PhaseSealed, false, ItemRolledBack, false},
		{ItemVerified, "rolling_back", false, ItemRolledBack, false},
		{ItemSwitching, PhaseSealed, false, ItemRolledBack, false},
		{ItemSwitching, PhaseSealed, true, ItemGrace, false},
		{ItemSwitching, PhaseSwitched, true, ItemGrace, false},
		{ItemSwitching, PhaseSwitched, true, ItemGrace, true},
		{ItemSwitched, PhaseSwitched, true, ItemGrace, false},
		{ItemHealthy, PhaseSwitched, true, ItemGrace, false},
	}
	for _, c := range cases {
		t.Run(c.dbPhase+"/"+c.journal+fmt.Sprintf("/onNew=%v/noLister=%v", c.onNew, c.noLister), func(t *testing.T) {
			ef := newEngineFixture(t, "a")
			m, items := ef.start(t, 24, Actor{UserID: userMover}, "a")
			it := items[0]
			path := []string{ItemPending, ItemStopping, ItemCopied, ItemVerified, ItemSwitching, ItemSwitched, ItemHealthy}
			for i := 1; i < len(path) && path[i-1] != c.dbPhase; i++ {
				var err error
				it, err = ef.svc.moves.SetItemPhase(context.Background(), it.ID, path[i-1], path[i], func(x *MoveItem) {
					x.ManifestSHA256 = "sha-" + x.ID
					x.HealthUntil = ef.svc.engine.stamp(ef.clock.now().Add(5 * time.Minute))
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			if c.journal != "" {
				ef.agent.items[it.ID] = &agentItem{phase: c.journal, from: oldRoot, to: newRoot, rel: "a", sha: "sha-" + it.ID, newCopy: true}
			}
			if c.onNew {
				ef.part.path["a"] = newRoot + "/a"
			}
			if c.noLister {
				ef.svc.binders = nil
			}
			ef.drive(t, m)
			got := ef.items(t, m)["a"]
			if got.Phase != c.want {
				t.Fatalf("after recovery: %s (%s), want %s; log %v", got.Phase, got.ErrorCode, c.want, ef.log.all())
			}
			if ai := ef.agent.items[it.ID]; ai != nil && ai.oldGone && !ai.newCopy {
				t.Fatal("both copies gone")
			}
			if c.want == ItemRolledBack && ef.part.path["a"] != oldRoot+"/a" {
				t.Fatalf("rolled back but the workload points at %s", ef.part.path["a"])
			}
			if c.want == ItemGrace && ef.part.path["a"] != newRoot+"/a" {
				t.Fatalf("moved but the workload points at %s", ef.part.path["a"])
			}
			before := ef.log.all()
			ef.drive(t, m)
			if after := ef.log.all(); len(after) != len(before) {
				t.Fatalf("a second drive acted again: %v", after[len(before):])
			}
		})
	}
}

func TestEngineWithNoParticipantFailsTheItemWithoutTouchingIt(t *testing.T) {
	ef := newEngineFixture(t, "a")
	m, _ := ef.start(t, 24, Actor{UserID: userMover}, "a")
	ef.svc.useMoveDeps(nil, nil)
	ef.drive(t, m)
	if it := ef.items(t, m)["a"]; it.Phase != ItemFailed || it.ErrorCode != ItemReasonParticipantMissing {
		t.Fatalf("item = %s/%s", it.Phase, it.ErrorCode)
	}
	if len(ef.log.all()) != 0 {
		t.Fatalf("something was touched: %v", ef.log.all())
	}
}
