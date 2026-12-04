// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package maintenance

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

type fakeTickets struct {
	mu            sync.Mutex
	opened, ended []string
}

func (f *fakeTickets) Open(_ context.Context, t Ticket) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = append(f.opened, t.Key)
	return nil
}

func (f *fakeTickets) Close(_ context.Context, t Ticket) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ended = append(f.ended, t.Key)
	return nil
}

type fixture struct {
	svc     *Service
	db      *sql.DB
	tickets *fakeTickets
	clock   *time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeutil.Report(database.Close(), "database") })
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO environments (id, name) VALUES ('env-1', 'prod'), ('env-2', 'lab')`); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	svc := NewService(database, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	svc.now = func() time.Time { return clock }
	tickets := &fakeTickets{}
	svc.SetTickets(tickets)
	return &fixture{svc: svc, db: database, tickets: tickets, clock: &clock}
}

func (f *fixture) state(t *testing.T, envID string) *State {
	t.Helper()
	st, err := f.svc.Get(context.Background(), envID)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func (f *fixture) advance(d time.Duration) { *f.clock = f.clock.Add(d) }

var operator = Actor{ID: "u1", Username: "op"}

func TestEnterFlagsOnlyThatEnvironment(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if f.svc.InMaintenance(ctx, "env-1") {
		t.Fatal("an environment must start outside maintenance")
	}
	if _, err := f.svc.Enter(ctx, operator, nil, "env-1", EnterRequest{Reason: "kernel update"}); err != nil {
		t.Fatal(err)
	}
	if !f.svc.InMaintenance(ctx, "env-1") || f.svc.InMaintenance(ctx, "env-2") || f.svc.InMaintenance(ctx, "") {
		t.Fatal("only env-1 is in maintenance")
	}
	if len(f.tickets.opened) != 1 {
		t.Fatalf("want one change ticket opened, got %v", f.tickets.opened)
	}
	if _, err := f.svc.Enter(ctx, operator, nil, "env-1", EnterRequest{Reason: "longer"}); err != nil || len(f.tickets.opened) != 1 {
		t.Fatalf("updating a running maintenance must not open a second ticket: %v %v", err, f.tickets.opened)
	}
	if _, err := f.svc.Exit(ctx, operator, "env-1"); err != nil {
		t.Fatal(err)
	}
	if f.svc.InMaintenance(ctx, "env-1") || len(f.tickets.ended) != 1 || f.tickets.ended[0] != f.tickets.opened[0] {
		t.Fatalf("exit must clear the flag and close the same ticket: %v", f.tickets.ended)
	}
	if _, err := f.svc.Exit(ctx, operator, "env-1"); !errors.Is(err, ErrNotActive) {
		t.Fatalf("exiting twice: %v", err)
	}
}

func TestEnterValidates(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.Enter(ctx, operator, nil, "nope", EnterRequest{}); !errors.Is(err, ErrEnvNotFound) {
		t.Fatalf("unknown environment: %v", err)
	}
	past := f.clock.Add(-time.Minute).Format(time.RFC3339)
	if _, err := f.svc.Enter(ctx, operator, nil, "env-1", EnterRequest{Until: past}); !errors.Is(err, ErrInvalidUntil) {
		t.Fatalf("past end time: %v", err)
	}
	if _, err := f.svc.Enter(ctx, operator, nil, "env-1", EnterRequest{Until: "tomorrow"}); !errors.Is(err, ErrInvalidUntil) {
		t.Fatalf("malformed end time: %v", err)
	}
	if f.svc.InMaintenance(ctx, "env-1") {
		t.Fatal("a refused request must not flag the environment")
	}
}

func TestTimedMaintenanceEndsByItself(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	until := f.clock.Add(30 * time.Minute).Format(time.RFC3339)
	if _, err := f.svc.Enter(ctx, operator, nil, "env-1", EnterRequest{Reason: "disk swap", Until: until}); err != nil {
		t.Fatal(err)
	}
	f.advance(29 * time.Minute)
	f.svc.Tick(ctx, *f.clock)
	if !f.svc.InMaintenance(ctx, "env-1") {
		t.Fatal("maintenance must hold until its end time")
	}
	f.advance(2 * time.Minute)
	f.svc.Tick(ctx, *f.clock)
	f.advance(cacheTTL + time.Second)
	if f.svc.InMaintenance(ctx, "env-1") {
		t.Fatal("maintenance must end once its end time has passed")
	}
	if len(f.tickets.ended) != 1 {
		t.Fatalf("the automatic exit must close the change ticket: %v", f.tickets.ended)
	}
}

func TestOpenEndedMaintenanceNeverExpires(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.Enter(ctx, operator, nil, "env-1", EnterRequest{}); err != nil {
		t.Fatal(err)
	}
	f.advance(90 * 24 * time.Hour)
	f.svc.Tick(ctx, *f.clock)
	if got := f.state(t, "env-1"); got == nil {
		t.Fatal("maintenance without an end time must stay until turned off")
	}
}

func TestScheduledWindowOpensOncePerMinuteAndCloses(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.CreateWindow(ctx, operator, "env-1", WindowRequest{Name: "weekly", Cron: "5 10 * * *", DurationMinutes: 45, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateWindow(ctx, operator, "env-2", WindowRequest{Name: "off", Cron: "5 10 * * *", DurationMinutes: 45, Enabled: false}); err != nil {
		t.Fatal(err)
	}
	f.advance(5 * time.Minute) // 10:05
	f.svc.Tick(ctx, *f.clock)
	st := f.state(t, "env-1")
	if st == nil || st.Source != SourceSchedule || st.WindowID == "" {
		t.Fatalf("the window must open maintenance on env-1: %+v", st)
	}
	if want := f.clock.Add(45 * time.Minute).Format(time.RFC3339); st.Until != want {
		t.Fatalf("the window ends %s after it opened: want %s got %s", "45m", want, st.Until)
	}
	if other := f.state(t, "env-2"); other != nil {
		t.Fatal("a disabled window must not open")
	}
	if _, err := f.svc.Exit(ctx, operator, "env-1"); err != nil {
		t.Fatal(err)
	}
	f.svc.Tick(ctx, f.clock.Add(20*time.Second))
	if again := f.state(t, "env-1"); again != nil {
		t.Fatal("a window must not fire twice in the same minute")
	}
	f.advance(50 * time.Minute)
	f.svc.Tick(ctx, *f.clock)
	if again := f.state(t, "env-1"); again != nil {
		t.Fatal("the window must not open outside its cron minute")
	}
}

func TestWindowValidation(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.CreateWindow(ctx, operator, "env-1", WindowRequest{Cron: "not cron", DurationMinutes: 10}); !errors.Is(err, ErrInvalidCron) {
		t.Fatalf("bad cron: %v", err)
	}
	if _, err := f.svc.CreateWindow(ctx, operator, "env-1", WindowRequest{Cron: "0 3 * * *", DurationMinutes: 0}); !errors.Is(err, ErrInvalidLength) {
		t.Fatalf("zero length: %v", err)
	}
	w, err := f.svc.CreateWindow(ctx, operator, "env-1", WindowRequest{Cron: "0 3 * * *", DurationMinutes: 30, Enabled: true})
	if err != nil || w.NextRunAt == "" {
		t.Fatalf("a valid window reports its next run: %+v %v", w, err)
	}
	if err := f.svc.DeleteWindow(ctx, "env-2", w.ID); !errors.Is(err, ErrWindowNotFound) {
		t.Fatalf("deleting through another environment: %v", err)
	}
	if err := f.svc.DeleteWindow(ctx, "env-1", w.ID); err != nil {
		t.Fatal(err)
	}
}

type fakePlugins struct{ body map[string]string }

func (p fakePlugins) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	out, ok := p.body[r.Method]
	if !ok {
		w.WriteHeader(http.StatusInternalServerError)
		reply(w, `{"success":false,"error":"boom"}`)
		return
	}
	reply(w, out)
}

func reply(w http.ResponseWriter, body string) {
	if _, err := io.WriteString(w, body); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
	}
}

func TestDrainAggregatesEveryPluginAndKeepsFailures(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	user := &auth.User{ID: "u1", Username: "op"}
	decls := func() []plugincaps.Capability {
		return []plugincaps.Capability{
			{Plugin: "p-ok", SubjectType: "vm", LabelKey: "k", LabelNS: "ns", Routes: map[string]string{"plan": "/api/a", "drain": "/api/a"}},
			{Plugin: "p-bad", SubjectType: "svc", LabelKey: "k", LabelNS: "ns", Routes: map[string]string{"plan": "/api/b", "drain": "/api/b"}},
		}
	}
	routes := routeSwitch{
		"/api/a": fakePlugins{body: map[string]string{
			http.MethodGet:  `{"success":true,"data":{"items":[{"id":"1","name":"vm1","movable":true,"target":"hostB"}]}}`,
			http.MethodPost: `{"success":true,"data":{"moved":[{"id":"1","name":"vm1","target":"hostB"}],"failed":[{"id":"2","name":"vm2","reason":"no shared storage"}]}}`,
		}},
		"/api/b": fakePlugins{body: map[string]string{}},
	}
	f.svc.SetDrainer(NewDrainer(routes, decls))

	plan := f.svc.Drainer().Plan(ctx, "env-1", user)
	if len(plan.Subjects) != 2 || len(plan.Subjects[0].Items) != 1 || plan.Subjects[1].Error == "" {
		t.Fatalf("one plugin failing must not hide the other's plan: %+v", plan)
	}

	st, err := f.svc.Enter(ctx, operator, user, "env-1", EnterRequest{Reason: "x", Drain: true})
	if err != nil {
		t.Fatal(err)
	}
	rep := st.DrainReport
	if rep == nil || len(rep.Subjects) != 2 {
		t.Fatalf("the drain report must be stored on the state: %+v", st)
	}
	if rep.Subjects[0].Moved[0].Target != "hostB" || rep.Subjects[0].Failed[0].Reason != "no shared storage" || rep.Subjects[1].Error == "" {
		t.Fatalf("moved, failed and plugin errors must all be recorded: %+v", rep)
	}
	if rep.Moves() != 1 || rep.Failures() != 2 {
		t.Fatalf("counts: moves=%d failures=%d", rep.Moves(), rep.Failures())
	}
	if !f.svc.InMaintenance(ctx, "env-1") {
		t.Fatal("a drain that cannot move everything still leaves the environment in maintenance")
	}
}

func TestScheduledWindowNeverDrains(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.svc.SetDrainer(NewDrainer(routeSwitch{}, func() []plugincaps.Capability {
		t.Error("a scheduled window has no operator to drain as")
		return nil
	}))
	if _, err := f.svc.CreateWindow(ctx, operator, "env-1", WindowRequest{Cron: "0 10 * * *", DurationMinutes: 5, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	f.svc.Tick(ctx, *f.clock)
}

type routeSwitch map[string]fakePlugins

func (s routeSwitch) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if p, ok := s[r.URL.Path]; ok {
		p.ServeHTTP(w, r)
		return
	}
	w.WriteHeader(http.StatusNotFound)
}

type restoreRecorder struct {
	mu    sync.Mutex
	users []string
	fail  bool
}

func (rr *restoreRecorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost && r.URL.Path == "/api/swarm/restore" {
		rr.mu.Lock()
		if u, ok := r.Context().Value(auth.UserContextKey).(*auth.User); ok {
			rr.users = append(rr.users, u.ID)
		}
		rr.mu.Unlock()
		if rr.fail {
			w.WriteHeader(http.StatusInternalServerError)
			reply(w, `{"success":false,"error":"node gone"}`)
			return
		}
		reply(w, `{"success":true,"data":{"moved":[{"id":"n1","name":"node","target":"active"}],"failed":[]}}`)
		return
	}
	reply(w, `{"success":true,"data":{"moved":[],"failed":[]}}`)
}

func restoreDecls() []plugincaps.Capability {
	return []plugincaps.Capability{
		{Plugin: "p-swarm", SubjectType: "swarm_service", LabelKey: "k", LabelNS: "ns", Routes: map[string]string{"plan": "/api/swarm/plan", "drain": "/api/swarm/drain", "restore": "/api/swarm/restore"}},
		{Plugin: "p-vm", SubjectType: "vm", LabelKey: "k", LabelNS: "ns", Routes: map[string]string{"plan": "/api/vm/plan", "drain": "/api/vm/drain"}},
	}
}

func TestExitRestoresAsTheOperatorWhoDrainedAndSurvivesAFailedRestore(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	rec := &restoreRecorder{fail: true}
	f.svc.SetDrainer(NewDrainer(rec, restoreDecls))
	user := &auth.User{ID: "u-drainer", Username: "op"}
	if _, err := f.svc.Enter(ctx, operator, user, "env-1", EnterRequest{Reason: "x", Drain: true}); err != nil {
		t.Fatal(err)
	}
	// A different operator ends it: the restore must still run as the one who drained.
	prior, err := f.svc.Exit(ctx, Actor{ID: "u-other", Username: "other"}, "env-1")
	if err != nil {
		t.Fatalf("a failed restore must never keep the environment in maintenance: %v", err)
	}
	if f.state(t, "env-1") != nil {
		t.Fatal("the environment must have left maintenance")
	}
	if len(rec.users) != 1 || rec.users[0] != "u-drainer" {
		t.Fatalf("restore must be called once, as the drain's operator: %v", rec.users)
	}
	if prior.RestoreReport == nil || len(prior.RestoreReport.Subjects) != 1 || prior.RestoreReport.Subjects[0].Error == "" {
		t.Fatalf("the restore failure must be reported, and only the plugin with a restore route called: %+v", prior.RestoreReport)
	}
}

func TestTimedExitRestoresAndExitWithoutDrainDoesNot(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	rec := &restoreRecorder{}
	f.svc.SetDrainer(NewDrainer(rec, restoreDecls))
	until := f.clock.Add(10 * time.Minute).Format(time.RFC3339)
	user := &auth.User{ID: "u-drainer", Username: "op"}
	if _, err := f.svc.Enter(ctx, operator, user, "env-1", EnterRequest{Until: until, Drain: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Enter(ctx, operator, user, "env-2", EnterRequest{}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Exit(ctx, operator, "env-2"); err != nil || len(rec.users) != 0 {
		t.Fatalf("an entry that never drained has nothing to restore: %v %v", err, rec.users)
	}
	f.advance(11 * time.Minute)
	f.svc.Tick(ctx, *f.clock)
	if f.state(t, "env-1") != nil {
		t.Fatal("the timed exit must end maintenance")
	}
	if len(rec.users) != 1 || rec.users[0] != "u-drainer" {
		t.Fatalf("the automatic exit must restore as the drain's operator: %v", rec.users)
	}
}
