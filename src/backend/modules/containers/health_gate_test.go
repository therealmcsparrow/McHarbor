// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	coredocker "github.com/therealmcsparrow/mcharbor/core/docker"
)

var (
	hgOldID = "a1a1a1a1a1a1" + strings.Repeat("0", 52)
	hgNewID = "b2b2b2b2b2b2" + strings.Repeat("0", 52)
)

// hgCtr is one container the health-gate daemon holds.
type hgCtr struct {
	ID, Name, Image string
	Running         bool
	ExitCode        int
	Health          string
	RestartCount    int
	StartPeriod     time.Duration
	Env             []string
	Labels          map[string]string
}

// hgDaemon is a stateful Docker daemon for the recreate flow: inspect, stop, rename, pull,
// create, start and remove act on its container map, so a test can read where the old and
// the new container ended up. behave changes the replacement on each of its inspects.
type hgDaemon struct {
	mu       sync.Mutex
	ctrs     map[string]*hgCtr
	behave   func(c *hgCtr, inspect int)
	inspects int
	// hang makes every inspect of the replacement block until its request is abandoned,
	// the way a wedged agent transport does.
	hang bool
}

func newHGDaemon(behave func(c *hgCtr, inspect int)) *hgDaemon {
	return &hgDaemon{
		ctrs:   map[string]*hgCtr{hgOldID: {ID: hgOldID, Name: "web", Image: "nginx:1.27", Running: true}},
		behave: behave,
	}
}

func (d *hgDaemon) find(ref string) *hgCtr {
	for _, c := range d.ctrs {
		if c.ID == ref || c.Name == ref || (len(ref) >= 12 && strings.HasPrefix(c.ID, ref)) {
			return c
		}
	}
	return nil
}

func (d *hgDaemon) doc(c *hgCtr) string {
	status := "exited"
	if c.Running {
		status = "running"
	}
	state := map[string]any{"Status": status, "Running": c.Running, "ExitCode": c.ExitCode}
	if c.Health != "" {
		state["Health"] = map[string]any{"Status": c.Health, "Log": []map[string]any{{"ExitCode": 1, "Output": "probe said no"}}}
	}
	env, labels := c.Env, c.Labels
	if env == nil {
		env = []string{}
	}
	if labels == nil {
		labels = map[string]string{}
	}
	cfg := map[string]any{"Image": c.Image, "Env": env, "Labels": labels}
	if c.StartPeriod > 0 {
		cfg["Healthcheck"] = map[string]any{"Test": []string{"CMD", "true"}, "StartPeriod": int64(c.StartPeriod)}
	}
	out, err := json.Marshal(map[string]any{
		"Id": c.ID, "Name": "/" + c.Name, "RestartCount": c.RestartCount, "State": state,
		"Config":     cfg,
		"HostConfig": map[string]any{}, "NetworkSettings": map[string]any{"Networks": map[string]any{}},
	})
	if err != nil {
		return "{}"
	}
	return string(out)
}

func (d *hgDaemon) snapshot() map[string]hgCtr {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := map[string]hgCtr{}
	for id, c := range d.ctrs {
		out[id] = *c
	}
	return out
}

func (d *hgDaemon) replacementInspects() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.inspects
}

func (d *hgDaemon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) > 0 && strings.HasPrefix(parts[0], "v1.") {
		parts = parts[1:]
	}
	if len(parts) == 2 && parts[0] == "images" && parts[1] == "create" {
		mustWrite(w, `{"status":"pulled"}`+"\n")
		return
	}
	if len(parts) < 2 || parts[0] != "containers" {
		w.WriteHeader(http.StatusNotFound)
		mustWrite(w, `{"message":"not found"}`)
		return
	}
	if parts[1] == "create" && r.Method == http.MethodPost {
		var body struct {
			Image  string
			Env    []string
			Labels map[string]string
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		d.mu.Lock()
		d.ctrs[hgNewID] = &hgCtr{ID: hgNewID, Name: r.URL.Query().Get("name"), Image: body.Image, Env: body.Env, Labels: body.Labels}
		d.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		mustWrite(w, `{"Id":"`+hgNewID+`","Warnings":[]}`)
		return
	}
	if parts[1] == "json" {
		mustWrite(w, "[]")
		return
	}
	action := ""
	if len(parts) > 2 {
		action = parts[2]
	}
	if action == "json" {
		d.mu.Lock()
		hang := d.hang && d.find(parts[1]) != nil && d.find(parts[1]).ID == hgNewID
		d.mu.Unlock()
		if hang {
			d.mu.Lock()
			d.inspects++
			d.mu.Unlock()
			<-r.Context().Done()
			return
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	c := d.find(parts[1])
	if c == nil {
		w.WriteHeader(http.StatusNotFound)
		mustWrite(w, `{"message":"No such container: `+parts[1]+`"}`)
		return
	}
	switch {
	case action == "json":
		if c.ID == hgNewID && c.Running && d.behave != nil {
			d.inspects++
			d.behave(c, d.inspects)
		}
		mustWrite(w, d.doc(c))
	case action == "stop":
		c.Running = false
		w.WriteHeader(http.StatusNoContent)
	case action == "start":
		c.Running = true
		w.WriteHeader(http.StatusNoContent)
	case action == "rename":
		name := r.URL.Query().Get("name")
		if other := d.find(name); other != nil && other.ID != c.ID {
			w.WriteHeader(http.StatusConflict)
			mustWrite(w, `{"message":"name in use"}`)
			return
		}
		c.Name = name
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodDelete:
		delete(d.ctrs, c.ID)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
		mustWrite(w, `{"message":"not found"}`)
	}
}

func newHGService(t *testing.T, d *hgDaemon) *Service {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "hg.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	cli, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	pool := coredocker.NewClientPool(database, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	pool.SetClient("envA", cli)
	return NewService(pool, database, "/app/data", nil)
}

// fastGate is the production gate shrunk to test time.
func fastGate(timeout, settle time.Duration) HealthGate {
	return HealthGate{
		Timeout: timeout, Settle: settle,
		interval: 10 * time.Millisecond, callTimeout: 100 * time.Millisecond, startMargin: 100 * time.Millisecond,
	}
}

func recreateGated(t *testing.T, d *hgDaemon, gate HealthGate) error {
	t.Helper()
	return recreateGatedCtx(t, context.Background(), d, gate)
}

func recreateGatedCtx(t *testing.T, ctx context.Context, d *hgDaemon, gate HealthGate) error {
	t.Helper()
	svc := newHGService(t, d)
	_, err := svc.RecreateWithHealthGate(ctx, "envA", "web", RecreateRequest{Image: "nginx:1.28", PullImage: true}, gate)
	return err
}

// TestHealthGateLeavesAStoppedContainerAlone: a container that was not running (a stopped
// service, a one-shot job) has no running state to protect, so the recreate behaves as before.
func TestHealthGateLeavesAStoppedContainerAlone(t *testing.T) {
	d := newHGDaemon(func(c *hgCtr, _ int) { c.Running, c.ExitCode = false, 0 })
	d.ctrs[hgOldID].Running = false
	if err := recreateGated(t, d, fastGate(2*time.Second, 50*time.Millisecond)); err != nil {
		t.Fatalf("a stopped container must not be rolled back: %v", err)
	}
	if n := d.replacementInspects(); n != 0 {
		t.Fatalf("a stopped container must not be waited on, saw %d inspects", n)
	}
	if _, ok := d.snapshot()[hgOldID]; ok {
		t.Fatal("the old container of a stopped service is removed as before")
	}
}

// TestHealthGateReportsACancelledWaitAsItsOwnOutcome: a caller that goes away is not a
// timeout; the old container still comes back.
func TestHealthGateReportsACancelledWaitAsItsOwnOutcome(t *testing.T) {
	d := newHGDaemon(func(c *hgCtr, _ int) { c.Health = "starting" })
	ctx, cancel := context.WithCancel(context.Background())
	timer := time.AfterFunc(150*time.Millisecond, cancel)
	defer timer.Stop()
	defer cancel()
	err := recreateGatedCtx(t, ctx, d, fastGate(5*time.Second, 50*time.Millisecond))
	assertRolledBack(t, d, err, HealthCancelled)
}

// TestHealthGateWaitsOutALongerStartPeriod: an image whose healthcheck declares a start period
// longer than the policy's wait gets that period plus a margin instead of an early rollback.
func TestHealthGateWaitsOutALongerStartPeriod(t *testing.T) {
	var first time.Time
	d := newHGDaemon(func(c *hgCtr, _ int) {
		if first.IsZero() {
			first = time.Now()
		}
		c.StartPeriod = 500 * time.Millisecond
		c.Health = "starting"
		if time.Since(first) > 300*time.Millisecond {
			c.Health = "healthy"
		}
	})
	if err := recreateGated(t, d, fastGate(150*time.Millisecond, 50*time.Millisecond)); err != nil {
		t.Fatalf("a container inside its declared start period must be waited for: %v", err)
	}
	assertKept(t, d)
}

// assertKept: the old container is gone and the replacement runs under the original name.
func assertKept(t *testing.T, d *hgDaemon) {
	t.Helper()
	got := d.snapshot()
	if _, ok := got[hgOldID]; ok {
		t.Fatalf("the old container must be removed once the new one is healthy: %+v", got)
	}
	n, ok := got[hgNewID]
	if !ok || n.Name != "web" || !n.Running || n.Image != "nginx:1.28" {
		t.Fatalf("the replacement must run as web on the new image: %+v", got)
	}
}

// assertRolledBack: the replacement is gone and the old container runs under its own name.
func assertRolledBack(t *testing.T, d *hgDaemon, err error, want HealthOutcome) {
	t.Helper()
	var gateErr *HealthGateError
	if !errors.As(err, &gateErr) {
		t.Fatalf("want a HealthGateError, got %v", err)
	}
	if gateErr.Result.Outcome != want || !gateErr.RolledBack() {
		t.Fatalf("want a clean rollback on %q, got %+v (restore: %v)", want, gateErr.Result, gateErr.RestoreErr)
	}
	got := d.snapshot()
	if _, ok := got[hgNewID]; ok {
		t.Fatalf("the failed replacement must be removed: %+v", got)
	}
	o, ok := got[hgOldID]
	if !ok || o.Name != "web" || !o.Running || o.Image != "nginx:1.27" {
		t.Fatalf("the old container must be back as web, running its own image: %+v", got)
	}
}

func TestHealthGateKeepsAHealthyReplacement(t *testing.T) {
	d := newHGDaemon(func(c *hgCtr, n int) {
		c.Health = "starting"
		if n >= 3 {
			c.Health = "healthy"
		}
	})
	if err := recreateGated(t, d, fastGate(2*time.Second, 50*time.Millisecond)); err != nil {
		t.Fatalf("a healthy replacement must be kept: %v", err)
	}
	assertKept(t, d)
}

func TestHealthGateRollsBackAnUnhealthyReplacement(t *testing.T) {
	d := newHGDaemon(func(c *hgCtr, n int) {
		c.Health = "starting"
		if n >= 2 {
			c.Health = "unhealthy"
		}
	})
	err := recreateGated(t, d, fastGate(2*time.Second, 50*time.Millisecond))
	assertRolledBack(t, d, err, HealthUnhealthy)
	var gateErr *HealthGateError
	if errors.As(err, &gateErr) && !strings.Contains(gateErr.Result.Detail, "probe said no") {
		t.Fatalf("the health result must carry the probe's last output, got %q", gateErr.Result.Detail)
	}
}

func TestHealthGateRollsBackWhenTheContainerExitsWithinTheSettleTime(t *testing.T) {
	d := newHGDaemon(func(c *hgCtr, n int) {
		if n >= 2 {
			c.Running, c.ExitCode = false, 1
		}
	})
	err := recreateGated(t, d, fastGate(2*time.Second, 500*time.Millisecond))
	assertRolledBack(t, d, err, HealthExited)
}

func TestHealthGateKeepsARunningContainerWithoutAHealthcheck(t *testing.T) {
	d := newHGDaemon(func(*hgCtr, int) {})
	start := time.Now()
	if err := recreateGated(t, d, fastGate(2*time.Second, 150*time.Millisecond)); err != nil {
		t.Fatalf("a container still running after the settle time must be kept: %v", err)
	}
	if time.Since(start) < 150*time.Millisecond {
		t.Fatal("a container without a healthcheck must be watched for the whole settle time")
	}
	assertKept(t, d)
}

func TestHealthGateRollsBackARestartLoop(t *testing.T) {
	d := newHGDaemon(func(c *hgCtr, n int) {
		if n >= 2 {
			c.RestartCount = 1
		}
	})
	err := recreateGated(t, d, fastGate(2*time.Second, 500*time.Millisecond))
	assertRolledBack(t, d, err, HealthRestarting)
}

func TestHealthGateRollsBackOnTimeout(t *testing.T) {
	d := newHGDaemon(func(c *hgCtr, _ int) { c.Health = "starting" })
	err := recreateGated(t, d, fastGate(300*time.Millisecond, 50*time.Millisecond))
	assertRolledBack(t, d, err, HealthTimeout)
}

// TestHealthGateBoundsEveryInspectOnAHangingTransport is the agent path: an inspect that never
// answers must not hold the gate past its timeout, and each call gives up on its own.
func TestHealthGateBoundsEveryInspectOnAHangingTransport(t *testing.T) {
	d := newHGDaemon(nil)
	d.hang = true
	start := time.Now()
	err := recreateGated(t, d, fastGate(600*time.Millisecond, 50*time.Millisecond))
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("a hanging inspect held the gate for %s", took)
	}
	d.mu.Lock()
	d.hang = false
	d.mu.Unlock()
	assertRolledBack(t, d, err, HealthTimeout)
	if n := d.replacementInspects(); n < 2 {
		t.Fatalf("each inspect must time out on its own so the gate polls again, saw %d", n)
	}
}

// TestZeroHealthGateIsAPlainRecreate is the rollback-off path: no wait, the old container goes
// at once even when the replacement would turn out unhealthy.
func TestZeroHealthGateIsAPlainRecreate(t *testing.T) {
	d := newHGDaemon(func(c *hgCtr, _ int) { c.Health = "unhealthy" })
	if err := recreateGated(t, d, HealthGate{}); err != nil {
		t.Fatalf("a zero gate must recreate as before: %v", err)
	}
	if n := d.replacementInspects(); n != 0 {
		t.Fatalf("a zero gate must not watch the replacement, saw %d inspects", n)
	}
	got := d.snapshot()
	if _, ok := got[hgOldID]; ok {
		t.Fatalf("rollback off removes the old container: %+v", got)
	}
}

func TestJudgeHealth(t *testing.T) {
	gate := HealthGate{Settle: 30 * time.Second}
	state := func(running bool, health string) *container.State {
		s := &container.State{Running: running}
		if health != "" {
			s.Health = &container.Health{Status: container.HealthStatus(health)}
		}
		return s
	}
	cases := []struct {
		name    string
		info    container.InspectResponse
		elapsed time.Duration
		want    HealthOutcome
		done    bool
	}{
		{"healthy", container.InspectResponse{State: state(true, "healthy")}, time.Second, HealthHealthy, true},
		{"unhealthy", container.InspectResponse{State: state(true, "unhealthy")}, time.Second, HealthUnhealthy, true},
		{"starting waits", container.InspectResponse{State: state(true, "starting")}, time.Minute, "", false},
		{"exited with a healthcheck", container.InspectResponse{State: state(false, "starting")}, time.Second, HealthExited, true},
		{"no healthcheck before settle", container.InspectResponse{State: state(true, "")}, 10 * time.Second, "", false},
		{"no healthcheck after settle", container.InspectResponse{State: state(true, "")}, 30 * time.Second, HealthRunning, true},
		{"restarting flag", container.InspectResponse{State: &container.State{Running: true, Restarting: true}}, time.Second, HealthRestarting, true},
		{"restart count", container.InspectResponse{State: state(true, ""), RestartCount: 2}, time.Second, HealthRestarting, true},
		{"no state yet", container.InspectResponse{}, time.Second, "", false},
	}
	for _, tc := range cases {
		got, done := judgeHealth(tc.info, tc.elapsed, gate)
		if done != tc.done || (done && got.Outcome != tc.want) {
			t.Errorf("%s: got %+v done=%v, want %q done=%v", tc.name, got, done, tc.want, tc.done)
		}
		if done && got.Healthy() != (tc.want == HealthHealthy || tc.want == HealthRunning) {
			t.Errorf("%s: Healthy() = %v", tc.name, got.Healthy())
		}
	}
}
