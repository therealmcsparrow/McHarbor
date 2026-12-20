// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// TestDeployOutputReadsFromAnyOffsetAndReportsDroppedBytes: a reader resumes at the offset it
// stopped at, an offset before the oldest kept byte resumes there and says bytes were dropped, and
// the end is reported only once the reader has every byte.
func TestDeployOutputReadsFromAnyOffsetAndReportsDroppedBytes(t *testing.T) {
	o := newDeployOutput()
	o.add([]byte("line one\n"))
	o.add([]byte("line two\n"))
	if s := o.read(0); string(s.Data) != "line one\nline two\n" || s.Offset != 0 || s.Next != 18 || s.Truncated || s.Done {
		t.Fatalf("read(0) = %+v", s)
	}
	if s := o.read(9); string(s.Data) != "line two\n" || s.Next != 18 {
		t.Fatalf("resume at 9 = %q next %d", s.Data, s.Next)
	}
	if s := o.read(500); len(s.Data) != 0 || s.Offset != 18 {
		t.Fatalf("an offset past the end resumes at the end: %+v", s)
	}
	o.close()
	if s := o.read(9); !s.Done || string(s.Data) != "line two\n" {
		t.Fatalf("a closed output still hands over the rest, then ends: %+v", s)
	}

	big := newDeployOutput()
	line := strings.Repeat("é", 1000) + "\n" // two-byte runes, so a cut can land mid-rune
	for range (deployOutputCap / len(line)) + 50 {
		big.add([]byte(line))
	}
	s := big.read(0)
	if !s.Truncated || s.Offset == 0 {
		t.Fatalf("an offset before the kept bytes must resume at them and say so: offset %d truncated %v", s.Offset, s.Truncated)
	}
	if len(s.Data) > deployOutputChunk {
		t.Fatalf("one read returns at most a chunk: %d", len(s.Data))
	}
	if !strings.HasPrefix(string(s.Data), "é") || strings.ContainsRune(string(s.Data), '\uFFFD') {
		t.Fatalf("dropping and chunking must keep whole runes: %q", s.Data[:8])
	}
}

// TestScrubWriterRedactsASecretSplitAcrossWrites: compose output reaches viewers line by line, so
// a secret split over two writes is still replaced.
func TestScrubWriterRedactsASecretSplitAcrossWrites(t *testing.T) {
	out := newDeployOutput()
	w := &lockedWriter{w: &scrubWriter{dst: out, secrets: map[string]string{"DB_PASSWORD": "hunter2-very-secret"}}}
	if _, err := w.Write([]byte("connecting with hunter2-ve")); err != nil {
		t.Fatal(err)
	}
	if got := string(out.read(0).Data); got != "" {
		t.Fatalf("a partial line must wait for its end: %q", got)
	}
	w.writeString("ry-secret now\nnext")
	if !w.flush() {
		t.Fatal("flush must report that output was written")
	}
	got := string(out.read(0).Data)
	if strings.Contains(got, "hunter2") || !strings.Contains(got, composeRedaction) || !strings.HasSuffix(got, "next\n") {
		t.Fatalf("scrubbed output = %q", got)
	}
}

// TestDeployOutputStreamKeepsOrderAndResumesAtAnOffset follows a deploy while it writes: the
// chunks arrive in order, every event id is the offset to resume at, and a follower that
// reconnects at one of them gets exactly the rest.
func TestDeployOutputStreamKeepsOrderAndResumesAtAnOffset(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	run := newDeployRun("dep1", mustStackID(t, h.svc, "web"), "web", "envBBB", "up", deployDeploying)
	h.hub.addRun(run)

	var want bytes.Buffer
	go func() {
		for i := range 200 {
			line := fmt.Sprintf("step %03d\n", i)
			run.out.add([]byte(line))
			if i%50 == 0 {
				time.Sleep(5 * time.Millisecond)
			}
		}
		run.finish(deploySucceeded)
	}()
	for i := range 200 {
		fmt.Fprintf(&want, "step %03d\n", i)
	}

	var got bytes.Buffer
	var ids []int64
	found, held, err := h.svc.StreamDeployOutput(context.Background(), "web", "dep1", 0, func(c DeployOutputChunk) error {
		if c.Offset != int64(got.Len()) {
			return fmt.Errorf("chunk at %d after %d bytes: out of order", c.Offset, got.Len())
		}
		got.WriteString(c.Data)
		ids = append(ids, c.Next)
		if c.Done && c.State.Status != deploySucceeded {
			return fmt.Errorf("the end carries the final status, got %q", c.State.Status)
		}
		return nil
	}, func() error { return nil })
	if err != nil || !found || !held {
		t.Fatalf("stream: found %v held %v err %v", found, held, err)
	}
	if got.String() != want.String() {
		t.Fatalf("streamed output differs from what was written:\n%s", got.String())
	}

	resumeAt := ids[len(ids)/2]
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/stacks/web/deploys/dep1/output/stream", nil)
	req.Header.Set("Last-Event-ID", fmt.Sprint(resumeAt))
	h.routes(t).ServeHTTP(rec, req.WithContext(asUser(req.Context())))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "event: end") {
		t.Fatalf("resume: %d %s", rec.Code, body)
	}
	if !strings.Contains(body, fmt.Sprintf(`"offset":%d`, resumeAt)) || strings.Contains(body, `"offset":0,`) {
		t.Fatalf("a reconnect must resume at Last-Event-ID %d: %s", resumeAt, body)
	}
}

// routes mounts the deploy-run routes without gates, for tests of the handlers alone.
func (h *deployHarness) routes(t *testing.T) http.Handler {
	t.Helper()
	hd := h.handlerDeps()
	r := chi.NewRouter()
	r.Get("/stacks/{name}/deploys/{deployId}/output", hd.HandleDeployOutput)
	r.Get("/stacks/{name}/deploys/{deployId}/output/stream", hd.HandleDeployOutputStream)
	r.Post("/stacks/{name}/deploys/{deployId}/cancel", hd.HandleCancelDeploy)
	return r
}

func mustStackID(t *testing.T, svc *Service, name string) string {
	t.Helper()
	var id string
	if err := svc.db.QueryRow("SELECT id FROM stacks WHERE name = ?", name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// startBlockedUp runs an up whose compose writes a line and then blocks until release closes,
// and returns the running deploy's id and the channel its result arrives on.
func startBlockedUp(t *testing.T, h *deployHarness, release chan struct{}) (string, chan *ComposeResult) {
	t.Helper()
	started := make(chan struct{})
	var once sync.Once
	h.svc.composeRunner = func(cmd *exec.Cmd) error {
		if _, err := cmd.Stdout.Write([]byte("Pulling web ...\n")); err != nil {
			return err
		}
		once.Do(func() { close(started) })
		<-release
		return errors.New("signal: terminated")
	}
	done := make(chan *ComposeResult, 1)
	go func() { done <- h.svc.Up(asUser(context.Background()), "web") }()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("compose never started")
	}
	return mustHistory(t, h.svc, "web")[0].ID, done
}

// TestCancelEndsTheDeployAsCancelledAndReleasesTheStack: a cancel ends the running deploy with
// its own status and code, writes who cancelled it into the output and the history row, and
// leaves the stack free, so a scale or the next deploy is not refused as in progress.
func TestCancelEndsTheDeployAsCancelledAndReleasesTheStack(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	release := make(chan struct{})
	id, done := startBlockedUp(t, h, release)

	if h.hub.beginScale(mustStackID(t, h.svc, "web")) {
		t.Fatal("a scale must be refused while the deploy runs")
	}
	state, found, err := h.svc.CancelDeploy(context.Background(), "web", id, "ada")
	if err != nil || !found || !state.Cancelled || state.CancelledBy != "ada" {
		t.Fatalf("cancel: %+v found %v err %v", state, found, err)
	}
	if _, _, err := h.svc.CancelDeploy(context.Background(), "web", id, "bob"); !errors.Is(err, ErrDeployNotRunning) {
		t.Fatalf("a second cancel must say the deploy is not running: %v", err)
	}
	close(release)
	res := <-done
	if res.Success || res.HookRefusal == nil || res.HookRefusal.Code != ErrStackDeployCancelled {
		t.Fatalf("result = %+v", res)
	}
	rec := mustHistory(t, h.svc, "web")[0]
	if rec.Status != deployCancelled || rec.ErrorCode != string(ErrStackDeployCancelled) || !strings.Contains(rec.ErrorDetail, "ada") || rec.FinishedAt == "" {
		t.Fatalf("history row = %+v", rec)
	}
	chunk, _, err := h.svc.DeployOutput(context.Background(), "web", id, 0)
	if err != nil || chunk == nil || !chunk.Done || chunk.State.Status != deployCancelled {
		t.Fatalf("output after the cancel: %+v %v", chunk, err)
	}
	for _, want := range []string{"[mcharbor] docker compose up -d", "Pulling web", "cancel requested by ada", "deploy cancelled"} {
		if !strings.Contains(chunk.Data, want) {
			t.Fatalf("output lacks %q:\n%s", want, chunk.Data)
		}
	}
	stackID := mustStackID(t, h.svc, "web")
	if !h.hub.beginScale(stackID) {
		t.Fatal("the cancelled deploy still holds the stack")
	}
	h.hub.endScale(stackID)
	if _, _, err := h.svc.CancelDeploy(context.Background(), "web", id, "ada"); !errors.Is(err, ErrDeployNotRunning) {
		t.Fatalf("a finished deploy cannot be cancelled: %v", err)
	}
}

// TestCancelOfAnotherStacksDeployIsRefused: a deploy id is only reachable through its own stack,
// so a grant on one stack never cancels or reads another's deploy.
func TestCancelOfAnotherStacksDeployIsRefused(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	h.stack(t, "db")
	release := make(chan struct{})
	defer close(release)
	id, _ := startBlockedUp(t, h, release)
	if _, found, err := h.svc.CancelDeploy(context.Background(), "db", id, "ada"); !found || !errors.Is(err, ErrDeployNotRunning) {
		t.Fatalf("cancel through another stack: found %v err %v", found, err)
	}
	if chunk, found, err := h.svc.DeployOutput(context.Background(), "db", id, 0); chunk != nil || !found || err != nil {
		t.Fatalf("output through another stack: %+v %v %v", chunk, found, err)
	}
	if _, found, err := h.svc.CancelDeploy(context.Background(), "nope", id, "ada"); found || err != nil {
		t.Fatalf("an unknown stack is not found: found %v err %v", found, err)
	}
}

// TestDeployRoutesAreGatedByTheStackKeys runs the real RBAC gates: reading a deploy's output needs
// stacks.view on the stack, and cancelling it needs stacks.manage, the key that starts one.
func TestDeployRoutesAreGatedByTheStackKeys(t *testing.T) {
	svc := newListTestService(t)
	for _, u := range []string{"u-view", "u-manage"} {
		if _, err := svc.db.Exec(`INSERT INTO users (id, username, password_hash) VALUES (?, ?, 'x')`, u, u); err != nil {
			t.Fatal(err)
		}
	}
	for id, perms := range map[string]string{"role-view": `["stacks.view"]`, "role-manage": `["stacks.view","stacks.manage"]`} {
		if _, err := svc.db.Exec(`INSERT INTO roles (id, name, permissions) VALUES (?, ?, ?)`, id, id, perms); err != nil {
			t.Fatal(err)
		}
	}
	for user, role := range map[string]string{"u-view": "role-view", "u-manage": "role-manage"} {
		if _, err := svc.db.Exec(`INSERT INTO user_roles (id, user_id, role_id) VALUES (?, ?, ?)`, "ur-"+user, user, role); err != nil {
			t.Fatal(err)
		}
	}
	rb := rbac.NewService(svc.db)
	ok := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }
	r := chi.NewRouter()
	r.With(rbac.RequireStackPermission(rb, rbac.PermStacksView, "name")).Get("/stacks/{name}/deploys/{deployId}/output", ok)
	r.With(rbac.RequireStackPermission(rb, rbac.PermStacksManage, "name")).Post("/stacks/{name}/deploys/{deployId}/cancel", ok)
	cases := []struct {
		user, method, path string
		want               int
	}{
		{"u-view", http.MethodGet, "/stacks/web/deploys/d1/output", http.StatusNoContent},
		{"u-view", http.MethodPost, "/stacks/web/deploys/d1/cancel", http.StatusForbidden},
		{"u-manage", http.MethodPost, "/stacks/web/deploys/d1/cancel", http.StatusNoContent},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(c.method, c.path, nil).WithContext(
			context.WithValue(context.Background(), auth.UserContextKey, &auth.User{ID: c.user, Username: c.user}))
		r.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s %s %s: status %d, want %d", c.user, c.method, c.path, rec.Code, c.want)
		}
	}
	assertRouteGate(t, "/deploys/{deployId}/cancel", "PermStacksManage")
	assertRouteGate(t, "/deploys/{deployId}/output", "PermStacksView")
	assertRouteGate(t, "/deploys/{deployId}/output/stream", "PermStacksView")
}

// TestCancelHandlerAuditsAndAnswersNotRunning: the cancel route writes an audit row and answers
// 409 with its code for a deploy this server is not running.
func TestCancelHandlerAuditsAndAnswersNotRunning(t *testing.T) {
	h := newDeployHarness(t)
	h.stack(t, "web")
	release := make(chan struct{})
	id, done := startBlockedUp(t, h, release)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/stacks/web/deploys/"+id+"/cancel", nil)
	h.routes(t).ServeHTTP(rec, req.WithContext(asUser(req.Context())))
	if rec.Code != http.StatusOK || decode(t, rec).Code != string(MsgStackDeployCancelRequested) {
		t.Fatalf("cancel: %d %s", rec.Code, rec.Body.String())
	}
	close(release)
	<-done
	var n int
	if err := h.svc.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'deploy_cancel' AND entity_name = 'web'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit rows = %d (%v)", n, err)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/stacks/web/deploys/"+id+"/cancel", nil)
	h.routes(t).ServeHTTP(rec, req.WithContext(asUser(req.Context())))
	if rec.Code != http.StatusConflict || decode(t, rec).Code != string(ErrStackDeployNotRunning) {
		t.Fatalf("second cancel: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/stacks/web/deploys/unknown/output", nil)
	h.routes(t).ServeHTTP(rec, req.WithContext(asUser(req.Context())))
	if rec.Code != http.StatusNotFound || decode(t, rec).Code != string(ErrStackDeployOutputGone) {
		t.Fatalf("unknown deploy output: %d %s", rec.Code, rec.Body.String())
	}
}

// TestFinishedRunsArePrunedByAgeAndCount keeps the registry bounded.
func TestFinishedRunsArePrunedByAgeAndCount(t *testing.T) {
	hub := NewDeployHub()
	running := newDeployRun("live", "s", "web", "", "up", deployDeploying)
	hub.addRun(running)
	old := newDeployRun("old", "s", "web", "", "up", deployDeploying)
	old.finish(deploySucceeded)
	old.finished = time.Now().Add(-2 * deployRunRetention)
	hub.addRun(old)
	for i := range deployRunsKept + 5 {
		r := newDeployRun(fmt.Sprintf("r%d", i), "s", "web", "", "up", deployDeploying)
		r.finish(deploySucceeded)
		hub.addRun(r)
	}
	if hub.lookupRun("old") != nil {
		t.Fatal("a run past its retention must be forgotten")
	}
	if hub.lookupRun("live") == nil {
		t.Fatal("a running deploy is never pruned")
	}
	if n := len(hub.runs); n != deployRunsKept+1 {
		t.Fatalf("kept %d runs, want %d finished plus the running one", n, deployRunsKept)
	}
}

func (h *deployHarness) handlerDeps() *Handler {
	return &Handler{
		app:     &router.AppDeps{Logger: slog.New(slog.DiscardHandler), AuditLog: audit.NewLogger(h.svc.db, "test-secret")},
		service: h.svc,
	}
}

// assertRouteGate checks the route table itself: the line mounting exactly path carries key.
func assertRouteGate(t *testing.T, path, key string) {
	t.Helper()
	src, err := os.ReadFile("routes.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(src), "\n") {
		if strings.Contains(line, `"`+path+`"`) {
			if !strings.Contains(line, "rbac."+key) {
				t.Fatalf("route %s is not gated by %s: %s", path, key, strings.TrimSpace(line))
			}
			return
		}
	}
	t.Fatalf("route %s is not mounted", path)
}
