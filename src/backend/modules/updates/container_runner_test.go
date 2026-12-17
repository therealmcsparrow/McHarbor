// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

type fakeTargets struct {
	mu      sync.Mutex
	ctrs    []TargetContainer
	cand    ImageCandidate
	tags    []string
	applied []string
	images  []string
	opts    []ApplyOptions
	// applyErr is what every Apply answers.
	applyErr error
	// ctxErrs and deadlines are what each Apply's context said when it was called.
	ctxErrs   []error
	deadlines []time.Duration
}

func (f *fakeTargets) Environments(context.Context) ([]TargetEnvironment, error) {
	return []TargetEnvironment{{ID: "env1", Name: "prod"}}, nil
}

func (f *fakeTargets) Containers(context.Context, string) ([]TargetContainer, error) {
	return f.ctrs, nil
}

func (f *fakeTargets) Candidate(context.Context, string, string) (ImageCandidate, error) {
	return f.cand, nil
}

func (f *fakeTargets) Tags(context.Context, string) ([]string, error) { return f.tags, nil }

func (f *fakeTargets) Resolve(_ context.Context, _, image string) (string, error) {
	return "sha256:" + strings.ReplaceAll(image, ":", "-"), nil
}

func (f *fakeTargets) Apply(ctx context.Context, _, containerID, image string, opts ApplyOptions) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ctxErrs = append(f.ctxErrs, ctx.Err())
	if d, ok := ctx.Deadline(); ok {
		f.deadlines = append(f.deadlines, time.Until(d))
	} else {
		f.deadlines = append(f.deadlines, 0)
	}
	f.applied = append(f.applied, containerID)
	f.images = append(f.images, image)
	f.opts = append(f.opts, opts)
	return f.applyErr
}

func (f *fakeTargets) appliedOptions() []ApplyOptions {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]ApplyOptions(nil), f.opts...)
}

func (f *fakeTargets) appliedIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.applied...)
}

type fakeScanner struct {
	base, cand VulnCounts
	err        error
}

func (s fakeScanner) Scan(context.Context, string, string) (VulnCounts, error) { return s.cand, s.err }
func (s fakeScanner) Baseline(context.Context, string, string) (VulnCounts, error) {
	return s.base, s.err
}

func newRunnerFixture(t *testing.T, gates PolicyGates, scanner ImageScanner) (*ContainerRunner, *fakeTargets, Policy, *Handler) {
	t.Helper()
	h, database := channelsHandler(t)
	h.service = NewService(database)
	targets := &fakeTargets{
		ctrs: []TargetContainer{{ID: "c1", Name: "web", Image: "nginx:1.27"}},
		cand: ImageCandidate{CurrentDigest: "sha256:old", RemoteDigest: "sha256:new", UpdateAvailable: true},
	}
	runner := NewContainerRunner(database, targets, scanner, nil, nil)
	h.runner = runner
	p, err := h.service.Create(context.Background(), CreatePolicyInput{
		Name: "nightly", AutoRestart: true, MinImageAgeHours: gates.MinImageAgeHours, ScanGate: gates.ScanGate,
	})
	if err != nil {
		t.Fatal(err)
	}
	return runner, targets, *p, h
}

func historyOf(t *testing.T, r *ContainerRunner, policyID string) []UpdateHistory {
	t.Helper()
	items, _, err := r.svc.History(context.Background(), policyID, 1, 100)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func TestRunnerCooldownHoldsThenApplies(t *testing.T) {
	r, targets, p, _ := newRunnerFixture(t, PolicyGates{MinImageAgeHours: 24}, nil)
	start := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	r.now = func() time.Time { return start }

	res, err := r.RunPolicy(context.Background(), p, "schedule")
	if err != nil || res.Skipped != 1 || len(targets.appliedIDs()) != 0 {
		t.Fatalf("first sight must be held: %+v %v applied=%v", res, err, targets.appliedIDs())
	}
	rows := historyOf(t, r, p.ID)
	if len(rows) != 1 || rows[0].Detail == nil || rows[0].Detail.Reason != ReasonCooldown || rows[0].NewImage != "nginx@sha256:new" {
		t.Fatalf("want one cooldown row for the candidate digest, got %+v", rows)
	}

	r.now = func() time.Time { return start.Add(23 * time.Hour) }
	if res, err := r.RunPolicy(context.Background(), p, "schedule"); err != nil || res.Skipped != 1 {
		t.Fatalf("still inside the cooldown after 23h: %+v %v", res, err)
	}
	r.now = func() time.Time { return start.Add(25 * time.Hour) }
	res, err = r.RunPolicy(context.Background(), p, "schedule")
	if err != nil || res.Updated != 1 || len(targets.appliedIDs()) != 1 {
		t.Fatalf("cooldown counted from the first sighting must have ended: %+v %v", res, err)
	}
	got, err := r.svc.ByID(context.Background(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.LastRunStatus != "success" || got.LastRunAt == "" {
		t.Fatalf("run not recorded on the policy: %+v", got)
	}
}

func TestRunnerScanGateRefusesThenOverrideApplies(t *testing.T) {
	scanner := fakeScanner{base: VulnCounts{Critical: 0}, cand: VulnCounts{Critical: 2}}
	r, targets, p, h := newRunnerFixture(t, PolicyGates{ScanGate: ScanGateNoNewCritical}, scanner)

	res, err := r.RunPolicy(context.Background(), p, "schedule")
	if err != nil || res.Skipped != 1 || len(targets.appliedIDs()) != 0 {
		t.Fatalf("a new critical must be refused: %+v %v", res, err)
	}
	rows := historyOf(t, r, p.ID)
	if len(rows) != 1 || rows[0].Detail.Reason != ReasonScanGate || rows[0].Detail.Candidate.Critical != 2 {
		t.Fatalf("want a scan_gate row with the counts, got %+v", rows)
	}

	rr := chi.NewRouteContext()
	rr.URLParams.Add("id", p.ID)
	rr.URLParams.Add("historyId", rows[0].ID)
	req := channelsReq(http.MethodPost, "", true)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rr))
	w := httptest.NewRecorder()
	h.HandleApplyOverride(w, req)
	if w.Code != http.StatusOK || len(targets.appliedIDs()) != 1 {
		t.Fatalf("override must apply: %d %s", w.Code, w.Body.String())
	}
	rows = historyOf(t, r, p.ID)
	if rows[0].Detail.Reason != ReasonOverride || rows[0].Detail.Actor != "op" {
		t.Fatalf("override row must name the operator, got %+v", rows[0].Detail)
	}

	// An applied row is not a held-back one, so it cannot be overridden again.
	rr.URLParams = chi.RouteParams{}
	rr.URLParams.Add("id", p.ID)
	rr.URLParams.Add("historyId", rows[0].ID)
	w = httptest.NewRecorder()
	h.HandleApplyOverride(w, req)
	if w.Code != http.StatusConflict {
		t.Fatalf("override of a success row must conflict, got %d", w.Code)
	}
}

func TestRunnerScanFailureFailsClosed(t *testing.T) {
	r, targets, p, _ := newRunnerFixture(t, PolicyGates{ScanGate: ScanGateNoNewHigh}, fakeScanner{err: errors.New("trivy down")})
	if res, err := r.RunPolicy(context.Background(), p, "schedule"); err != nil || res.Skipped != 1 || len(targets.appliedIDs()) != 0 {
		t.Fatalf("a failed scan must hold the update back: %+v", res)
	}
	if rows := historyOf(t, r, p.ID); rows[0].Detail.Reason != ReasonScanFailed || !strings.Contains(rows[0].Message, "trivy down") {
		t.Fatalf("want scan_failed with the cause, got %+v", rows[0])
	}
}

func TestRunnerNeverTouchesProtectedOrPinned(t *testing.T) {
	r, targets, p, _ := newRunnerFixture(t, PolicyGates{}, nil)
	targets.ctrs = []TargetContainer{
		{ID: "self", Name: "mcharbor", Image: "mcharbor:latest", Protected: true},
		{ID: "pinned", Name: "db", Image: "postgres@sha256:abc"},
		{ID: "byid", Name: "tmp", Image: "sha256:0123456789ab"},
	}
	if res, err := r.RunPolicy(context.Background(), p, "schedule"); err != nil || res.Updated+res.Skipped+res.Failed != 0 || len(targets.appliedIDs()) != 0 {
		t.Fatalf("protected, digest-pinned and ID-referenced containers must be left alone: %+v %v", res, targets.appliedIDs())
	}
}

func TestRunnerRespectsContainerMatch(t *testing.T) {
	r, targets, p, _ := newRunnerFixture(t, PolicyGates{}, nil)
	targets.ctrs = append(targets.ctrs, TargetContainer{ID: "c2", Name: "api", Image: "app:1"})
	p.ContainerMatch = "api"
	if _, err := r.RunPolicy(context.Background(), p, "schedule"); err != nil {
		t.Fatal(err)
	}
	if got := targets.appliedIDs(); len(got) != 1 || got[0] != "c2" {
		t.Fatalf("only the matched container may change, applied %v", got)
	}
}

func TestRunnerSwitchDefaultsOffAndTickHonoursIt(t *testing.T) {
	r, targets, p, _ := newRunnerFixture(t, PolicyGates{}, nil)
	now := time.Date(2026, 12, 2, 3, 0, 0, 0, time.UTC) // matches the default 0 3 * * *
	if p.Schedule != defaultPolicySchedule {
		t.Fatalf("policy schedule %q", p.Schedule)
	}
	r.tick(context.Background(), now)
	r.Wait()
	if len(targets.appliedIDs()) != 0 {
		t.Fatal("the runner must do nothing until its switch is turned on")
	}
	if err := setRunnerEnabled(context.Background(), r.db, true); err != nil {
		t.Fatal(err)
	}
	r.tick(context.Background(), now)
	r.tick(context.Background(), now)
	r.Wait()
	if got := targets.appliedIDs(); len(got) != 1 {
		t.Fatalf("one scheduled run in the matching minute, applied %v", got)
	}
}

func TestCreateRejectsBadGates(t *testing.T) {
	h, database := channelsHandler(t)
	h.service = NewService(database)
	for _, body := range []string{
		`{"name":"x","scanGate":"maybe"}`,
		`{"name":"x","minImageAgeHours":-3}`,
		`{"name":"x","schedule":"every night"}`,
		`{"name":"x","strategy":"newest"}`,
	} {
		w := httptest.NewRecorder()
		h.HandleCreate(w, channelsReq(http.MethodPost, body, true))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s: want 400, got %d %s", body, w.Code, w.Body.String())
		}
	}
}

func TestRunnerSemverMovesWithinTheMajorVersion(t *testing.T) {
	r, targets, p, _ := newRunnerFixture(t, PolicyGates{}, nil)
	targets.ctrs = []TargetContainer{{ID: "c1", Name: "web", Image: "nginx:1.26-alpine"}}
	targets.cand = ImageCandidate{CurrentDigest: "sha256:old"}
	targets.tags = []string{"1.26-alpine", "1.27-alpine", "1.28-alpine", "2.0-alpine", "1.29", "1.30-bookworm", "latest"}
	p.Strategy = StrategySemver
	if _, err := r.RunPolicy(context.Background(), p, "schedule"); err != nil {
		t.Fatal(err)
	}
	if len(targets.images) != 1 || targets.images[0] != "nginx:1.28-alpine" {
		t.Fatalf("semver must move to the newest same-shape tag of major 1, applied %v", targets.images)
	}
	rows := historyOf(t, r, p.ID)
	if rows[0].Detail.Image != "nginx:1.28-alpine" || rows[0].NewImage != "nginx@sha256:nginx-1.28-alpine" {
		t.Fatalf("history must name the new tag and its digest, got %+v / %s", rows[0].Detail, rows[0].NewImage)
	}

	// The digest strategy never changes the tag, even when a newer one exists.
	targets.images = nil
	p.Strategy = StrategyDigest
	if _, err := r.RunPolicy(context.Background(), p, "schedule"); err != nil {
		t.Fatal(err)
	}
	if len(targets.images) != 0 {
		t.Fatalf("digest strategy with no new build must do nothing, applied %v", targets.images)
	}
}

func TestLegacyGateRowsMoveIntoColumns(t *testing.T) {
	_, _, p, h := newRunnerFixture(t, PolicyGates{}, nil)
	if err := upsertCategorySetting(context.Background(), h.app.DB, containerUpdateGatePrefix+p.ID,
		`{"minImageAgeHours":12,"scanGate":"no_new_high"}`); err != nil {
		t.Fatal(err)
	}
	moved, err := migrateLegacyGates(context.Background(), h.app.DB)
	if err != nil || moved != 1 {
		t.Fatalf("moved %d, %v", moved, err)
	}
	got, err := h.service.ByID(context.Background(), p.ID)
	if err != nil || got.MinImageAgeHours != 12 || got.ScanGate != ScanGateNoNewHigh {
		t.Fatalf("columns not filled: %+v %v", got, err)
	}
	if again, err := migrateLegacyGates(context.Background(), h.app.DB); err != nil || again != 0 {
		t.Fatalf("the move must be one-time, moved %d again (%v)", again, err)
	}
}
