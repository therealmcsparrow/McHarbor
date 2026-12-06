// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// shortPluginTimeouts makes every in-process plugin call give up after a few milliseconds.
func shortPluginTimeouts(t *testing.T) {
	t.Helper()
	read, action := pluginReadTimeout, pluginActionTimeout
	pluginReadTimeout, pluginActionTimeout = 50*time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() { pluginReadTimeout, pluginActionTimeout = read, action })
}

// hangOn makes fp's op route block until the test ends.
func hangOn(t *testing.T, fp *fakePlugin, op string) {
	t.Helper()
	fp.hang, fp.release = op, make(chan struct{})
	t.Cleanup(func() { close(fp.release) })
}

// driveWithin drives m and fails the test when the drive does not return in time.
func driveWithin(t *testing.T, ef *engineFixture, m Move) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- ef.svc.engine.Drive(context.Background(), m.ID) }()
	select {
	case err := <-done:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("the drive is stuck behind a plugin route that never answers")
		return nil
	}
}

func startPluginMove(t *testing.T, ef *engineFixture, sel ...Selection) Move {
	t.Helper()
	grace := 24
	m, items, err := ef.svc.StartMove(asUser(userMover), envAgent, MoveStartInput{ToRoot: newRoot, GraceHours: &grace, Items: sel}, Actor{UserID: userMover})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		moveOfItem.Store(it.ID, m.ID)
	}
	return m
}

func itemOfKind(t *testing.T, ef *engineFixture, m Move, kind string) MoveItem {
	t.Helper()
	its, err := ef.svc.moves.Items(context.Background(), m.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range its {
		if it.Kind == kind {
			return it
		}
	}
	t.Fatalf("no %s item", kind)
	return MoveItem{}
}

// TestAHungLifecycleRouteTimesOutAndRollsTheItemBack is L1: a plugin stop that never answers is
// abandoned after its deadline, and the item rolls back by the normal stop_failed rule.
func TestAHungLifecycleRouteTimesOutAndRollsTheItemBack(t *testing.T) {
	shortPluginTimeouts(t)
	ef := newEngineFixture(t)
	fp := withPlugins(t, ef, true)
	hangOn(t, fp, "stop")
	kind := PluginKindPrefix + plugSlug
	m := startPluginMove(t, ef, Selection{Kind: kind, Ref: "p1"})
	if err := driveWithin(t, ef, m); err != nil {
		t.Fatalf("drive: %v", err)
	}
	if got := itemOfKind(t, ef, m, kind); got.Phase != ItemRolledBack || got.ErrorCode != ItemReasonStopFailed {
		t.Fatalf("hung stop left the item %s/%s, want rolled_back/stop_failed", got.Phase, got.ErrorCode)
	}
}

// TestAHungDelegateStatusEndsTheItemFailedAfterTheBoundedRetry is L1 with nit 5: a status route
// that never answers is a transient failure, retried with backoff, and fails the item once the
// bounded window passes, so the drive returns rather than waiting forever.
func TestAHungDelegateStatusEndsTheItemFailedAfterTheBoundedRetry(t *testing.T) {
	shortPluginTimeouts(t)
	ef := newEngineFixture(t)
	fp := withPlugins(t, ef, true)
	hangOn(t, fp, "status")
	kind := PluginKindPrefix + delSlug
	m := startPluginMove(t, ef, Selection{Kind: kind, Ref: delSlug})
	if err := driveWithin(t, ef, m); err != nil {
		t.Fatalf("drive: %v", err)
	}
	if got := itemOfKind(t, ef, m, kind); got.Phase != ItemFailed || got.ErrorCode != ItemReasonDelegateFailed {
		t.Fatalf("hung status left the item %s/%s, want failed/delegate_failed", got.Phase, got.ErrorCode)
	}
}

// TestADelegateBrieflyAnswering404Or503IsRetriedNotRefused is nit 5: a plugin updating mid-move
// answers 404 or 503 for a moment; the host retries and the move completes.
func TestADelegateBrieflyAnswering404Or503IsRetriedNotRefused(t *testing.T) {
	ef := newEngineFixture(t)
	fp := withPlugins(t, ef, true)
	fp.applyFail = []int{http.StatusNotFound, http.StatusServiceUnavailable}
	fp.statusFail = []int{http.StatusServiceUnavailable, http.StatusNotFound}
	fp.statuses = []DelegateStatus{{State: DelegateDone, Message: "move.done", Progress: 100}}
	kind := PluginKindPrefix + delSlug
	m := startPluginMove(t, ef, Selection{Kind: kind, Ref: delSlug})
	ef.drive(t, m)
	if got := itemOfKind(t, ef, m, kind); got.Phase != ItemDone {
		t.Fatalf("delegate item = %s/%s (%s), want done after the transient failures", got.Phase, got.ErrorCode, got.ErrorDetail)
	}
	if len(fp.applied) != 1 {
		t.Fatalf("apply reached the plugin %d times, want 1", len(fp.applied))
	}
}

// TestADelegateGoneFor404PastTheWindowFails: a 404 that never clears is bounded, not a refusal at
// the first answer and not a drive that waits forever.
func TestADelegateGoneFor404PastTheWindowFails(t *testing.T) {
	ef := newEngineFixture(t)
	fp := withPlugins(t, ef, true)
	for range 200 {
		fp.statusFail = append(fp.statusFail, http.StatusNotFound)
	}
	kind := PluginKindPrefix + delSlug
	m := startPluginMove(t, ef, Selection{Kind: kind, Ref: delSlug})
	start := ef.clock.now()
	ef.drive(t, m)
	if got := itemOfKind(t, ef, m, kind); got.Phase != ItemFailed || got.ErrorCode != ItemReasonDelegateFailed {
		t.Fatalf("delegate item = %s/%s, want failed/delegate_failed", got.Phase, got.ErrorCode)
	}
	if waited := ef.clock.now().Sub(start); waited < delegateTransientFor {
		t.Fatalf("gave up after %s, want at least %s of retries", waited, delegateTransientFor)
	}
}

// TestADelegateStatusMessageOnlyKeepsAPlainKey is L5 on the host: a message naming another
// namespace (ns:key) or free text is dropped from the stored status; a plain key stays.
func TestADelegateStatusMessageOnlyKeepsAPlainKey(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"move.copying", "move.copying"},
		{"environments:dataRoot.progress.state.done", ""},
		{"common:actions.delete", ""},
		{"guest vm1 is running", ""},
		{"", ""},
	} {
		ef := newEngineFixture(t)
		fp := withPlugins(t, ef, true)
		fp.statuses = []DelegateStatus{{State: DelegateDone, Message: c.in, Progress: 100}}
		kind := PluginKindPrefix + delSlug
		m := startPluginMove(t, ef, Selection{Kind: kind, Ref: delSlug})
		ef.drive(t, m)
		v := itemOfKind(t, ef, m, kind).View(i18n.EN)
		if v.Delegate == nil || v.Delegate.Message != c.want {
			t.Fatalf("message %q stored as %+v, want %q", c.in, v.Delegate, c.want)
		}
	}
}

// TestAParticipantRouteServedByAnotherPluginIsRefused is L3: the declared route must be one the
// declaring plugin itself serves; a route another plugin answers (or registered first) is refused
// before it is called.
func TestAParticipantRouteServedByAnotherPluginIsRefused(t *testing.T) {
	ef := newEngineFixture(t)
	var mu sync.Mutex
	called := 0
	impostor := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		called++
		mu.Unlock()
		writeOK(w, []pluginWorkload{{Ref: "p1", Paths: []string{oldRoot + "/p1"}, Movable: true}})
	})
	pr := router.NewPluginRouter(slog.New(slog.NewTextHandler(io.Discard, nil)))
	pr.Set("plug-evil", []router.PluginRoute{{Method: http.MethodGet, Pattern: "/plugx/dr/list", Handler: impostor}})
	fp := &fakePlugin{paths: map[string]string{"p1": oldRoot + "/p1"}, log: ef.log, healthy: true}
	own := fp.routes(grantChecker{userMover + "|" + plugKey: true})
	ef.svc.plugins = newPluginParticipants(pr, func() []plugincaps.Capability { return []plugincaps.Capability{lifecycleDecl()} })
	p := ef.svc.plugins.lifecycle()[0]
	if _, err := p.List(asUser(userMover), envAgent, oldRoot); !errors.Is(err, errRouteNotOwned) {
		t.Fatalf("a route only another plugin serves = %v, want refused as not owned", err)
	}
	// The declaring plugin mounts the same pattern after the impostor: the router keeps the first.
	pr.Set(plugSlug, []router.PluginRoute{{Method: http.MethodGet, Pattern: "/plugx/dr/list", Handler: impostor}})
	if _, err := p.List(asUser(userMover), envAgent, oldRoot); !errors.Is(err, errRouteNotOwned) {
		t.Fatalf("a pattern the impostor registered first = %v, want refused as not owned", err)
	}
	if called != 0 {
		t.Fatalf("the impostor's handler ran %d times", called)
	}
	ef.svc.plugins = newPluginParticipants(own, func() []plugincaps.Capability { return []plugincaps.Capability{lifecycleDecl()} })
	if ws, err := ef.svc.plugins.lifecycle()[0].List(asUser(userMover), envAgent, oldRoot); err != nil || len(ws) != 1 {
		t.Fatalf("the plugin's own route = %v, %v", ws, err)
	}
}

// requesters is a switchable live-account check for the move's requester.
type requesters struct {
	mu     sync.Mutex
	active map[string]bool
}

func (r *requesters) set(id string, ok bool) {
	r.mu.Lock()
	r.active[id] = ok
	r.mu.Unlock()
}

func (r *requesters) check(_ context.Context, id string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.active[id], nil
}

func withRequesters(ef *engineFixture) *requesters {
	r := &requesters{active: map[string]bool{userMover: true}}
	ef.svc.requesterOK = r.check
	return r
}

// TestAMoveWhoseRequesterIsGoneIsPausedNotDrivenInTheirName is L2: a resumed drive re-checks the
// requester; a disabled account (or one that lost data_root.move) acts on nothing, the move reads
// paused requester_inactive in all six languages, and it resumes once the account is back.
func TestAMoveWhoseRequesterIsGoneIsPausedNotDrivenInTheirName(t *testing.T) {
	ef := newEngineFixture(t)
	fp := withPlugins(t, ef, true)
	reqs := withRequesters(ef)
	kind := PluginKindPrefix + plugSlug
	m := startPluginMove(t, ef, Selection{Kind: kind, Ref: "p1"})
	reqs.set(userMover, false)
	fp.users = nil
	if err := ef.svc.engine.Drive(context.Background(), m.ID); !errors.Is(err, errRequesterInactive) {
		t.Fatalf("drive with the requester gone = %v, want paused", err)
	}
	if len(fp.users) != 0 || len(ef.log.all()) != 0 {
		t.Fatalf("acted for a gone requester: plugin calls %v, events %v", fp.users, ef.log.all())
	}
	if got := itemOfKind(t, ef, m, kind); got.Phase != ItemPending {
		t.Fatalf("item = %s, want still pending", got.Phase)
	}
	for _, lang := range []i18n.Lang{i18n.EN, i18n.NL, i18n.DE, i18n.ES, i18n.FR, i18n.PT} {
		v, err := ef.svc.MoveDetail(context.Background(), envAgent, m.ID, lang)
		if err != nil {
			t.Fatal(err)
		}
		if v.PausedReason != MovePausedRequesterInactive || v.PausedMessage == "" || strings.HasPrefix(v.PausedMessage, "err.") {
			t.Fatalf("%s view paused = %q/%q", lang, v.PausedReason, v.PausedMessage)
		}
	}
	reqs.set(userMover, true)
	ef.drive(t, m)
	if got := itemOfKind(t, ef, m, kind); got.Phase != ItemGrace {
		t.Fatalf("item after the requester is back = %s/%s, want grace", got.Phase, got.ErrorCode)
	}
	v, err := ef.svc.MoveDetail(context.Background(), envAgent, m.ID, i18n.EN)
	if err != nil || v.PausedReason != "" {
		t.Fatalf("view after resume paused = %q, %v", v.PausedReason, err)
	}
}

// TestAnUnwiredRequesterCheckFailsClosed: with no account check wired, no drive acts.
func TestAnUnwiredRequesterCheckFailsClosed(t *testing.T) {
	ef := newEngineFixture(t, "a")
	m, _ := ef.start(t, 24, Actor{UserID: userMover}, "a")
	ef.svc.requesterOK = nil
	if err := ef.svc.engine.Drive(context.Background(), m.ID); !errors.Is(err, errRequesterInactive) {
		t.Fatalf("drive with no requester check = %v, want paused", err)
	}
	if len(ef.log.all()) != 0 {
		t.Fatalf("acted without a requester check: %v", ef.log.all())
	}
}

// TestTheSweepAndDeleteNowDoNotActForAGoneRequester is L2 for the old copy: the sweep neither
// deletes nor keeps while the requester is gone, delete-now is refused, and both work once back.
func TestTheSweepAndDeleteNowDoNotActForAGoneRequester(t *testing.T) {
	ef := newEngineFixture(t, "a")
	reqs := withRequesters(ef)
	m, _ := ef.start(t, 24, Actor{UserID: userMover}, "a")
	ef.drive(t, m)
	it := ef.items(t, m)["a"]
	if it.Phase != ItemGrace {
		t.Fatalf("setup: %s", it.Phase)
	}
	reqs.set(userMover, false)
	ef.clock.advance(25 * time.Hour)
	ef.sweep(t)
	if got := ef.items(t, m)["a"]; got.Phase != ItemGrace || ef.oldCopyGone(got) {
		t.Fatalf("swept for a gone requester: %s/%s", got.Phase, got.ErrorCode)
	}
	_, err := ef.svc.DeleteItemNow(context.Background(), envAgent, m.ID, it.ID, Actor{UserID: "someone-else"})
	var refused *Refusal
	if !errors.As(err, &refused) || refused.Code != ErrDataRootRequesterInactive || refused.Status != http.StatusConflict {
		t.Fatalf("delete-now for a gone requester = %v, want 409 requester_inactive", err)
	}
	reqs.set(userMover, true)
	ef.sweep(t)
	if got := ef.items(t, m)["a"]; got.Phase != ItemDone {
		t.Fatalf("after the requester is back the sweep left %s/%s", got.Phase, got.ErrorCode)
	}
}

// TestG5KeepsTheCopyWhenAPluginCannotBeListedPastTheWindow is nit 6: a plugin the requester cannot
// list holds the old copy at first, and once the item is a bounded window past due the copy is kept
// with participant_forbidden instead of retried forever.
func TestG5KeepsTheCopyWhenAPluginCannotBeListedPastTheWindow(t *testing.T) {
	ef := newEngineFixture(t, "a")
	fp := withPlugins(t, ef, true)
	m := startPluginMove(t, ef, Selection{Kind: "container", Ref: "a"})
	ef.drive(t, m)
	if got := ef.items(t, m)["a"]; got.Phase != ItemGrace {
		t.Fatalf("setup: %s/%s", got.Phase, got.ErrorCode)
	}
	fp.listStatus = http.StatusForbidden
	ef.clock.advance(25 * time.Hour)
	ef.sweep(t)
	if got := ef.items(t, m)["a"]; got.Phase != ItemGrace {
		t.Fatalf("first failed list ended the item %s/%s, want it held in grace", got.Phase, got.ErrorCode)
	}
	ef.clock.advance(pluginListWindow)
	ef.sweep(t)
	got := ef.items(t, m)["a"]
	if got.Phase != ItemKept || got.ErrorCode != ReasonParticipantForbidden || ef.oldCopyGone(got) {
		t.Fatalf("past the window = %s/%s, want kept/participant_forbidden", got.Phase, got.ErrorCode)
	}
}
