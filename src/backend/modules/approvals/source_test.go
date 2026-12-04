// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
)

// reply writes v as the body, and a 500 when it cannot be encoded so the test sees the failure.
func reply(w http.ResponseWriter, v any) {
	if err := json.NewEncoder(w).Encode(v); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
	}
}

// fakePlugin answers an approval-source's two routes and records what it was told.
type fakePlugin struct {
	mu       sync.Mutex
	items    []SourceItem
	decided  []map[string]string
	deciders []string
	refuse   int
}

func (p *fakePlugin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if p.refuse != 0 {
		w.WriteHeader(p.refuse)
		reply(w, map[string]any{"success": false, "code": "ERR_FORBIDDEN"})
		return
	}
	switch r.URL.Path {
	case "/api/demo/approvals/pending":
		reply(w, map[string]any{"success": true, "data": map[string]any{"items": p.items}})
	case "/api/demo/approvals/decided":
		body, err := io.ReadAll(r.Body)
		var got map[string]string
		if err == nil {
			err = json.Unmarshal(body, &got)
		}
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		p.decided = append(p.decided, got)
		if u, ok := r.Context().Value(auth.UserContextKey).(*auth.User); ok {
			p.deciders = append(p.deciders, u.ID)
		}
		reply(w, map[string]any{"success": true, "data": map[string]any{}})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func demoDecl() []plugincaps.Capability {
	return []plugincaps.Capability{{
		Plugin: "addon-demo", Kind: plugincaps.KindApprovalSource, SubjectType: "vm_balance",
		Routes: map[string]string{"pending": "/api/demo/approvals/pending", "decided": "/api/demo/approvals/decided"},
	}}
}

func sourceFixture(t *testing.T, plugin *fakePlugin) (*fixture, *Sources) {
	t.Helper()
	f := newFixture(t, allowAll{allowed: map[string]bool{}})
	return f, NewSources(f.svc, plugin, demoDecl, slog.Default())
}

func reader() *auth.User { return &auth.User{ID: "reader", Username: "reader"} }

func TestPullQueuesAPluginProposalOnceAndKeepsItsRequester(t *testing.T) {
	plugin := &fakePlugin{items: []SourceItem{{
		Key: "p1", Title: "group a", Summary: json.RawMessage(`{"moves":2,"token":"s3cret"}`),
		RequesterID: "u-apply", RequesterName: "alice", RequiredApprovers: 2,
	}}}
	f, sources := sourceFixture(t, plugin)
	ctx := context.Background()

	created := sources.Pull(ctx, reader())
	if len(created) != 1 {
		t.Fatalf("created = %d, want 1", len(created))
	}
	req := created[0]
	if req.SourcePlugin != "addon-demo" || req.SourceSubject != "vm_balance" || req.Category != "plugin.vm_balance" ||
		req.RequesterID != "u-apply" || req.RequiredApprovers != 2 || req.Status != StatusPending {
		t.Fatalf("request = %+v", req)
	}
	if req.BodyRedacted != `{"moves":2,"token":"[redacted]"}` {
		t.Fatalf("the summary must be redacted like a held body, got %s", req.BodyRedacted)
	}

	sources.pulled = sources.pulled.Add(-2 * sourcePullEvery)
	if again := sources.Pull(ctx, reader()); len(again) != 0 {
		t.Fatalf("the same key queued twice: %d", len(again))
	}
	var n int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM approval_requests`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("rows = %d, %v", n, err)
	}
}

func TestPullIsThrottledAndSkipsAPluginThatRefusesTheReader(t *testing.T) {
	plugin := &fakePlugin{items: []SourceItem{{Key: "p1", Title: "g"}}, refuse: http.StatusForbidden}
	_, sources := sourceFixture(t, plugin)
	if got := sources.Pull(context.Background(), reader()); len(got) != 0 {
		t.Fatalf("a refused reader must queue nothing: %d", len(got))
	}
	plugin.refuse = 0
	if got := sources.Pull(context.Background(), reader()); len(got) != 0 {
		t.Fatalf("a second pull inside the interval must not call the plugin: %d", len(got))
	}
}

func TestDecidedVerdictsReachThePluginOnceAndApprovalBecomesExecuted(t *testing.T) {
	plugin := &fakePlugin{items: []SourceItem{{Key: "p1", Title: "a"}, {Key: "p2", Title: "b"}, {Key: "p3", Title: "c"}}}
	f, sources := sourceFixture(t, plugin)
	ctx := context.Background()
	made := sources.Pull(ctx, reader())
	if len(made) != 3 {
		t.Fatalf("created = %d", len(made))
	}
	noCheck := func(context.Context, string, string) (bool, error) { return true, nil }
	if _, err := f.svc.Decide(ctx, made[0].ID, "approver", "approver", DecideInput{Approve: true}, noCheck); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Decide(ctx, made[1].ID, "approver", "approver", DecideInput{Approve: false}, noCheck); err != nil {
		t.Fatal(err)
	}

	sources.Deliver(ctx, &auth.User{ID: "approver", Username: "approver"})
	sources.Deliver(ctx, &auth.User{ID: "approver", Username: "approver"})

	if len(plugin.decided) != 2 {
		t.Fatalf("verdicts delivered = %v, want exactly the two decided ones, once each", plugin.decided)
	}
	if len(plugin.deciders) != 2 || plugin.deciders[0] != "approver" || plugin.deciders[1] != "approver" {
		t.Fatalf("a verdict must be delivered as the approver who holds approvals.decide, got %v", plugin.deciders)
	}
	byKey := map[string]string{}
	for _, d := range plugin.decided {
		byKey[d["key"]] = d["decision"]
	}
	if byKey["p1"] != StatusApproved || byKey["p2"] != StatusDenied {
		t.Fatalf("decisions = %v", byKey)
	}
	got, err := f.svc.Get(ctx, made[0].ID)
	if err != nil || got.Status != StatusExecuted || got.ExecutedAt == nil {
		t.Fatalf("a delivered approval must read as executed: %+v, %v", got, err)
	}
	pending, err := f.svc.Get(ctx, made[2].ID)
	if err != nil || pending.Status != StatusPending {
		t.Fatalf("an undecided proposal stays pending: %+v, %v", pending, err)
	}
}

func TestAVerdictTheCallerMayNotDeliverStaysOwedWithoutSpendingAttempts(t *testing.T) {
	plugin := &fakePlugin{items: []SourceItem{{Key: "p1", Title: "a"}}}
	f, sources := sourceFixture(t, plugin)
	ctx := context.Background()
	made := sources.Pull(ctx, reader())
	noCheck := func(context.Context, string, string) (bool, error) { return true, nil }
	if _, err := f.svc.Decide(ctx, made[0].ID, "approver", "approver", DecideInput{Approve: true}, noCheck); err != nil {
		t.Fatal(err)
	}
	plugin.refuse = http.StatusForbidden
	for i := 0; i < sourceMaxAttempts+2; i++ {
		sources.Deliver(ctx, reader())
	}
	plugin.refuse = 0
	sources.Deliver(ctx, &auth.User{ID: "approver", Username: "approver"})
	if len(plugin.decided) != 1 {
		t.Fatalf("a refusal for lack of permission must not use up the verdict's attempts: %v", plugin.decided)
	}
}

func TestAPluginProposalIsNeverReplayedAsARequest(t *testing.T) {
	plugin := &fakePlugin{items: []SourceItem{{Key: "p1", Title: "a", RequesterID: "u-apply"}}}
	f, sources := sourceFixture(t, plugin)
	ctx := context.Background()
	made := sources.Pull(ctx, reader())
	noCheck := func(context.Context, string, string) (bool, error) { return true, nil }
	if _, err := f.svc.Decide(ctx, made[0].ID, "approver", "approver", DecideInput{Approve: true}, noCheck); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.svc.Claim(ctx, made[0].ID, "u-apply"); !errors.Is(err, ErrPluginSourced) {
		t.Fatalf("claiming a plugin proposal = %v, want ErrPluginSourced", err)
	}
	if _, err := f.svc.Decide(ctx, made[0].ID, "u-apply", "alice", DecideInput{Approve: true}, noCheck); err == nil {
		t.Fatal("the user who asked for the proposal must not be able to decide it")
	}
}

func TestHoldSourceRefusesAnUnkeyedOrOversizedProposal(t *testing.T) {
	f, _ := sourceFixture(t, &fakePlugin{})
	ctx := context.Background()
	if _, _, err := f.svc.HoldSource(ctx, "addon-demo", "vm_balance", SourceItem{Title: "no key"}); err == nil {
		t.Fatal("a proposal with no key must be refused")
	}
	big := json.RawMessage(`"` + string(make([]byte, sourceSummaryMax+1)) + `"`)
	if _, _, err := f.svc.HoldSource(ctx, "addon-demo", "vm_balance", SourceItem{Key: "k", Summary: big}); err == nil {
		t.Fatal("an oversized summary must be refused")
	}
}
