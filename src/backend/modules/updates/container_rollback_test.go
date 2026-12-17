// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
)

type fakeAudit struct {
	mu      sync.Mutex
	entries []audit.Entry
}

func (a *fakeAudit) RecordContext(_ context.Context, _, _ string, e audit.Entry) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.entries = append(a.entries, e)
	return nil
}

func (a *fakeAudit) actions() []audit.Entry {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]audit.Entry(nil), a.entries...)
}

var unhealthy = &RolledBackError{Outcome: "unhealthy", Detail: "the healthcheck reports unhealthy: 502 from /health", Restored: true}

func TestPolicyRollbackDefaultsForNewAndExistingPolicies(t *testing.T) {
	_, _, p, h := newRunnerFixture(t, PolicyGates{}, nil)
	if !p.RollbackOnUnhealthy || p.HealthTimeoutSeconds != DefaultHealthTimeoutSeconds || p.SettleSeconds != DefaultSettleSeconds {
		t.Fatalf("a new policy must roll back by default with 120/30, got %+v", p)
	}
	if DefaultHealthTimeoutSeconds != 120 || DefaultSettleSeconds != 30 {
		t.Fatalf("defaults moved: %d/%d", DefaultHealthTimeoutSeconds, DefaultSettleSeconds)
	}
	// A policy stored before the columns existed reads the column defaults.
	if _, err := h.app.DB.Exec(`INSERT INTO update_policies (id, name) VALUES ('legacy1', 'old')`); err != nil {
		t.Fatal(err)
	}
	got, err := h.service.ByID(context.Background(), "legacy1")
	if err != nil || got == nil {
		t.Fatalf("reading the legacy policy: %v", err)
	}
	if !got.RollbackOnUnhealthy || got.HealthTimeoutSeconds != 120 || got.SettleSeconds != 30 {
		t.Fatalf("an existing policy must roll back by default too, got %+v", got)
	}
}

func TestRunnerPassesTheHealthGateWhenRollbackIsOn(t *testing.T) {
	r, targets, p, _ := newRunnerFixture(t, PolicyGates{}, nil)
	p.HealthTimeoutSeconds, p.SettleSeconds = 90, 15
	if _, err := r.RunPolicy(context.Background(), p, "schedule"); err != nil {
		t.Fatal(err)
	}
	opts := targets.appliedOptions()
	if len(opts) != 1 || !opts[0].Recreate || opts[0].Health == nil ||
		opts[0].Health.Timeout != 90*time.Second || opts[0].Health.Settle != 15*time.Second {
		t.Fatalf("want a recreate gated at 90s/15s, got %+v", opts)
	}
}

func TestRunnerSendsNoGateWhenRollbackIsOff(t *testing.T) {
	r, targets, p, _ := newRunnerFixture(t, PolicyGates{}, nil)
	p.RollbackOnUnhealthy = false
	if _, err := r.RunPolicy(context.Background(), p, "schedule"); err != nil {
		t.Fatal(err)
	}
	if opts := targets.appliedOptions(); len(opts) != 1 || opts[0].Health != nil || !opts[0].Recreate {
		t.Fatalf("rollback off must recreate without a gate, got %+v", opts)
	}
	if rows := historyOf(t, r, p.ID); rows[0].Status != "success" {
		t.Fatalf("an ungated update is recorded as applied, got %+v", rows[0])
	}
}

func TestRunnerRecordsAndAuditsARollback(t *testing.T) {
	r, targets, p, _ := newRunnerFixture(t, PolicyGates{}, nil)
	rec := &fakeAudit{}
	r.audit = rec
	targets.applyErr = unhealthy
	res, err := r.RunPolicy(context.Background(), p, "schedule")
	if err != nil || res.Failed != 1 || res.Updated != 0 {
		t.Fatalf("a rolled-back update is not an update: %+v %v", res, err)
	}
	rows := historyOf(t, r, p.ID)
	if len(rows) != 1 || rows[0].Status != "rolled_back" || rows[0].Detail == nil ||
		rows[0].Detail.Reason != ReasonHealthFailed || rows[0].Detail.Health != "unhealthy" ||
		!strings.Contains(rows[0].Message, "502 from /health") {
		t.Fatalf("want a rolled_back / health_failed row with the health result, got %+v", rows)
	}
	entries := rec.actions()
	if len(entries) != 1 || entries[0].Action != "container_update.rolled_back" || entries[0].EntityName != "web" ||
		!strings.Contains(entries[0].Details, "nginx@sha256:new") || !strings.Contains(entries[0].Details, "nginx@sha256:old") ||
		!strings.Contains(entries[0].Details, "unhealthy") {
		t.Fatalf("want one container_update.rolled_back audit naming both images and the result, got %+v", entries)
	}
	got, err := r.svc.ByID(context.Background(), p.ID)
	if err != nil || got.LastRunStatus != "failure" {
		t.Fatalf("a run with a rollback is a failed run: %+v %v", got, err)
	}
}

func TestRunnerRecordsAFailedRestoreAsAFailure(t *testing.T) {
	r, targets, p, _ := newRunnerFixture(t, PolicyGates{}, nil)
	targets.applyErr = &RolledBackError{Outcome: "exited", Detail: "exited with code 1", Restored: false, RestoreError: "restoring original name: conflict"}
	if _, err := r.RunPolicy(context.Background(), p, "schedule"); err != nil {
		t.Fatal(err)
	}
	rows := historyOf(t, r, p.ID)
	if rows[0].Status != "failure" || rows[0].Detail.Reason != ReasonHealthFailed || !strings.Contains(rows[0].Message, "conflict") {
		t.Fatalf("a rollback that could not restore is a failure naming the restore error, got %+v", rows[0])
	}
}

func TestOverrideRollbackIsRecordedAndRefused(t *testing.T) {
	scanner := fakeScanner{base: VulnCounts{Critical: 0}, cand: VulnCounts{Critical: 2}}
	r, targets, p, h := newRunnerFixture(t, PolicyGates{ScanGate: ScanGateNoNewCritical}, scanner)
	if _, err := r.RunPolicy(context.Background(), p, "schedule"); err != nil {
		t.Fatal(err)
	}
	held := historyOf(t, r, p.ID)[0]
	targets.applyErr = unhealthy

	rr := chi.NewRouteContext()
	rr.URLParams.Add("id", p.ID)
	rr.URLParams.Add("historyId", held.ID)
	req := channelsReq(http.MethodPost, "", true)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rr))
	w := httptest.NewRecorder()
	h.HandleApplyOverride(w, req)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), string(ErrUpdateRolledBack)) {
		t.Fatalf("a rolled-back override must answer 409 %s, got %d %s", ErrUpdateRolledBack, w.Code, w.Body.String())
	}
	if opts := targets.appliedOptions(); len(opts) != 1 || opts[0].Health == nil {
		t.Fatalf("the override is health-gated too, got %+v", opts)
	}
	rows := historyOf(t, r, p.ID)
	if rows[0].Status != "rolled_back" || rows[0].Detail.Reason != ReasonHealthFailed || rows[0].Detail.Actor != "op" {
		t.Fatalf("the override's rollback must be recorded with its operator, got %+v", rows[0])
	}
}

// TestRunnerDoesNotRetryARolledBackDigest: the digest that just failed its health wait is held
// on every later run, an operator can still apply it, and a newer digest goes ahead by itself.
func TestRunnerDoesNotRetryARolledBackDigest(t *testing.T) {
	r, targets, p, _ := newRunnerFixture(t, PolicyGates{}, nil)
	targets.applyErr = unhealthy
	if _, err := r.RunPolicy(context.Background(), p, "schedule"); err != nil {
		t.Fatal(err)
	}
	for run := 2; run <= 3; run++ {
		res, err := r.RunPolicy(context.Background(), p, "schedule")
		if err != nil || res.Skipped != 1 || len(targets.appliedIDs()) != 1 {
			t.Fatalf("run %d must hold the rolled-back digest without applying it: %+v %v applied=%v", run, res, err, targets.appliedIDs())
		}
	}
	rows := historyOf(t, r, p.ID)
	if len(rows) != 3 || rows[0].Status != "skipped" || rows[0].Detail.Reason != ReasonRolledBackPreviously ||
		rows[0].NewImage != "nginx@sha256:new" || rows[2].Status != "rolled_back" {
		t.Fatalf("want rolled_back then two rolled_back_previously skips, got %+v", rows)
	}

	// Apply anyway on the held row still reaches the container.
	targets.applyErr = nil
	if _, err := r.ApplyOverride(context.Background(), p, rows[0].ID, "op"); err != nil {
		t.Fatalf("an operator may apply a rolled-back digest anyway: %v", err)
	}
	if n := len(targets.appliedIDs()); n != 2 {
		t.Fatalf("the override must apply, applied %d", n)
	}

	// A newer digest is a new candidate.
	targets.cand.RemoteDigest = "sha256:newer"
	targets.applyErr = nil
	res, err := r.RunPolicy(context.Background(), p, "schedule")
	if err != nil || res.Updated != 1 || len(targets.appliedIDs()) != 3 {
		t.Fatalf("a newer digest must be applied: %+v %v", res, err)
	}
}

// TestRollbackOffReleasesTheHold: the hold belongs to the rollback setting. With it off a
// rolled-back digest is applied; turned back on, the history counts again, so a digest whose
// newest outcome is still a rollback is held and one applied meanwhile is not.
func TestRollbackOffReleasesTheHold(t *testing.T) {
	r, targets, p, _ := newRunnerFixture(t, PolicyGates{}, nil)
	targets.applyErr = unhealthy
	if _, err := r.RunPolicy(context.Background(), p, "schedule"); err != nil {
		t.Fatal(err)
	}

	off := p
	off.RollbackOnUnhealthy = false
	targets.applyErr = nil
	res, err := r.RunPolicy(context.Background(), off, "schedule")
	if err != nil || res.Updated != 1 || len(targets.appliedIDs()) != 2 {
		t.Fatalf("rollback off must release the held digest: %+v %v applied=%v", res, err, targets.appliedIDs())
	}

	// Back on: the digest applied while off has a newer success row, so it is not held.
	if res, err := r.RunPolicy(context.Background(), p, "schedule"); err != nil || res.Skipped != 0 || len(targets.appliedIDs()) != 3 {
		t.Fatalf("a digest applied while rollback was off is not held again: %+v %v", res, err)
	}

	// A digest rolled back, then rollback off and on with no run between, is held again.
	targets.cand.RemoteDigest = "sha256:other"
	targets.applyErr = unhealthy
	if _, err := r.RunPolicy(context.Background(), p, "schedule"); err != nil {
		t.Fatal(err)
	}
	if res, err := r.RunPolicy(context.Background(), p, "schedule"); err != nil || res.Skipped != 1 || len(targets.appliedIDs()) != 4 {
		t.Fatalf("existing rollback rows count again once rollback is back on: %+v %v applied=%v", res, err, targets.appliedIDs())
	}
}

// TestOverrideSurvivesItsRequestGoingAway: a closed tab or a proxy timeout must not cancel the
// health wait, which would roll back a healthy container; the override is bounded on its own.
func TestOverrideSurvivesItsRequestGoingAway(t *testing.T) {
	scanner := fakeScanner{base: VulnCounts{Critical: 0}, cand: VulnCounts{Critical: 2}}
	r, targets, p, _ := newRunnerFixture(t, PolicyGates{ScanGate: ScanGateNoNewCritical}, scanner)
	if _, err := r.RunPolicy(context.Background(), p, "schedule"); err != nil {
		t.Fatal(err)
	}
	held := historyOf(t, r, p.ID)[0]
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.ApplyOverride(ctx, p, held.ID, "op"); err != nil {
		t.Fatalf("an override whose request is gone must still run: %v", err)
	}
	targets.mu.Lock()
	defer targets.mu.Unlock()
	if len(targets.ctxErrs) != 1 || targets.ctxErrs[0] != nil {
		t.Fatalf("Apply must not see the request's cancellation, got %v", targets.ctxErrs)
	}
	want := targetTimeout(applyOptions(p))
	if d := targets.deadlines[0]; d <= 0 || d > want {
		t.Fatalf("the override must be bounded by targetTimeout (%s), deadline in %s", want, d)
	}
}

func TestTargetTimeoutIncludesTheHealthWait(t *testing.T) {
	if got := targetTimeout(ApplyOptions{Recreate: true}); got != perTargetTimeout {
		t.Fatalf("no gate: %s", got)
	}
	p := Policy{AutoRestart: true, RollbackOnUnhealthy: true, HealthTimeoutSeconds: 300, SettleSeconds: 30}
	if got := targetTimeout(applyOptions(p)); got != perTargetTimeout+300*time.Second {
		t.Fatalf("a 300 s health wait must extend the window, got %s", got)
	}
	p.RollbackOnUnhealthy = false
	if got := targetTimeout(applyOptions(p)); got != perTargetTimeout {
		t.Fatalf("rollback off adds nothing, got %s", got)
	}
}

func TestPolicyRollbackFieldsAreValidated(t *testing.T) {
	h, database := channelsHandler(t)
	h.service = NewService(database)
	for _, body := range []string{
		`{"name":"x","healthTimeoutSeconds":5}`,
		`{"name":"x","healthTimeoutSeconds":901}`,
		`{"name":"x","settleSeconds":601}`,
		`{"name":"x","settleSeconds":-1}`,
		`{"name":"x","healthTimeoutSeconds":20,"settleSeconds":30}`,
	} {
		w := httptest.NewRecorder()
		h.HandleCreate(w, channelsReq(http.MethodPost, body, true))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s: want 400, got %d %s", body, w.Code, w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	h.HandleCreate(w, channelsReq(http.MethodPost, `{"name":"x","rollbackOnUnhealthy":false,"healthTimeoutSeconds":300,"settleSeconds":60}`, true))
	if w.Code != http.StatusCreated {
		t.Fatalf("a valid create: %d %s", w.Code, w.Body.String())
	}
	list, _, err := h.service.List(context.Background(), 1, 10)
	if err != nil || len(list) != 1 || list[0].RollbackOnUnhealthy || list[0].HealthTimeoutSeconds != 300 || list[0].SettleSeconds != 60 {
		t.Fatalf("stored values: %+v %v", list, err)
	}
	// An update that would put settle past the stored timeout is refused, not stored.
	id := list[0].ID
	rr := chi.NewRouteContext()
	rr.URLParams.Add("id", id)
	req := channelsReq(http.MethodPut, `{"healthTimeoutSeconds":30}`, true)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rr))
	w = httptest.NewRecorder()
	h.HandleUpdate(w, req)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), string(ErrUpdateInvalidSettle)) {
		t.Fatalf("settle past the timeout must be a 400, got %d %s", w.Code, w.Body.String())
	}
}
