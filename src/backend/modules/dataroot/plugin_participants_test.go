// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

const (
	plugSlug = "plug-x"
	plugKey  = "plugx.move"
	delSlug  = "plug-d"
	delKey   = "plugd.move"
)

// grantChecker answers the plugin route gate from a fixed grant list, so a test controls exactly
// which user holds the plugin's own key.
type grantChecker map[string]bool

func (g grantChecker) HasPermissionInContext(_ context.Context, userID, _, perm string) (bool, error) {
	return g[userID+"|"+perm], nil
}

// fakePlugin is one plugin's in-memory workloads and delegate mover, served through a real
// router.PluginRouter whose routes sit behind the plugin permission middleware.
type fakePlugin struct {
	mu       sync.Mutex
	paths    map[string]string
	users    []string
	log      *eventLog
	statuses []DelegateStatus
	applied  []delegateApply
	healthy  bool
	// listStatus, when set, makes the list route answer with that failure.
	listStatus int
	// hang names a route ("stop", "status", ...) that never answers until release is closed.
	hang    string
	release chan struct{}
	// applyFail and statusFail are HTTP failures the apply and status routes answer with, one per
	// call, before they answer normally.
	applyFail  []int
	statusFail []int
}

// held blocks a hung route until the test releases it, so a call the host abandons still ends.
func (p *fakePlugin) held(op string) {
	if p.hang == op && p.release != nil {
		<-p.release
	}
}

// failNext pops the next queued failure from q, 0 when none is left.
func (p *fakePlugin) failNext(q *[]int) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(*q) == 0 {
		return 0
	}
	code := (*q)[0]
	*q = (*q)[1:]
	return code
}

func (p *fakePlugin) seen(r *http.Request) {
	if u := auth.UserFromContext(r.Context()); u != nil {
		p.mu.Lock()
		p.users = append(p.users, u.ID)
		p.mu.Unlock()
	}
}

func writeOK(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": data}) //nolint:errcheck // test server
}

func (p *fakePlugin) routes(checker grantChecker) *router.PluginRouter {
	gate := func(perm string, h http.HandlerFunc) http.Handler {
		return router.PluginPermissionMiddleware(checker, perm)(h)
	}
	body := func(r *http.Request) pluginWorkloadBody {
		var b pluginWorkloadBody
		_ = json.NewDecoder(r.Body).Decode(&b) //nolint:errcheck // test server
		return b
	}
	lifecycle := func(op string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			p.seen(r)
			p.held(op)
			b := body(r)
			p.mu.Lock()
			defer p.mu.Unlock()
			switch op {
			case "repoint":
				p.log.add("plug:repoint:" + b.Ref + ":" + b.OldPrefix + "->" + b.NewPrefix)
				if cur := p.paths[b.Ref]; cur == b.OldPrefix || under(cur, b.OldPrefix) {
					p.paths[b.Ref] = b.NewPrefix + strings.TrimPrefix(cur, b.OldPrefix)
				}
			default:
				p.log.add("plug:" + op + ":" + b.Ref)
			}
			writeOK(w, nil)
		}
	}
	list := func(w http.ResponseWriter, r *http.Request) {
		p.seen(r)
		if p.listStatus != 0 {
			http.Error(w, "plugin broke", p.listStatus)
			return
		}
		root := r.URL.Query().Get("root")
		if r.URL.Query().Get("env") == "" {
			http.Error(w, "no env", http.StatusBadRequest)
			return
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		out := []pluginWorkload{}
		for _, ref := range slices.Sorted(mapKeys(p.paths)) {
			if under(p.paths[ref], root) {
				out = append(out, pluginWorkload{Ref: ref, Name: "pod " + ref, Paths: []string{p.paths[ref]}, Movable: true})
			}
		}
		writeOK(w, out)
	}
	health := func(w http.ResponseWriter, r *http.Request) {
		p.seen(r)
		writeOK(w, map[string]bool{"healthy": p.healthy})
	}
	apply := func(w http.ResponseWriter, r *http.Request) {
		p.seen(r)
		if code := p.failNext(&p.applyFail); code != 0 {
			http.Error(w, "plugin updating", code)
			return
		}
		var b delegateApply
		_ = json.NewDecoder(r.Body).Decode(&b) //nolint:errcheck // test server
		p.mu.Lock()
		p.applied = append(p.applied, b)
		p.mu.Unlock()
		writeOK(w, nil)
	}
	status := func(w http.ResponseWriter, r *http.Request) {
		p.seen(r)
		p.held("status")
		if code := p.failNext(&p.statusFail); code != 0 {
			http.Error(w, "plugin updating", code)
			return
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		st := DelegateStatus{State: DelegatePending}
		if len(p.applied) > 0 && len(p.statuses) > 0 {
			st = p.statuses[0]
			if len(p.statuses) > 1 {
				p.statuses = p.statuses[1:]
			}
		}
		writeOK(w, st)
	}
	pr := router.NewPluginRouter(slog.New(slog.NewTextHandler(io.Discard, nil)))
	pr.Set(plugSlug, []router.PluginRoute{
		{Method: http.MethodGet, Pattern: "/plugx/dr/list", Permission: plugKey, Handler: gate(plugKey, list)},
		{Method: http.MethodPost, Pattern: "/plugx/dr/stop", Permission: plugKey, Handler: gate(plugKey, lifecycle("stop"))},
		{Method: http.MethodPost, Pattern: "/plugx/dr/repoint", Permission: plugKey, Handler: gate(plugKey, lifecycle("repoint"))},
		{Method: http.MethodPost, Pattern: "/plugx/dr/start", Permission: plugKey, Handler: gate(plugKey, lifecycle("start"))},
		{Method: http.MethodGet, Pattern: "/plugx/dr/health", Permission: plugKey, Handler: gate(plugKey, health)},
	})
	pr.Set(delSlug, []router.PluginRoute{
		{Method: http.MethodPost, Pattern: "/plugd/dr/apply", Permission: delKey, Handler: gate(delKey, apply)},
		{Method: http.MethodGet, Pattern: "/plugd/dr/status", Permission: delKey, Handler: gate(delKey, status)},
	})
	return pr
}

func lifecycleDecl() plugincaps.Capability {
	return plugincaps.Capability{
		Plugin: plugSlug, Kind: plugincaps.KindDataRootParticipant, Mode: plugincaps.DataRootModeLifecycle,
		LabelKey: "dataRoot.label", LabelNS: "plugx",
		Routes: map[string]string{
			"list": "/api/plugx/dr/list", "stop": "/api/plugx/dr/stop", "repoint": "/api/plugx/dr/repoint",
			"start": "/api/plugx/dr/start", "health": "/api/plugx/dr/health",
		},
	}
}

func delegateDecl() plugincaps.Capability {
	return plugincaps.Capability{
		Plugin: delSlug, Kind: plugincaps.KindDataRootParticipant, Mode: plugincaps.DataRootModeDelegate,
		LabelKey: "dataRoot.label", LabelNS: "plugd",
		Routes: map[string]string{"apply": "/api/plugd/dr/apply", "status": "/api/plugd/dr/status"},
	}
}

// withPlugins gives ef one lifecycle plugin with workload "p1" at /srv/data/p1 and one delegate
// plugin; the mover holds both plugins' keys unless grant is false.
func withPlugins(t *testing.T, ef *engineFixture, grant bool) *fakePlugin {
	t.Helper()
	fp := &fakePlugin{paths: map[string]string{"p1": oldRoot + "/p1"}, log: ef.log, healthy: true}
	checker := grantChecker{userMover + "|" + plugKey: grant, userMover + "|" + delKey: grant}
	ef.svc.plugins = newPluginParticipants(fp.routes(checker), func() []plugincaps.Capability {
		return []plugincaps.Capability{lifecycleDecl(), delegateDecl()}
	})
	kind := PluginKindPrefix + plugSlug
	ef.agent.plan.Items = append(ef.agent.plan.Items, PlanItemResult{ID: itemID(kind, "p1"), Bytes: 100, AllocBytes: 100, Entries: 3, Skipped: []string{}})
	return fp
}

func asUser(id string) context.Context {
	return context.WithValue(context.Background(), auth.UserContextKey, &auth.User{ID: id, Username: id})
}

// TestPluginParticipantCallsAsTheRequesterAndIsDeniedWithoutTheKey is the test floor's in-process
// identity row: the host reaches the plugin's route as the requester, so the plugin's own gate
// refuses one who lacks its key, and a call with no requester at all is refused before the router.
func TestPluginParticipantCallsAsTheRequesterAndIsDeniedWithoutTheKey(t *testing.T) {
	ef := newEngineFixture(t)
	fp := withPlugins(t, ef, true)
	ps := ef.svc.plugins.lifecycle()
	if len(ps) != 1 || ps[0].Kind() != PluginKindPrefix+plugSlug {
		t.Fatalf("lifecycle participants = %v", ps)
	}
	ws, err := ps[0].List(asUser(userMover), envAgent, oldRoot)
	if err != nil || len(ws) != 1 || ws[0].Ref != "p1" || ws[0].Kind != PluginKindPrefix+plugSlug {
		t.Fatalf("list as the mover = %+v, %v", ws, err)
	}
	if !slices.Equal(fp.users, []string{userMover}) {
		t.Fatalf("plugin saw users %v, want the requester", fp.users)
	}
	if _, err := ps[0].List(asUser(userView), envAgent, oldRoot); err == nil {
		t.Fatal("a requester without the plugin's key was let through")
	}
	if _, err := ps[0].List(context.Background(), envAgent, oldRoot); err == nil || !strings.Contains(err.Error(), "requester") {
		t.Fatalf("a call with no requester = %v, want refused", err)
	}
	if err := ps[0].Stop(asUser(userView), envAgent, dr.Workload{Ref: "p1"}); err == nil {
		t.Fatal("stop without the plugin's key was let through")
	}
}

// TestNoParticipantPluginsPlansWithoutThem is the absence row: no plugin declares the kind (or no
// plugin router is wired), and the plan lists the host's own workloads only.
func TestNoParticipantPluginsPlansWithoutThem(t *testing.T) {
	ef := newEngineFixture(t, "a")
	for name, pp := range map[string]*pluginParticipants{
		"unwired": nil,
		"empty":   newPluginParticipants(nil, func() []plugincaps.Capability { return nil }),
		"no list": newPluginParticipants(nil, nil),
	} {
		ef.svc.plugins = pp
		plan, err := ef.svc.MovePlan(asUser(userMover), envAgent, MovePlanInput{ToRoot: newRoot})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(plan.Items) != 1 || plan.Items[0].Kind != "container" {
			t.Fatalf("%s: items = %+v", name, plan.Items)
		}
		if ef.svc.participant(PluginKindPrefix+plugSlug) != nil {
			t.Fatalf("%s: a plugin participant appeared from nowhere", name)
		}
	}
}

// TestLifecyclePluginWorkloadMovesThroughTheSamePhasesAsAContainer is AC 5: a ticked plugin
// workload is stopped, copied, verified, sealed, repointed, switched, started and health-watched by
// the host engine, every plugin call as the move's requester though the drive has no session.
func TestLifecyclePluginWorkloadMovesThroughTheSamePhasesAsAContainer(t *testing.T) {
	ef := newEngineFixture(t, "a")
	fp := withPlugins(t, ef, true)
	kind := PluginKindPrefix + plugSlug
	plan, err := ef.svc.MovePlan(asUser(userMover), envAgent, MovePlanInput{ToRoot: newRoot})
	if err != nil {
		t.Fatal(err)
	}
	p1 := itemOf(t, plan, kind, "p1")
	if !p1.Movable || p1.Folder != "p1" || p1.LabelNS != "plugx" || p1.LabelKey != "dataRoot.label" {
		t.Fatalf("planned plugin workload = %+v", p1)
	}
	grace := 24
	m, items, err := ef.svc.StartMove(asUser(userMover), envAgent, MoveStartInput{ToRoot: newRoot, GraceHours: &grace,
		Items: []Selection{{Kind: kind, Ref: "p1"}}}, Actor{UserID: userMover})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		moveOfItem.Store(it.ID, m.ID)
	}
	fp.users = nil
	ef.drive(t, m)
	if got := ef.items(t, m)["p1"]; got.Phase != ItemGrace {
		t.Fatalf("plugin item = %s/%s (%s), want grace", got.Phase, got.ErrorCode, got.ErrorDetail)
	}
	want := []string{"plug:stop:p1", "copy:p1", "verify:p1", "seal:p1", "plug:repoint:p1:/srv/data/p1->/mnt/new/p1", "switched:p1", "plug:start:p1"}
	if got := ef.log.all(); !slices.Equal(got, want) {
		t.Fatalf("order\n got %v\nwant %v", got, want)
	}
	if len(fp.users) == 0 || slices.ContainsFunc(fp.users, func(u string) bool { return u != userMover }) {
		t.Fatalf("plugin calls made as %v, want only the requester", fp.users)
	}
	// G5 for a plugin workload: a plugin still listing a path inside the old copy keeps it.
	fp.mu.Lock()
	fp.paths["p2"] = oldRoot + "/p1/sub"
	fp.mu.Unlock()
	ef.clock.advance(25 * time.Hour)
	ef.sweep(t)
	if got := ef.items(t, m)["p1"]; got.Phase != ItemKept || got.ErrorCode != ItemReasonInUse {
		t.Fatalf("old copy still listed by the plugin: %s/%s, want kept/in_use", got.Phase, got.ErrorCode)
	}
}

// TestDelegatePluginAppliesItselfAndIsNamedInTheEvent is AC 7: a ticked delegate participant is
// started with apply, polled through status until done, its status is on the item, and its slug is
// in the Changed event's Delegated so it does not also apply the root on its own.
func TestDelegatePluginAppliesItselfAndIsNamedInTheEvent(t *testing.T) {
	ef := newEngineFixture(t, "a")
	fp := withPlugins(t, ef, true)
	fp.statuses = []DelegateStatus{{State: DelegateRunning, Message: "copying vm1", Progress: 40}, {State: DelegateDone, Message: "move.done", Progress: 100}}
	changed := make(chan dr.Changed, 4)
	if _, err := hooks.Subscribe(ef.bus, dr.ChangedEvent, func(_ context.Context, c dr.Changed) { changed <- c }); err != nil {
		t.Fatal(err)
	}
	kind := PluginKindPrefix + delSlug
	plan, err := ef.svc.MovePlan(asUser(userMover), envAgent, MovePlanInput{ToRoot: newRoot})
	if err != nil {
		t.Fatal(err)
	}
	d := itemOf(t, plan, kind, delSlug)
	if !d.Movable || !d.Delegate || d.Folder != "" || d.LabelNS != "plugd" {
		t.Fatalf("planned delegate = %+v", d)
	}
	grace := 24
	m, _, err := ef.svc.StartMove(asUser(userMover), envAgent, MoveStartInput{ToRoot: newRoot, GraceHours: &grace,
		Items: []Selection{{Kind: "container", Ref: "a"}, {Kind: kind, Ref: delSlug}}}, Actor{UserID: userMover})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case c := <-changed:
		if !slices.Equal(c.Delegated, []string{delSlug}) {
			t.Fatalf("Delegated = %v, want [%s]", c.Delegated, delSlug)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no Changed event")
	}
	ef.drive(t, m)
	var got MoveItem
	its, err := ef.svc.moves.Items(context.Background(), m.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range its {
		if it.Kind == kind {
			got = it
		}
	}
	if got.Phase != ItemDone {
		t.Fatalf("delegate item = %s/%s (%s), want done", got.Phase, got.ErrorCode, got.ErrorDetail)
	}
	if len(fp.applied) != 1 || fp.applied[0].MoveID != m.ID || fp.applied[0].ToRoot != newRoot || fp.applied[0].FromRoot != oldRoot {
		t.Fatalf("apply calls = %+v", fp.applied)
	}
	v := got.View(i18n.EN)
	if v.Delegate == nil || v.Delegate.State != DelegateDone || v.Delegate.Message != "move.done" {
		t.Fatalf("item view delegate status = %+v", v.Delegate)
	}
	if slices.ContainsFunc(ef.log.all(), func(e string) bool { return strings.HasSuffix(e, ":") || strings.Contains(e, delSlug) }) {
		t.Fatalf("the agent copied something for the delegate: %v", ef.log.all())
	}
}

// TestDelegatePluginFailureFailsOnlyItsItem: a failed status ends the item failed with its
// message as the cause; an unticked delegate is not named in Delegated.
func TestDelegatePluginFailureFailsOnlyItsItem(t *testing.T) {
	ef := newEngineFixture(t, "a")
	fp := withPlugins(t, ef, true)
	fp.statuses = []DelegateStatus{{State: DelegateFailed, Message: "guest vm1 is running"}}
	kind := PluginKindPrefix + delSlug
	grace := 24
	m, _, err := ef.svc.StartMove(asUser(userMover), envAgent, MoveStartInput{ToRoot: newRoot, GraceHours: &grace,
		Items: []Selection{{Kind: kind, Ref: delSlug}}}, Actor{UserID: userMover})
	if err != nil {
		t.Fatal(err)
	}
	ef.drive(t, m)
	its, err := ef.svc.moves.Items(context.Background(), m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(its) != 1 || its[0].Phase != ItemFailed || its[0].ErrorCode != ItemReasonDelegateFailed || !strings.Contains(its[0].ErrorDetail, "vm1") {
		t.Fatalf("delegate item = %+v", its)
	}
	if dataRootMessages[i18n.NL][ItemReasonMessage(ItemReasonDelegateFailed)] == "" {
		t.Fatal("delegate_failed has no Dutch text")
	}

	ef2 := newEngineFixture(t, "a")
	withPlugins(t, ef2, true)
	changed := make(chan dr.Changed, 4)
	if _, err := hooks.Subscribe(ef2.bus, dr.ChangedEvent, func(_ context.Context, c dr.Changed) { changed <- c }); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ef2.svc.StartMove(asUser(userMover), envAgent, MoveStartInput{ToRoot: newRoot, GraceHours: &grace,
		Items: []Selection{{Kind: "container", Ref: "a"}}}, Actor{UserID: userMover}); err != nil {
		t.Fatal(err)
	}
	select {
	case c := <-changed:
		if len(c.Delegated) != 0 {
			t.Fatalf("an unticked delegate was named: %v", c.Delegated)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no Changed event")
	}
}

// TestDelegatePluginWithoutTheKeyFailsItsItem: the apply runs as the requester, so a requester who
// lost the plugin's key gets the item failed, never a move made in their name.
func TestDelegatePluginWithoutTheKeyFailsItsItem(t *testing.T) {
	ef := newEngineFixture(t, "a")
	withPlugins(t, ef, true)
	kind := PluginKindPrefix + delSlug
	grace := 24
	m, _, err := ef.svc.StartMove(asUser(userMover), envAgent, MoveStartInput{ToRoot: newRoot, GraceHours: &grace,
		Items: []Selection{{Kind: kind, Ref: delSlug}}}, Actor{UserID: userMover})
	if err != nil {
		t.Fatal(err)
	}
	fp := &fakePlugin{paths: map[string]string{}, log: ef.log}
	ef.svc.plugins = newPluginParticipants(fp.routes(grantChecker{}), func() []plugincaps.Capability {
		return []plugincaps.Capability{delegateDecl()}
	})
	ef.drive(t, m)
	its, err := ef.svc.moves.Items(context.Background(), m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if its[0].Phase != ItemFailed || its[0].ErrorCode != ItemReasonDelegateFailed || len(fp.applied) != 0 {
		t.Fatalf("delegate item without the key = %s/%s, applied %v", its[0].Phase, its[0].ErrorCode, fp.applied)
	}
}

// TestPlanSurvivesAPluginParticipantItCannotList is the fix-round row: a lifecycle plugin whose
// list route refuses the requester (403) or breaks (500) is listed as unavailable with a reason,
// and the plan still carries the host's own workloads and the other participants.
func TestPlanSurvivesAPluginParticipantItCannotList(t *testing.T) {
	kind := PluginKindPrefix + plugSlug
	cases := []struct {
		name   string
		grant  bool
		status int
		want   string
	}{
		{"forbidden", false, 0, ReasonParticipantForbidden},
		{"plugin error", true, http.StatusInternalServerError, ReasonParticipantUnavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ef := newEngineFixture(t, "a")
			fp := withPlugins(t, ef, c.grant)
			fp.listStatus = c.status
			plan, err := ef.svc.MovePlan(asUser(userMover), envAgent, MovePlanInput{ToRoot: newRoot})
			if err != nil {
				t.Fatalf("plan failed: %v", err)
			}
			_ = itemOf(t, plan, "container", "a")
			_ = itemOf(t, plan, PluginKindPrefix+delSlug, delSlug)
			if len(plan.Unavailable) != 1 {
				t.Fatalf("unavailable = %+v", plan.Unavailable)
			}
			u := plan.Unavailable[0]
			if u.Kind != kind || u.Reason != c.want || u.LabelNS != "plugx" || u.LabelKey != "dataRoot.label" {
				t.Fatalf("unavailable = %+v, want %s", u, c.want)
			}
			for _, lang := range []i18n.Lang{i18n.EN, i18n.NL, i18n.DE, i18n.ES, i18n.FR, i18n.PT} {
				if dataRootMessages[lang][ItemReasonMessage(c.want)] == "" {
					t.Fatalf("%s has no %s text", lang, c.want)
				}
			}
		})
	}
}

// TestPlanListsADelegateWithoutRoutesAsUnavailable: a delegate that declares no apply or status
// route cannot move anything, so the plan names it unavailable rather than offering a tick.
func TestPlanListsADelegateWithoutRoutesAsUnavailable(t *testing.T) {
	ef := newEngineFixture(t, "a")
	fp := &fakePlugin{paths: map[string]string{}, log: ef.log}
	d := delegateDecl()
	d.Routes = map[string]string{"status": "/api/plugd/dr/status"}
	ef.svc.plugins = newPluginParticipants(fp.routes(grantChecker{}), func() []plugincaps.Capability { return []plugincaps.Capability{d} })
	plan, err := ef.svc.MovePlan(asUser(userMover), envAgent, MovePlanInput{ToRoot: newRoot})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Unavailable) != 1 || plan.Unavailable[0].Kind != PluginKindPrefix+delSlug || plan.Unavailable[0].Reason != ReasonParticipantUnavailable {
		t.Fatalf("unavailable = %+v", plan.Unavailable)
	}
	for _, it := range plan.Items {
		if it.Kind == PluginKindPrefix+delSlug {
			t.Fatalf("an unusable delegate was offered: %+v", it)
		}
	}
}

// TestPlanStillFailsWhenAHostParticipantCannotList: only plugins are tolerated.
func TestPlanStillFailsWhenAHostParticipantCannotList(t *testing.T) {
	ef := newEngineFixture(t, "a")
	ef.svc.participants = append(ef.svc.participants, failingParticipant{})
	if _, err := ef.svc.MovePlan(asUser(userMover), envAgent, MovePlanInput{ToRoot: newRoot}); err == nil {
		t.Fatal("a host participant's list failure was swallowed")
	}
}

type failingParticipant struct{ dr.Participant }

func (failingParticipant) Kind() string { return "broken" }
func (failingParticipant) List(context.Context, string, string) ([]dr.Workload, error) {
	return nil, io.ErrUnexpectedEOF
}

// TestPluginItemsKeepTheirKindLabelOnTheStoredItem: the label a plugin declares is stored on the
// item at start, so the progress rows and the cleanup list still name the kind after the plugin is
// unloaded; a host workload carries none.
func TestPluginItemsKeepTheirKindLabelOnTheStoredItem(t *testing.T) {
	ef := newEngineFixture(t, "a")
	withPlugins(t, ef, true)
	kind := PluginKindPrefix + plugSlug
	grace := 24
	m, _, err := ef.svc.StartMove(asUser(userMover), envAgent, MoveStartInput{ToRoot: newRoot, GraceHours: &grace,
		Items: []Selection{{Kind: "container", Ref: "a"}, {Kind: kind, Ref: "p1"}}}, Actor{UserID: userMover})
	if err != nil {
		t.Fatal(err)
	}
	ef.svc.plugins = nil // the plugin is gone; the stored label must still answer
	v, err := ef.svc.MoveDetail(context.Background(), envAgent, m.ID, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, it := range v.Items {
		switch it.Kind {
		case kind:
			seen++
			if it.LabelNS != "plugx" || it.LabelKey != "dataRoot.label" {
				t.Fatalf("plugin item label = %q/%q, want plugx/dataRoot.label", it.LabelNS, it.LabelKey)
			}
		default:
			if it.LabelNS != "" || it.LabelKey != "" {
				t.Fatalf("host item %s carries a label %q/%q", it.Kind, it.LabelNS, it.LabelKey)
			}
		}
	}
	if seen != 1 {
		t.Fatalf("plugin items in the view = %d, want 1", seen)
	}
}
