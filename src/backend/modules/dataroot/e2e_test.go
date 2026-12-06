// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build e2e

package dataroot

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/contracts/backup"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	coredocker "github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/selfguard"
	"github.com/therealmcsparrow/mcharbor/modules/container_backups"
	"github.com/therealmcsparrow/mcharbor/modules/containers"
	"github.com/therealmcsparrow/mcharbor/modules/stacks"
)

// The e2e suite drives the real engine, the real local runner (helper containers from this
// test's own image, running the agent built from src/agent), the real stacks and containers
// participants, the real backup PlanLookup and a temp SQLite database against the Docker
// daemon of Docker Desktop's VM. It runs inside a container started like McHarbor's own:
//
//	DRTEST_DIR    scratch folder in the VM, bind-mounted at the identical path
//	DRTEST_IMAGE  this container's image (the helper image; it carries the agent binary)
//	DRTEST_PREFIX name prefix of every container this suite creates (drtest-<rand>)
const (
	e2eEnv       = "env-local"
	e2eUser      = "u-e2e"
	e2eImage     = "alpine:3.24"
	e2eWindow    = 3 * time.Second
	e2eSample    = time.Second
	e2eSettleMax = 3 * time.Minute
)

var errCrashed = errors.New("e2e: injected crash")

func e2eSetting(t *testing.T, key string) string {
	t.Helper()
	v := os.Getenv(key)
	if v == "" {
		t.Skipf("%s not set; the e2e suite runs inside its runner container", key)
	}
	return v
}

// faults injects a crash or a helper kill at one op or participant call. A crash cancels the
// drive's context and fails every later call, as a dead process would.
type faults struct {
	mu      sync.Mutex
	at      string // "<op>" or "part:<verb>"
	mode    string // before | after | kill
	fired   bool
	crashed atomic.Bool
	cancel  context.CancelFunc
	kill    func()
}

func (f *faults) arm(at, mode string, cancel context.CancelFunc) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.at, f.mode, f.fired, f.cancel = at, mode, false, cancel
	f.crashed.Store(false)
}

func (f *faults) take(at string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fired || f.at != at {
		return ""
	}
	f.fired = true
	return f.mode
}

func (f *faults) crash() {
	f.crashed.Store(true)
	f.mu.Lock()
	c := f.cancel
	f.mu.Unlock()
	if c != nil {
		c()
	}
}

// guard runs call under the armed fault for at.
func (f *faults) guard(at string, call func() error) error {
	if f == nil {
		return call()
	}
	if f.crashed.Load() {
		return errCrashed
	}
	switch f.take(at) {
	case "before":
		f.crash()
		return errCrashed
	case "after":
		_ = call() //nolint:errcheck // the process "dies" before it can see the answer
		f.crash()
		return errCrashed
	case "kill":
		stop := make(chan struct{})
		done := make(chan struct{})
		go func() { // goroutine lifecycle: ends when the op returns (stop) or the kill landed
			defer close(done)
			f.killHelper(stop)
		}()
		err := call()
		close(stop)
		<-done
		return err
	}
	return call()
}

func (f *faults) killHelper(stop chan struct{}) {
	for {
		select {
		case <-stop:
			return
		case <-time.After(20 * time.Millisecond):
		}
		if f.kill != nil {
			f.kill()
			return
		}
	}
}

// faultRunner is the real local runner behind the fault injector; observe sees every op before
// it runs and every reply after.
type faultRunner struct {
	inner   LocalRunner
	f       *faults
	mu      sync.Mutex
	ops     []string
	observe func(op string, body []byte)
	replies map[string][][]byte
}

func (r *faultRunner) Run(ctx context.Context, envID, op string, body []byte) ([]byte, error) {
	r.mu.Lock()
	r.ops = append(r.ops, op)
	obs := r.observe
	r.mu.Unlock()
	if obs != nil {
		obs(op, body)
	}
	var out []byte
	err := r.f.guard(op, func() error {
		var err error
		out, err = r.inner.Run(ctx, envID, op, body)
		return err
	})
	if err == nil {
		r.mu.Lock()
		r.replies[op] = append(r.replies[op], out)
		r.mu.Unlock()
	}
	return out, err
}

// faultPart is a real participant behind the fault injector; hook runs before each verb.
type faultPart struct {
	dr.Participant
	f    *faults
	hook func(verb string, w dr.Workload)
}

func (p *faultPart) call(verb string, w dr.Workload, fn func() error) error {
	if p.hook != nil {
		p.hook(verb, w)
	}
	return p.f.guard("part:"+verb, fn)
}

func (p *faultPart) Stop(ctx context.Context, env string, w dr.Workload) error {
	return p.call("stop", w, func() error { return p.Participant.Stop(ctx, env, w) })
}

func (p *faultPart) Start(ctx context.Context, env string, w dr.Workload) error {
	return p.call("start", w, func() error { return p.Participant.Start(ctx, env, w) })
}

func (p *faultPart) Repoint(ctx context.Context, env string, w dr.Workload, o, n string) error {
	return p.call("repoint", w, func() error { return p.Participant.Repoint(ctx, env, w, o, n) })
}

func (p *faultPart) Healthy(ctx context.Context, env string, w dr.Workload) (bool, error) {
	if p.f != nil && p.f.crashed.Load() {
		return false, errCrashed
	}
	return p.Participant.Healthy(ctx, env, w)
}

// e2eBackups is the backup runner: container_backups ships its archives through storage-adapter
// plugins, which this suite does not load, so the run itself is faked while the plan lookup is real.
type e2eBackups struct {
	mu    sync.Mutex
	fail  map[string]bool
	runs  []string
	onRun func(planID string)
}

func (b *e2eBackups) RunAdhoc(context.Context, string, string, backup.RunInput) (any, error) {
	return nil, errors.New("not used")
}

func (b *e2eBackups) RunPlan(_ context.Context, planID string) (any, error) {
	b.mu.Lock()
	b.runs = append(b.runs, planID)
	fail := b.fail[planID]
	on := b.onRun
	b.mu.Unlock()
	if on != nil {
		on(planID)
	}
	status := backupSucceeded
	if fail {
		status = "failed"
	}
	return map[string]string{"id": "run-" + planID, "status": status}, nil
}

func (b *e2eBackups) Download(context.Context, string) (*backup.Download, error) { return nil, nil }
func (b *e2eBackups) Restore(context.Context, string, backup.RestoreInput) (any, error) {
	return nil, nil
}
func (b *e2eBackups) ListPlans(context.Context, string, string) (any, error) { return nil, nil }
func (b *e2eBackups) ListRuns(context.Context, string, string) (any, error)  { return nil, nil }
func (b *e2eBackups) Run(context.Context, string) (any, error)               { return nil, nil }
func (b *e2eBackups) CancelRun(context.Context, string) (any, error)         { return nil, nil }
func (b *e2eBackups) DeleteRun(context.Context, string) (bool, error)        { return false, nil }

// world is one scenario: its own roots A and B, McHarbor data folder, database and workloads.
type world struct {
	t                      *testing.T
	name, prefix, image    string
	dir, A, B, data, stdir string
	db                     *sql.DB
	pool                   *coredocker.ClientPool
	cli                    *client.Client
	bus                    *hooks.Bus
	leads                  atomic.Bool
	offset                 atomic.Int64
	backups                *e2eBackups
	f                      *faults
	// The current incarnation; restart replaces all of it, as a McHarbor restart would.
	svc    *Service
	stk    *stacks.Service
	ctr    *containers.Service
	runner *faultRunner
	parts  []*faultPart
	hook   func(verb string, w dr.Workload)
}

func newWorld(t *testing.T, name string) *world {
	t.Helper()
	base := e2eSetting(t, "DRTEST_DIR")
	w := &world{
		t: t, name: name, prefix: e2eSetting(t, "DRTEST_PREFIX") + "-" + name, image: e2eSetting(t, "DRTEST_IMAGE"),
		dir: path.Join(base, name), backups: &e2eBackups{fail: map[string]bool{}}, f: &faults{},
	}
	w.A, w.B, w.data, w.stdir = path.Join(w.dir, "A"), path.Join(w.dir, "B"), path.Join(w.dir, "data"), path.Join(w.dir, "mch")
	for _, d := range []string{w.A, w.B, w.data, w.stdir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	db, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "e2e.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() }) //nolint:errcheck // test teardown
	if err := coredb.Migrate(db, coredb.DriverSQLite); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	w.db = db
	w.exec(`INSERT INTO environments (id, name, connection_type, socket_path) VALUES (?, ?, 'socket', '/var/run/docker.sock')`, e2eEnv, e2eEnv)
	w.exec(`INSERT INTO users (id, username, password_hash) VALUES (?, ?, 'x')`, e2eUser, e2eUser)
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	w.pool = coredocker.NewClientPool(db, nil, logger)
	w.cli, err = w.pool.GetContext(context.Background(), e2eEnv)
	if err != nil {
		t.Fatal(err)
	}
	w.f.kill = w.killHelper
	w.bus = hooks.NewBus(hooks.WithWorkers(1))
	t.Cleanup(func() { _ = w.bus.Close(context.Background()) }) //nolint:errcheck // test teardown
	t.Cleanup(w.removeContainers)
	w.restart()
	w.leads.Store(true)
	return w
}

func (w *world) exec(q string, args ...any) {
	w.t.Helper()
	if _, err := w.db.Exec(q, args...); err != nil {
		w.t.Fatalf("%s: %v", q, err)
	}
}

func (w *world) now() time.Time { return time.Now().Add(time.Duration(w.offset.Load())) }

// restart builds a fresh incarnation over the same database and disk: a new service, engine,
// local runner, stacks and containers services and participants, as McHarbor after a restart.
func (w *world) restart() {
	if w.svc != nil {
		w.svc.engine.Stop()
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	w.runner = &faultRunner{inner: NewLocalRunner(w.pool, w.data), f: w.f, replies: map[string][][]byte{}}
	svc := NewService(w.db, nil, w.runner, w.bus, nil, logger)
	svc.binders = dockerBinders(w.pool)
	svc.audit = audit.NewLogger(w.db, "e2e-secret")
	svc.requesterOK = func(context.Context, string) (bool, error) { return true, nil }
	svc.leads = func(context.Context) bool { return w.leads.Load() }
	w.stk = stacks.NewService(w.db, w.pool, w.stdir, nil)
	w.ctr = containers.NewService(w.pool, w.db, w.stdir, nil)
	w.stk.SetDataRoot(svc.Resolver())
	w.ctr.SetDataRoot(svc.Resolver())
	w.parts = []*faultPart{
		{Participant: stacks.NewDataRootParticipant(w.stk), f: w.f},
		{Participant: containers.NewDataRootParticipant(w.ctr), f: w.f},
	}
	for _, p := range w.parts {
		p.hook = func(verb string, wl dr.Workload) {
			if w.hook != nil {
				w.hook(verb, wl)
			}
		}
	}
	svc.useMoveDeps([]dr.Participant{w.parts[0], w.parts[1]}, container_backups.NewPlanLookup(w.db))
	svc.backups = w.backups
	e := svc.engine
	e.window, e.sampleEvery, e.now = e2eWindow, e2eSample, w.now
	w.svc = svc
	w.t.Cleanup(e.Stop)
}

// killHelper kills this suite's running data-root helper, matched by its label and this suite's
// image so no other McHarbor's helper is ever touched.
func (w *world) killHelper() {
	f := make(client.Filters)
	f.Add("label", coredocker.HelperLabel+"=data-root")
	f.Add("ancestor", w.image)
	for i := 0; i < 500; i++ {
		res, err := w.cli.ContainerList(context.Background(), client.ContainerListOptions{Filters: f})
		if err == nil && len(res.Items) > 0 {
			if _, err := w.cli.ContainerKill(context.Background(), res.Items[0].ID, client.ContainerKillOptions{Signal: "KILL"}); err == nil {
				w.t.Logf("killed helper %s mid-op", res.Items[0].ID[:12])
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	w.t.Log("no helper seen to kill")
}

// removeContainers removes every container whose name carries this world's prefix.
func (w *world) removeContainers() {
	f := make(client.Filters)
	f.Add("name", w.prefix)
	res, err := w.cli.ContainerList(context.Background(), client.ContainerListOptions{All: true, Filters: f})
	if err != nil {
		return
	}
	for _, c := range res.Items {
		if len(c.Names) > 0 && strings.HasPrefix(strings.TrimPrefix(c.Names[0], "/"), w.prefix) {
			if _, err := w.cli.ContainerRemove(context.Background(), c.ID, client.ContainerRemoveOptions{Force: true}); err != nil {
				w.t.Logf("teardown: removing %s: %v", c.ID, err)
			}
		}
	}
}

// setRoot stores root A through the real validate + config round-trip.
func (w *world) setRoot(root string, grace int) {
	w.t.Helper()
	_, _, err := w.svc.Set(context.Background(), e2eEnv, SettingsUpdate{DataRoot: root, GraceHours: &grace, AcknowledgeWarnings: true})
	if err != nil {
		var ref *Refusal
		if errors.As(err, &ref) {
			w.t.Fatalf("set root %s: %s %+v (%v)", root, ref.Code, ref.Data, ref.Cause)
		}
		w.t.Fatalf("set root %s: %v", root, err)
	}
}

func attended() context.Context { return selfguard.WithDecision(context.Background(), true) }

// addContainer creates and starts a standalone container whose data is <root>/<name>/data,
// through the containers service's defaultBinds and the resolver.
func (w *world) addContainer(short string) string {
	w.t.Helper()
	name := w.prefix + "-" + short
	_, err := w.ctr.Create(attended(), e2eEnv, containers.CreateRequest{
		Name: name, Image: e2eImage, Cmd: []string{"sh", "-c", "trap 'exit 0' TERM; while :; do sleep 1; done"},
		HostConfig:   &container.HostConfig{},
		DefaultBinds: []containers.DefaultBind{{Sub: "data", Target: "/data"}},
	})
	if err != nil {
		w.t.Fatalf("create %s: %v", name, err)
	}
	if err := w.ctr.Start(context.Background(), e2eEnv, name); err != nil {
		w.t.Fatalf("start %s: %v", name, err)
	}
	return name
}

// addStack creates a pinned stack (data_dir <root>/<stack>) with a relative ./data bind and deploys it.
func (w *world) addStack(short string) *stacks.Stack {
	w.t.Helper()
	env := e2eEnv
	compose := "services:\n  app:\n    image: " + e2eImage + "\n    command: [\"sh\", \"-c\", \"trap 'exit 0' TERM; while :; do sleep 1; done\"]\n    volumes:\n      - ./data:/data\n"
	st, err := w.stk.Create(attended(), stacks.CreateRequest{Name: w.prefix + "-" + short, Compose: compose, EnvironmentID: &env})
	if err != nil {
		w.t.Fatalf("create stack: %v", err)
	}
	if err := os.MkdirAll(path.Join(w.A, st.Name, "data"), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if res := w.stk.Up(attended(), st.Name); !res.Success {
		w.t.Fatalf("up stack %s: %s %s", st.Name, res.Error, res.Output)
	}
	return st
}

func (w *world) sh(script string) string {
	w.t.Helper()
	out, err := exec.Command("sh", "-c", script).CombinedOutput()
	if err != nil {
		w.t.Fatalf("sh %q: %v\n%s", script, err, out)
	}
	return strings.TrimSpace(string(out))
}

// shStdout is sh without stderr, for a value a tool prints beside its own notices.
func (w *world) shStdout(script string) string {
	w.t.Helper()
	var stderr strings.Builder
	cmd := exec.Command("sh", "-c", script)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		w.t.Fatalf("sh %q: %v: %s%s", script, err, out, stderr.String())
	}
	return string(out)
}

func (w *world) shOK(script string) (string, bool) {
	out, err := exec.Command("sh", "-c", script).CombinedOutput()
	return strings.TrimSpace(string(out)), err == nil
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// mounts returns the bind sources of a container (by name or id) and whether it runs.
func (w *world) mounts(ref string) ([]string, bool, time.Time) {
	w.t.Helper()
	res, err := w.cli.ContainerInspect(context.Background(), ref, client.ContainerInspectOptions{})
	if err != nil {
		w.t.Fatalf("inspect %s: %v", ref, err)
	}
	var srcs []string
	for _, m := range res.Container.Mounts {
		srcs = append(srcs, m.Source)
	}
	started, _ := time.Parse(time.RFC3339Nano, res.Container.State.StartedAt) //nolint:errcheck // zero on a never-started container
	return srcs, res.Container.State.Running, started
}

func (w *world) stackContainer(st *stacks.Stack) string {
	w.t.Helper()
	f := make(client.Filters)
	f.Add("label", "com.docker.compose.project="+strings.ToLower(path.Base(st.Name)))
	res, err := w.cli.ContainerList(context.Background(), client.ContainerListOptions{All: true, Filters: f})
	if err != nil || len(res.Items) != 1 {
		w.t.Fatalf("stack %s containers: %v %d", st.Name, err, len(res.Items))
	}
	return res.Items[0].ID
}

func (w *world) wantBoundTo(ref, prefix string) {
	w.t.Helper()
	srcs, running, _ := w.mounts(ref)
	if !running {
		w.t.Errorf("%s is not running", ref)
	}
	if len(srcs) == 0 || !slices.ContainsFunc(srcs, func(s string) bool { return strings.HasPrefix(s, prefix+"/") }) {
		w.t.Errorf("%s binds %v, want under %s", ref, srcs, prefix)
	}
	for _, s := range srcs {
		if !strings.HasPrefix(s, prefix+"/") {
			w.t.Errorf("%s still binds %s outside %s", ref, s, prefix)
		}
	}
}

// start plans and starts a move of sel to B with grace hours; the engine is not kicked, so the
// test drives it.
func (w *world) start(grace int, sel ...Selection) (Move, []MoveItem) {
	w.t.Helper()
	w.leads.Store(false)
	defer w.leads.Store(true)
	m, items, err := w.svc.StartMove(context.Background(), e2eEnv, MoveStartInput{ToRoot: w.B, Items: sel, GraceHours: &grace}, Actor{UserID: e2eUser, Username: e2eUser, HostSelf: true})
	if err != nil {
		var ref *Refusal
		if errors.As(err, &ref) {
			w.t.Fatalf("start move: %s %+v (%v)", ref.Code, ref.Data, ref.Cause)
		}
		w.t.Fatalf("start move: %v", err)
	}
	return m, items
}

func (w *world) drive(m Move) error { return w.svc.engine.Drive(context.Background(), m.ID) }

func (w *world) items(m Move) map[string]MoveItem {
	w.t.Helper()
	its, err := w.svc.moves.Items(context.Background(), m.ID)
	if err != nil {
		w.t.Fatal(err)
	}
	out := map[string]MoveItem{}
	for _, it := range its {
		out[it.Name] = it
	}
	return out
}

func (w *world) move(id string) Move {
	w.t.Helper()
	m, err := w.svc.moves.Move(context.Background(), id)
	if err != nil {
		w.t.Fatal(err)
	}
	return m
}

var terminalPhases = []string{ItemDone, ItemRolledBack, ItemFailed, ItemKept}

// recover runs the recovery job's reconcile, as after a restart, until every item of m ended.
func (w *world) recover(m Move) {
	w.t.Helper()
	deadline := time.Now().Add(e2eSettleMax)
	for time.Now().Before(deadline) {
		w.svc.Reconcile(context.Background())
		all := true
		for _, it := range w.items(m) {
			if !slices.Contains(terminalPhases, it.Phase) {
				all = false
			}
		}
		if all {
			return
		}
		time.Sleep(time.Second)
	}
	w.t.Fatalf("move %s did not settle: %+v", m.ID, w.items(m))
}

func (w *world) auditRows(action string) []string {
	w.t.Helper()
	rows, err := w.db.Query(`SELECT COALESCE(details, '') FROM audit_logs WHERE action = ? ORDER BY created_at, rowid LIMIT 1000`, action)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close() //nolint:errcheck // test
	var out []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			w.t.Fatal(err)
		}
		out = append(out, d)
	}
	return out
}

func auditFor(rows []string, itemID string) []string {
	var out []string
	for _, r := range rows {
		if strings.Contains(r, "item="+itemID+" ") {
			out = append(out, r)
		}
	}
	return out
}

func sel(kind, ref string) Selection { return Selection{Kind: kind, Ref: ref} }

// TestE2EMoveStackAndContainer is AC 2, 4, 9 (grace 0) and 12: a pinned stack and a standalone
// container move from A to B while an unticked container stays up; the old copies survive the
// health window, then go with their audit row written first.
func TestE2EMoveStackAndContainer(t *testing.T) {
	w := newWorld(t, "a")
	w.setRoot(w.A, 0)
	st := w.addStack("st")
	c := w.addContainer("c")
	u := w.addContainer("u")
	foreign := w.prefix + "-foreign"
	w.sh(fmt.Sprintf("mkdir -p %s/%s && docker run -d --name %s --label com.docker.compose.project=elsewhere -v %s/%s:/x %s sleep 100000 >/dev/null", w.A, foreign, foreign, w.A, foreign, e2eImage))
	w.sh(fmt.Sprintf("head -c 3000000 /dev/urandom > %s/%s/data/blob && echo stack > %s/%s/data/hello", w.A, st.Name, w.A, st.Name))
	w.sh(fmt.Sprintf("head -c 2000000 /dev/urandom > %s/%s/data/blob && echo ctr > %s/%s/data/hello", w.A, c, w.A, c))
	w.sh(fmt.Sprintf("head -c 1000000 /dev/urandom > %s/%s/data/blob", w.A, u))
	sumA := w.sh(fmt.Sprintf("cd %s && find %s %s -type f | sort | xargs sha256sum", w.A, st.Name, c))
	_, _, uStarted := w.mounts(u)

	plan, err := w.svc.MovePlan(context.Background(), e2eEnv, MovePlanInput{ToRoot: w.B})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	byName := map[string]PlannedWorkload{}
	for _, it := range plan.Items {
		byName[it.Name] = it
	}
	t.Logf("plan: free=%d throughput=%d sameFs=%v fs=%s items=%d", plan.FreeBytes, plan.ThroughputBps, plan.SameFS, plan.FsType, len(plan.Items))
	for _, n := range []string{st.Name, c, u} {
		it, ok := byName[n]
		if !ok || !it.Movable || it.Bytes <= 0 || it.OldPath != path.Join(w.A, n) || it.NewPath != path.Join(w.B, n) {
			t.Errorf("AC2 plan item %s = %+v", n, it)
		}
	}
	if byName[c].Bytes != 2000000+4 || byName[u].Bytes != 1000000 {
		t.Errorf("AC2 sizes: container %d want 2000004, unticked %d want 1000000", byName[c].Bytes, byName[u].Bytes)
	}
	if byName[st.Name].Bytes < 3000000+6 || plan.ThroughputBps <= 0 || byName[st.Name].DowntimeSeconds < 0 {
		t.Errorf("AC2 size/downtime: %+v throughput %d", byName[st.Name], plan.ThroughputBps)
	}
	if it, ok := byName[foreign]; !ok || it.Movable || it.NotMovable != dr.ReasonComposeProject {
		t.Errorf("AC2 compose-labelled container not listed as not movable: %+v", it)
	}

	var deleteSaw []string
	w.runner.observe = func(op string, body []byte) {
		if op != OpDelete {
			return
		}
		var b DeleteBody
		_ = json.Unmarshal(body, &b)                              //nolint:errcheck // test observer
		it, _ := w.svc.moves.Item(context.Background(), b.ItemID) //nolint:errcheck // test observer
		rows := auditFor(w.auditRows(AuditActionOldCopyDeleted), b.ItemID)
		deleteSaw = append(deleteSaw, fmt.Sprintf("%s audit=%d oldExists=%v sha=%v", it.Name, len(rows), exists(it.OldPath), len(rows) == 1 && strings.Contains(rows[0], "manifest_sha256="+it.ManifestSHA256) && it.ManifestSHA256 != ""))
	}
	m, _ := w.start(0, sel("stack", st.ID), sel("container", c))
	began := time.Now()
	if err := w.drive(m); err != nil {
		t.Fatalf("drive: %v", err)
	}
	items := w.items(m)
	for _, n := range []string{st.Name, c} {
		it := items[n]
		if it.Phase != ItemGrace || it.ManifestSHA256 == "" {
			t.Fatalf("AC4 %s after drive = %+v", n, it)
		}
		if !exists(it.OldPath) || !exists(it.NewPath) {
			t.Fatalf("AC9 both copies must exist through the health window: old %v new %v", exists(it.OldPath), exists(it.NewPath))
		}
	}
	if time.Since(began) < e2eWindow {
		t.Fatalf("AC9 the drive returned before the %s health window", e2eWindow)
	}
	w.wantBoundTo(c, w.B)
	w.wantBoundTo(w.stackContainer(st), w.B)
	if got := w.sh(fmt.Sprintf("cat %s/%s/docker-compose.yml %s/%s/compose.yaml 2>/dev/null | grep -c '\\./data:/data' || true", w.B, st.Name, w.B, st.Name)); got == "0" {
		t.Errorf("AC4 the stack's compose file did not move with its folder")
	}
	var dataDir string
	if err := w.db.QueryRow(`SELECT data_dir FROM stacks WHERE id = ?`, st.ID).Scan(&dataDir); err != nil || dataDir != path.Join(w.B, st.Name) {
		t.Errorf("AC4 stack data_dir = %q (%v)", dataDir, err)
	}
	srcs, running, started := w.mounts(u)
	if !running || !started.Equal(uStarted) || !slices.ContainsFunc(srcs, func(s string) bool { return strings.HasPrefix(s, w.A+"/") }) {
		t.Errorf("AC4 the unticked container was touched: running=%v started %v->%v binds %v", running, uStarted, started, srcs)
	}
	sumB := w.sh(fmt.Sprintf("cd %s && find %s %s -type f | sort | xargs sha256sum", w.B, st.Name, c))
	if sumA != sumB {
		t.Errorf("AC4 data differs after the move:\nA %s\nB %s", sumA, sumB)
	}

	if err := w.svc.engine.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	items = w.items(m)
	for _, n := range []string{st.Name, c} {
		it := items[n]
		if it.Phase != ItemDone || exists(it.OldPath) || !exists(it.NewPath) {
			t.Errorf("AC9 grace 0: %s = %s old=%v new=%v", n, it.Phase, exists(it.OldPath), exists(it.NewPath))
		}
		rows := auditFor(w.auditRows(AuditActionOldCopyDeleted), it.ID)
		if len(rows) != 1 || !strings.Contains(rows[0], "manifest_sha256="+it.ManifestSHA256) {
			t.Errorf("AC12 %s delete audit rows = %v", n, rows)
		}
	}
	t.Logf("AC12 at each delete op: %v", deleteSaw)
	if len(deleteSaw) != 2 {
		t.Errorf("AC12 delete ops seen = %v", deleteSaw)
	}
	for _, s := range deleteSaw {
		if !strings.Contains(s, "audit=1 oldExists=true sha=true") {
			t.Errorf("AC12 the delete ran without its audit row first: %s", s)
		}
	}
	if st := w.move(m.ID).State; st != MoveDone {
		t.Errorf("move state = %s", st)
	}
	if rows := w.auditRows(AuditActionMoveWorkload); len(rows) == 0 {
		t.Logf("note: no %s rows (written by the handler, not the engine)", AuditActionMoveWorkload)
	}
}

// TestE2EGrace24hAndKeep is AC 9's clock half: with grace 24 h the old copy is still there 23 h
// after the window and gone after 24 h; keep stops the delete and lists the copy for cleanup.
func TestE2EGrace24hAndKeep(t *testing.T) {
	w := newWorld(t, "g24")
	w.setRoot(w.A, 24)
	g := w.addContainer("g")
	k := w.addContainer("k")
	w.sh(fmt.Sprintf("echo g > %s/%s/data/f && echo k > %s/%s/data/f", w.A, g, w.A, k))
	m, _ := w.start(24, sel("container", g), sel("container", k))
	if err := w.drive(m); err != nil {
		t.Fatalf("drive: %v", err)
	}
	items := w.items(m)
	if _, err := w.svc.KeepItem(context.Background(), e2eEnv, m.ID, items[k].ID); err != nil {
		t.Fatalf("keep: %v", err)
	}
	w.offset.Store(int64(23 * time.Hour))
	if err := w.svc.engine.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	if it := w.items(m)[g]; it.Phase != ItemGrace || !exists(it.OldPath) {
		t.Errorf("AC9 at +23h the old copy must stay: %s exists=%v", it.Phase, exists(it.OldPath))
	}
	w.offset.Store(int64(24*time.Hour + time.Minute))
	if err := w.svc.engine.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	if it := w.items(m)[g]; it.Phase != ItemDone || exists(it.OldPath) {
		t.Errorf("AC9 at +24h the old copy must be gone: %s exists=%v", it.Phase, exists(it.OldPath))
	}
	kit := w.items(m)[k]
	if kit.Phase != ItemKept || kit.ErrorCode != ItemReasonKeptByOperator || !exists(kit.OldPath) {
		t.Errorf("AC9 keep: %+v exists=%v", kit, exists(kit.OldPath))
	}
	olds, _, err := w.svc.moves.OldCopies(context.Background(), e2eEnv, 1, 100)
	if err != nil || !slices.ContainsFunc(olds, func(it MoveItem) bool { return it.ID == kit.ID }) {
		t.Errorf("AC9 the kept copy is not listed under Storage cleanup: %v %v", olds, err)
	}
}

// TestE2ECopyFidelityAndConfinement is AC 5, 6 and the v2 fix round's capability/setuid strip:
// a link to /etc/shadow and one to a FIFO (which would hang the copy if it were ever opened)
// are copied as links; the device and the FIFO are skipped and listed; xattrs, ACLs, hard
// links, sparseness, owners, modes and mtimes survive; setuid and file capabilities do not.
func TestE2ECopyFidelityAndConfinement(t *testing.T) {
	w := newWorld(t, "b")
	w.setRoot(w.A, 0)
	c := w.addContainer("c")
	d := path.Join(w.A, c, "data")
	w.sh(strings.Join([]string{
		"cd " + d,
		"ln -s /etc/shadow shadow-link",
		"mkfifo trap.fifo",
		"ln -s " + d + "/trap.fifo fifo-link",
		"mknod null-dev c 1 3",
		"echo x > xattr-file && setfattr -n user.drtest -v hello xattr-file",
		"echo a > acl-file && setfacl -m u:4321:rwx acl-file",
		"echo h > hard1 && ln hard1 hard2",
		"truncate -s 64M sparse && printf tail | dd of=sparse bs=1 seek=33554432 conv=notrunc 2>/dev/null",
		"echo o > owned && chown 1234:5678 owned && chmod 0640 owned && touch -d '2001-02-03 04:05:06' owned",
		"mkdir sub && chown 42:43 sub && chmod 0750 sub && touch -d '2002-03-04 05:06:07' sub",
		"cp /bin/true setuid-bin && chmod 4755 setuid-bin",
		"cp /bin/true cap-bin && setcap cap_net_raw+ep cap-bin",
	}, " && "))
	plan, err := w.svc.MovePlan(context.Background(), e2eEnv, MovePlanInput{ToRoot: w.B, Items: []Selection{sel("container", c)}})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	var pi PlannedWorkload
	for _, it := range plan.Items {
		if it.Name == c {
			pi = it
		}
	}
	t.Logf("AC5 plan skipped=%v warnings=%v", pi.Skipped, pi.Warnings)
	if !slices.ContainsFunc(pi.Skipped, func(s string) bool { return strings.HasSuffix(s, "null-dev") }) ||
		!slices.ContainsFunc(pi.Skipped, func(s string) bool { return strings.HasSuffix(s, "trap.fifo") }) ||
		!hasWarning(pi.Warnings, WarnSkippedEntries) {
		t.Errorf("AC5 the plan does not list the skipped device and FIFO: %+v", pi)
	}
	stat := `stat -c '%n %u %g %a %Y %h' owned sub hard1 hard2 xattr-file`
	wantStat := w.sh("cd " + d + " && " + stat)
	wantACL := w.sh("cd " + d + " && getfacl -cp acl-file")
	m, _ := w.start(0, sel("container", c))
	done := make(chan error, 1)
	go func() { done <- w.drive(m) }() // goroutine lifecycle: ends with the drive; a FIFO opened for reading would block it
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("drive: %v", err)
		}
	case <-time.After(2 * time.Minute):
		t.Fatal("AC5 the copy hung: something opened the FIFO a symlink points at")
	}
	it := w.items(m)[c]
	if it.Phase != ItemGrace {
		t.Fatalf("item = %+v", it)
	}
	nd := path.Join(w.B, c, "data")
	if got, err := os.Readlink(nd + "/shadow-link"); err != nil || got != "/etc/shadow" {
		t.Errorf("AC5 shadow link = %q %v", got, err)
	}
	if got, err := os.Readlink(nd + "/fifo-link"); err != nil || got != d+"/trap.fifo" {
		t.Errorf("AC5 fifo link = %q %v", got, err)
	}
	if exists(nd+"/null-dev") || exists(nd+"/trap.fifo") {
		t.Errorf("AC5 device or FIFO was copied")
	}
	if got := w.sh("cd " + nd + " && " + stat); got != wantStat {
		t.Errorf("AC6 owner/mode/mtime/hard links differ:\nA %s\nB %s", wantStat, got)
	}
	if a, b := w.sh("stat -c %i "+nd+"/hard1"), w.sh("stat -c %i "+nd+"/hard2"); a != b {
		t.Errorf("AC6 hard link broken: %s %s", a, b)
	}
	if got := w.shStdout("getfattr --only-values -n user.drtest " + nd + "/xattr-file"); got != "hello" {
		t.Errorf("AC6 xattr = %q", got)
	}
	if got := w.sh("cd " + nd + " && getfacl -cp acl-file"); got != wantACL || !strings.Contains(got, "user:4321:rwx") {
		t.Errorf("AC6 ACL = %q want %q", got, wantACL)
	}
	if blocks := w.sh("stat -c %b " + nd + "/sparse"); blocks > "" {
		var n int64
		if _, err := fmt.Sscan(blocks, &n); err != nil {
			t.Errorf("sparse blocks %q: %v", blocks, err)
		}
		if n*512 > 1<<20 || w.sh("stat -c %s "+nd+"/sparse") != "67108864" {
			t.Errorf("AC6 sparse file is not sparse any more: %s blocks", blocks)
		}
	}
	if w.sh("cmp "+d+"/sparse "+nd+"/sparse && echo same") != "same" {
		t.Errorf("AC6 sparse content differs")
	}
	if mode := w.sh("stat -c %a " + nd + "/setuid-bin"); mode != "755" {
		t.Errorf("caps: setuid survived: %s", mode)
	}
	if caps, _ := w.shOK("getcap " + nd + "/cap-bin"); strings.Contains(caps, "cap_net_raw") {
		t.Errorf("caps: file capability survived: %s", caps)
	}
	if !strings.Contains(it.CopyNotes, "setuid-bin") || !strings.Contains(it.CopyNotes, "cap-bin") {
		t.Errorf("caps: the item does not list the stripped files: %q", it.CopyNotes)
	}
	t.Logf("item copy notes: %s", it.CopyNotes)
	var cp CopyResult
	if rs := w.runner.replies[OpCopy]; len(rs) == 1 {
		_ = json.Unmarshal(rs[0], &cp) //nolint:errcheck // test
	}
	t.Logf("AC5 copy reply skipped=%v stripped=%v warnings=%v", cp.Skipped, cp.Stripped, cp.Warnings)
}

// crashCase is one crash point: where the fault fires and the end state recovery must reach.
type crashCase struct {
	name, at, mode string
	want           string // rolled_back | done
}

// TestE2ECrashAtEveryPhase is AC 7: the process dies (its context is cancelled and every later
// call fails) or the helper is killed at each phase; a fresh incarnation's recovery ends each
// item rolled back (running from A, new copy gone) or done (running from B, old copy gone),
// never with both copies gone.
func TestE2ECrashAtEveryPhase(t *testing.T) {
	cases := []crashCase{
		{"stop-after", "part:stop", "after", ItemRolledBack},
		{"copy-before", OpCopy, "before", ItemRolledBack},
		{"copy-kill", OpCopy, "kill", ItemRolledBack},
		{"copy-after", OpCopy, "after", ItemRolledBack},
		{"verify-before", OpVerify, "before", ItemRolledBack},
		{"verify-kill", OpVerify, "kill", ItemRolledBack},
		{"verify-after", OpVerify, "after", ItemRolledBack},
		{"seal-before", OpSeal, "before", ItemRolledBack},
		{"seal-after", OpSeal, "after", ItemRolledBack},
		{"repoint-before", "part:repoint", "before", ItemRolledBack},
		{"repoint-after", "part:repoint", "after", ItemDone},
		{"switched-after", OpSwitched, "after", ItemDone},
		{"start-before", "part:start", "before", ItemDone},
		{"start-after", "part:start", "after", ItemDone},
		{"health-window", "part:healthy", "after", ItemDone},
		{"delete-kill", OpDelete, "kill", ItemDone},
		{"delete-after", OpDelete, "after", ItemDone},
	}
	results := make([]string, 0, len(cases))
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t, "c-"+tc.name)
			w.setRoot(w.A, 0)
			c := w.addContainer("c")
			size := "200000"
			if tc.mode == "kill" {
				size = "600000000"
			}
			w.sh(fmt.Sprintf("head -c %s /dev/urandom > %s/%s/data/blob && echo keep > %s/%s/data/hello", size, w.A, c, w.A, c))
			sum := w.sh(fmt.Sprintf("cd %s/%s && find . -type f | sort | xargs sha256sum", w.A, c))
			m, _ := w.start(0, sel("container", c))
			ctx, cancel := context.WithCancel(context.Background())
			at := tc.at
			if at == "part:healthy" {
				// The health window is cut short by a crash: cancel a second into the window.
				w.hook = func(verb string, _ dr.Workload) {
					if verb == "start" {
						time.AfterFunc(e2eWindow/2, func() { w.f.crash() })
					}
				}
				w.f.arm("", "", cancel)
			} else {
				w.f.arm(at, tc.mode, cancel)
			}
			err := w.svc.engine.Drive(ctx, m.ID)
			if (tc.mode == "after" || tc.mode == "before") && at != "part:healthy" && !strings.HasPrefix(at, OpDelete) && err == nil {
				t.Fatalf("the injected crash did not stop the drive")
			}
			if strings.HasPrefix(at, OpDelete) {
				// The delete runs from the sweeper once the item is in grace.
				if it := w.items(m)[c]; it.Phase != ItemGrace {
					t.Fatalf("before the delete crash: %+v (%v)", it, err)
				}
				_ = w.svc.engine.Sweep(ctx) //nolint:errcheck // the crash is the point
			}
			cancel()
			before := w.items(m)[c]
			crashed := w.f.crashed.Load()
			// Restart: a new incarnation with no fault, then the recovery job.
			w.f.arm("", "", nil)
			w.hook = nil
			w.restart()
			w.recover(m)
			it := w.items(m)[c]
			oldOK, newOK := exists(it.OldPath), exists(it.NewPath)
			line := fmt.Sprintf("%-15s crashed=%v phase@crash=%-9s -> %-11s old=%v new=%v code=%s", tc.name, crashed, before.Phase, it.Phase, oldOK, newOK, it.ErrorCode)
			results = append(results, line)
			t.Log(line)
			if !oldOK && !newOK {
				t.Fatalf("AC7 BOTH COPIES GONE: %s", line)
			}
			switch tc.want {
			case ItemRolledBack:
				if it.Phase != ItemRolledBack || newOK || !oldOK {
					t.Errorf("AC7 want rolled back (old only): %s", line)
				}
				w.wantBoundTo(c, w.A)
				if got := w.sh(fmt.Sprintf("cd %s/%s && find . -type f | sort | xargs sha256sum", w.A, c)); got != sum {
					t.Errorf("AC7 the old copy changed")
				}
			case ItemDone:
				if it.Phase != ItemDone || oldOK || !newOK {
					t.Errorf("AC7 want done (new only): %s", line)
				}
				w.wantBoundTo(c, w.B)
				if got := w.sh(fmt.Sprintf("cd %s/%s && find . -type f | sort | xargs sha256sum", w.B, c)); got != sum {
					t.Errorf("AC7 the new copy differs from the original")
				}
			}
		})
	}
	t.Log("crash matrix:\n" + strings.Join(results, "\n"))
}

// TestE2EFailureOnTheSecondOfThree is AC 8: workload 2's copy is refused (its target folder
// appears after the plan), so it rolls back and restarts from A, the folder someone else put
// there is left alone, and workloads 1 and 3 finish.
func TestE2EFailureOnTheSecondOfThree(t *testing.T) {
	w := newWorld(t, "d")
	w.setRoot(w.A, 0)
	names := []string{w.addContainer("w1"), w.addContainer("w2"), w.addContainer("w3")}
	for _, n := range names {
		w.sh(fmt.Sprintf("echo %s > %s/%s/data/f", n, w.A, n))
	}
	w.hook = func(verb string, wl dr.Workload) {
		if verb == "stop" && wl.Name == names[1] {
			w.sh(fmt.Sprintf("mkdir -p %s/%s && echo someone-elses > %s/%s/sentinel", w.B, names[1], w.B, names[1]))
		}
	}
	m, _ := w.start(0, sel("container", names[0]), sel("container", names[1]), sel("container", names[2]))
	if err := w.drive(m); err != nil {
		t.Fatalf("drive: %v", err)
	}
	if err := w.svc.engine.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	items := w.items(m)
	for i, n := range names {
		it := items[n]
		t.Logf("AC8 %s: %s %s", n, it.Phase, it.ErrorCode)
		if i == 1 {
			if it.Phase != ItemRolledBack || it.ErrorCode == "" {
				t.Errorf("AC8 workload 2 = %+v", it)
			}
			w.wantBoundTo(n, w.A)
			if w.sh(fmt.Sprintf("cat %s/%s/sentinel", w.B, n)) != "someone-elses" {
				t.Errorf("AC8 the rollback removed a folder it did not create")
			}
			if !exists(it.OldPath) {
				t.Errorf("AC8 workload 2's data is gone")
			}
			continue
		}
		if it.Phase != ItemDone || exists(it.OldPath) {
			t.Errorf("AC8 workload %d = %+v", i+1, it)
		}
		w.wantBoundTo(n, w.B)
	}
	if rows := w.auditRows(AuditActionMoveRolledBack); len(auditFor(rows, items[names[1]].ID)) != 1 {
		t.Errorf("AC8 rollback audit rows = %v", rows)
	}
}

// TestE2EEachGateKeepsTheCopy is AC 10 and 11: one item per gate, each failing on its own, plus
// a control item and an item with a working backup plan; the sweep deletes only those two.
func TestE2EEachGateKeepsTheCopy(t *testing.T) {
	w := newWorld(t, "e")
	w.setRoot(w.A, 0)
	gate := map[string]string{}
	for _, g := range []string{"ctl", "g1", "g2", "g3", "g4", "g5", "g6", "g7", "bok"} {
		gate[g] = w.addContainer(g)
		w.sh(fmt.Sprintf("echo %s > %s/%s/data/f", g, w.A, gate[g]))
	}
	planOf := func(g string) string {
		res, err := w.cli.ContainerInspect(context.Background(), gate[g], client.ContainerInspectOptions{})
		if err != nil {
			t.Fatal(err)
		}
		id := "plan-" + g
		w.exec(`INSERT INTO container_backup_plans (id, name, environment_id, container_id, container_name, enabled, created_at, updated_at) VALUES (?, ?, ?, ?, ?, 1, '2026-12-06T00:00:00Z', '2026-12-06T00:00:00Z')`,
			id, id, e2eEnv, res.Container.ID, gate[g])
		return id
	}
	failPlan, okPlan := planOf("g6"), planOf("bok")
	w.backups.fail[failPlan] = true
	var backupSaw string
	w.backups.onRun = func(planID string) {
		if planID == okPlan {
			old := path.Join(w.A, gate["bok"])
			backupSaw = fmt.Sprintf("old=%v deleteAudit=%d", exists(old), len(w.auditRows(AuditActionOldCopyDeleted)))
		}
	}
	var sels []Selection
	for _, g := range []string{"ctl", "g1", "g2", "g3", "g4", "g5", "g6", "g7", "bok"} {
		sels = append(sels, sel("container", gate[g]))
	}
	m, _ := w.start(0, sels...)
	if err := w.drive(m); err != nil {
		t.Fatalf("drive: %v", err)
	}
	items := w.items(m)
	for g, n := range gate {
		if items[n].Phase != ItemGrace {
			t.Fatalf("%s before the sweep = %+v", g, items[n])
		}
	}
	// G1: the agent journal's manifest no longer matches the recorded one.
	jf := path.Join(w.data, "dataroot", "journal", m.ID, items[gate["g1"]].ID+".json")
	w.sh(fmt.Sprintf("sed -i 's/\"manifestSha256\":\"[0-9a-f]*\"/\"manifestSha256\":\"%s\"/' %s && grep -q %s %s", strings.Repeat("0", 64), jf, strings.Repeat("0", 64), jf))
	// G2: the workload is down at the delete.
	if err := w.ctr.Stop(context.Background(), e2eEnv, gate["g2"], 0); err != nil {
		t.Fatal(err)
	}
	// G3: the allocation still names the old folder.
	if err := w.svc.store.RepointAllocation(context.Background(), e2eEnv, gate["g3"], path.Join(w.B, gate["g3"]), path.Join(w.A, gate["g3"])); err != nil {
		t.Fatal(err)
	}
	// G4: the sealed old copy changed after the verify.
	w.sh(fmt.Sprintf("echo tampered >> %s/%s/data/f", w.A, gate["g4"]))
	// G5: another container binds the old copy.
	user := w.prefix + "-g5-user"
	w.sh(fmt.Sprintf("docker run -d --name %s -v %s/%s/data:/x %s sleep 100000 >/dev/null", user, w.A, gate["g5"], e2eImage))
	// G7: the operator keeps the copy.
	if _, err := w.svc.KeepItem(context.Background(), e2eEnv, m.ID, items[gate["g7"]].ID); err != nil {
		t.Fatal(err)
	}
	if err := w.svc.engine.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"ctl": "", "bok": "",
		"g1": ItemReasonManifestMismatch, "g2": ItemReasonUnhealthy, "g3": ItemReasonPathsNotCommitted,
		"g4": ItemReasonOldCopyChanged, "g5": ItemReasonInUse, "g6": ItemReasonBackupFailed, "g7": ItemReasonKeptByOperator,
	}
	items = w.items(m)
	kept := w.auditRows(AuditActionOldCopyKept)
	for _, g := range []string{"ctl", "bok", "g1", "g2", "g3", "g4", "g5", "g6", "g7"} {
		it := items[gate[g]]
		t.Logf("AC10 %s: phase=%s code=%s old=%v", g, it.Phase, it.ErrorCode, exists(it.OldPath))
		if want[g] == "" {
			if it.Phase != ItemDone || exists(it.OldPath) {
				t.Errorf("%s should be deleted: %+v", g, it)
			}
			continue
		}
		if it.Phase != ItemKept || it.ErrorCode != want[g] || !exists(it.OldPath) {
			t.Errorf("AC10 %s = %s/%s old=%v, want kept/%s with the copy", g, it.Phase, it.ErrorCode, exists(it.OldPath), want[g])
		}
		if g != "g7" && len(auditFor(kept, it.ID)) != 1 {
			t.Errorf("AC10 %s kept audit rows = %d", g, len(auditFor(kept, it.ID)))
		}
	}
	t.Logf("AC11 backup runs: %v; at the ok run: %s; bok backupRunId=%q", w.backups.runs, backupSaw, items[gate["bok"]].BackupRunID)
	if !slices.Contains(w.backups.runs, okPlan) || !slices.Contains(w.backups.runs, failPlan) || backupSaw != "old=true deleteAudit=0" {
		t.Errorf("AC11 the backup did not run before the delete: runs %v, %s", w.backups.runs, backupSaw)
	}
	if slices.ContainsFunc(w.backups.runs, func(p string) bool { return p != okPlan && p != failPlan }) {
		t.Errorf("AC11 a backup ran for an item with no plan: %v", w.backups.runs)
	}
}

// TestE2ESecurityRefusals is the v2 fix round's confinement proofs: a new root swapped for a
// symlink after the plan is refused before anything is written through it, and a bind mount
// inside an item (same filesystem) is refused rather than copied.
func TestE2ESecurityRefusals(t *testing.T) {
	t.Run("symlink-swapped-root", func(t *testing.T) {
		w := newWorld(t, "g-swap")
		w.setRoot(w.A, 0)
		c := w.addContainer("c")
		w.sh(fmt.Sprintf("echo secret > %s/%s/data/f", w.A, c))
		evil := path.Join(w.dir, "evil")
		w.sh("mkdir -p " + evil)
		w.hook = func(verb string, _ dr.Workload) {
			if verb == "stop" {
				w.sh(fmt.Sprintf("mv %s %s.real && ln -s %s %s", w.B, w.B, evil, w.B))
			}
		}
		m, _ := w.start(0, sel("container", c))
		err := w.drive(m)
		it := w.items(m)[c]
		t.Logf("swap: drive err=%v item=%s code=%s detail=%s", err, it.Phase, it.ErrorCode, it.ErrorDetail)
		if entries, _ := os.ReadDir(evil); len(entries) != 0 {
			t.Errorf("SEC something was written through the swapped root: %v", entries)
		}
		if it.Phase == ItemDone || it.Phase == ItemGrace || it.Phase == ItemSwitched {
			t.Errorf("SEC the move went through a swapped root: %+v", it)
		}
		if it.ErrorCode != "root_mismatch" {
			t.Errorf("SEC swapped root refused with %q, want root_mismatch", it.ErrorCode)
		}
		if w.sh(fmt.Sprintf("cat %s/%s/data/f", w.A, c)) != "secret" {
			t.Errorf("SEC the old copy changed")
		}
		w.sh(fmt.Sprintf("rm %s && mv %s.real %s", w.B, w.B, w.B))
	})
	t.Run("bind-mount-inside-item", func(t *testing.T) {
		w := newWorld(t, "g-mnt")
		w.setRoot(w.A, 0)
		c := w.addContainer("c")
		other := path.Join(w.dir, "other")
		sub := path.Join(w.A, c, "data", "sub")
		w.sh(fmt.Sprintf("mkdir -p %s %s && echo outside > %s/outside-file", other, sub, other))
		mnt := func(args string) {
			w.sh(fmt.Sprintf("docker run --rm --name %s-nsenter --privileged --pid=host %s nsenter -t 1 -m -- %s", w.prefix, w.image, args))
		}
		mnt(fmt.Sprintf("mount --bind %s %s", other, sub))
		t.Cleanup(func() {
			if out, ok := w.shOK(fmt.Sprintf("docker run --rm --name %s-nsenter2 --privileged --pid=host %s nsenter -t 1 -m -- umount %s", w.prefix, w.image, sub)); !ok {
				t.Logf("unmount: %s", out)
			}
		})
		plan, err := w.svc.MovePlan(context.Background(), e2eEnv, MovePlanInput{ToRoot: w.B, Items: []Selection{sel("container", c)}})
		var pi PlannedWorkload
		if err == nil {
			for _, x := range plan.Items {
				if x.Name == c {
					pi = x
				}
			}
		}
		t.Logf("mount: plan err=%v item movable=%v notMovable=%q warnings=%v", err, pi.Movable, pi.NotMovable, pi.Warnings)
		refusedAtPlan := err != nil || !pi.Movable || pi.NotMovable != ""
		if !refusedAtPlan {
			m, _ := w.start(0, sel("container", c))
			derr := w.drive(m)
			it := w.items(m)[c]
			t.Logf("mount: drive err=%v item=%s code=%s detail=%s", derr, it.Phase, it.ErrorCode, it.ErrorDetail)
			if it.Phase == ItemGrace || it.Phase == ItemDone {
				t.Errorf("SEC a bind mount inside the item was moved: %+v", it)
			}
			if it.ErrorCode == "" {
				t.Errorf("SEC no refusal code for the bind mount")
			}
			w.wantBoundTo(c, w.A)
		}
		if exists(path.Join(w.B, c, "data", "sub", "outside-file")) {
			t.Errorf("SEC the mounted filesystem's content was copied")
		}
		if w.sh("cat "+other+"/outside-file") != "outside" {
			t.Errorf("SEC the mounted folder changed")
		}
	})
}

var _ = io.Discard
