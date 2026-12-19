// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	shaA = "1111111111111111111111111111111111111111"
	shaB = "2222222222222222222222222222222222222222"
	shaC = "3333333333333333333333333333333333333333"
	zero = "0000000000000000000000000000000000000000"
)

type pushCommitJSON struct {
	Added    []string `json:"added"`
	Modified []string `json:"modified"`
	Removed  []string `json:"removed"`
}

func pushPayload(t *testing.T, ref, before, after string, extra map[string]any, commits ...pushCommitJSON) string {
	t.Helper()
	m := map[string]any{"ref": ref, "before": before, "after": after, "commits": commits}
	for k, v := range extra {
		m[k] = v
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func modified(paths ...string) pushCommitJSON { return pushCommitJSON{Modified: paths} }

func githubHeaders(body, secret, delivery string) http.Header {
	h := http.Header{}
	h.Set("X-GitHub-Event", "push")
	h.Set("X-Hub-Signature-256", signBody(secret, body))
	if delivery != "" {
		h.Set("X-GitHub-Delivery", delivery)
	}
	return h
}

func giteaHeaders(body, secret, delivery string) http.Header {
	h := http.Header{}
	h.Set("X-Gitea-Event", "push")
	h.Set("X-Gitea-Signature", strings.TrimPrefix(signBody(secret, body), "sha256="))
	if delivery != "" {
		h.Set("X-Gitea-Delivery", delivery)
	}
	return h
}

func gitlabHeaders(secret, delivery string) http.Header {
	h := http.Header{}
	h.Set("X-Gitlab-Event", "Push Hook")
	h.Set("X-Gitlab-Token", secret)
	if delivery != "" {
		h.Set("X-Gitlab-Event-UUID", delivery)
	}
	return h
}

// fakeRedeployer records redeploys and can hold them open to prove queueing.
type fakeRedeployer struct {
	mu      sync.Mutex
	calls   []string
	running int
	maxRun  int
	gate    chan struct{}
	err     error
	// envs records the variables each redeploy was asked to store (nil when the push left them alone).
	envs []map[string]string
	// allowed records the allow-list each redeploy was handed.
	allowed [][]string
	// stored is what StackEnv answers; self makes TargetsMcHarbor answer yes.
	stored map[string]string
	self   bool
}

func (f *fakeRedeployer) StackEnv(context.Context, string) (map[string]string, error) {
	return f.stored, nil
}

func (f *fakeRedeployer) TargetsMcHarbor(context.Context, string, string) (bool, error) {
	return f.self, nil
}

func (f *fakeRedeployer) RedeployFromGit(_ context.Context, _, name, _, compose string, env map[string]string, allowed []string) error {
	f.mu.Lock()
	f.allowed = append(f.allowed, allowed)
	f.running++
	f.maxRun = max(f.maxRun, f.running)
	f.calls = append(f.calls, name+"="+compose)
	f.envs = append(f.envs, env)
	gate, err := f.gate, f.err
	f.mu.Unlock()
	if gate != nil {
		<-gate
	}
	f.mu.Lock()
	f.running--
	f.mu.Unlock()
	return err
}

func (f *fakeRedeployer) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

type pushHarness struct {
	db  *sql.DB
	svc *Service
	red *fakeRedeployer
}

func newPushHarness(t *testing.T) *pushHarness {
	t.Helper()
	database := newTestDB(t)
	seedPipeline(t, database, "repo-1", "pipe-1", 5, 72)
	setWebhookSecret(t, database, "repo-1", "s3cret")
	svc := NewService(database, nil)
	red := &fakeRedeployer{}
	svc.AttachPushRedeployer(red)
	svc.setComposeFetcher(func(_ context.Context, req composeRequest) (string, error) {
		return "compose@" + shortSHA(req.Commit), nil
	})
	svc.setPushDiffer(func(context.Context, string, string, string, string, string) ([]string, error) {
		t.Error("the diff fallback ran unexpectedly")
		return nil, errors.New("unexpected")
	})
	svc.setPushAncestry(func(context.Context, string, string, string, string, string) (bool, error) { return false, nil })
	t.Cleanup(svc.Close)
	return &pushHarness{db: database, svc: svc, red: red}
}

func (h *pushHarness) stack(t *testing.T, name, composePath, envPath, branch string, on bool, watch ...string) {
	t.Helper()
	mustExec(t, h.db, `INSERT INTO stacks (id, name, project_path, environment_id) VALUES (?, ?, ?, 'env-1')`, "id-"+name, name, "/data/stacks/"+name)
	mustExec(t, h.db,
		`INSERT INTO gitops_stack_sources (id, stack_id, repo_id, branch, compose_path, env_path, last_commit, redeploy_on_push, watch_paths)
		 VALUES (?, ?, 'repo-1', ?, ?, ?, ?, ?, ?)`,
		"src-"+name, "id-"+name, branch, composePath, envPath, shaA, boolToInt(on), encodeStringList(watch))
}

func (h *pushHarness) receive(t *testing.T, header http.Header, body string) (*PushOutcome, error) {
	t.Helper()
	return h.svc.ReceivePush(t.Context(), PushRequest{RepoID: "repo-1", Header: header, Body: []byte(body)})
}

func (h *pushHarness) statusCounts(t *testing.T) map[string]int {
	t.Helper()
	rows, err := h.db.Query(`SELECT status FROM gitops_push_results`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			t.Log(cerr)
		}
	}()
	out := map[string]int{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out[s]++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func (h *pushHarness) results(t *testing.T) map[string]string {
	t.Helper()
	h.svc.waitBackground()
	rows, err := h.db.Query(`SELECT stack_name, status FROM gitops_push_results`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			t.Log(cerr)
		}
	}()
	out := map[string]string{}
	for rows.Next() {
		var n, s string
		if err := rows.Scan(&n, &s); err != nil {
			t.Fatal(err)
		}
		out[n] = s
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestParsePushEventPerForge(t *testing.T) {
	commits := []pushCommitJSON{{Added: []string{"a.txt"}, Modified: []string{"stacks/web/compose.yml"}, Removed: []string{"old.txt"}}}
	cases := map[string]struct {
		header http.Header
		forge  forgeKind
		id     string
	}{
		"github": {githubHeaders("{}", "x", "gh-1"), forgeGitHub, "gh-1"},
		"gitea":  {giteaHeaders("{}", "x", "gt-1"), forgeGitea, "gt-1"},
		"gitlab": {gitlabHeaders("x", "gl-1"), forgeGitLab, "gl-1"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			ev, err := parsePushEvent(c.header, []byte(pushPayload(t, "refs/heads/main", shaA, shaB, nil, commits...)))
			if err != nil {
				t.Fatal(err)
			}
			if ev.Forge != c.forge || ev.DeliveryID != c.id || ev.Branch != "main" || ev.After != shaB {
				t.Fatalf("event = %+v", ev)
			}
			want := []string{"a.txt", "stacks/web/compose.yml", "old.txt"}
			if !slices.Equal(ev.Paths, want) || ev.Truncated {
				t.Fatalf("paths = %v truncated=%v, want %v from added, modified and removed", ev.Paths, ev.Truncated, want)
			}
		})
	}
}

func TestParsePushEventTruncation(t *testing.T) {
	hdr := githubHeaders("{}", "x", "")
	many := make([]pushCommitJSON, forgeCommitCap)
	for i := range many {
		many[i] = modified(fmt.Sprintf("f%d.txt", i))
	}
	bigFiles := make([]string, forgeFileCap)
	for i := range bigFiles {
		bigFiles[i] = fmt.Sprintf("d/f%d.txt", i)
	}
	cases := map[string]struct {
		body string
		want bool
	}{
		"complete":        {pushPayload(t, "refs/heads/main", shaA, shaB, nil, modified("a")), false},
		"commit cap":      {pushPayload(t, "refs/heads/main", shaA, shaB, nil, many...), true},
		"file cap":        {pushPayload(t, "refs/heads/main", shaA, shaB, nil, modified(bigFiles...)), true},
		"gitlab total":    {pushPayload(t, "refs/heads/main", shaA, shaB, map[string]any{"total_commits_count": 25}, modified("a")), true},
		"no commit paths": {pushPayload(t, "refs/heads/main", shaA, shaB, nil), true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			ev, err := parsePushEvent(hdr, []byte(c.body))
			if err != nil {
				t.Fatal(err)
			}
			if ev.Truncated != c.want {
				t.Fatalf("Truncated = %v, want %v", ev.Truncated, c.want)
			}
		})
	}
}

func TestParsePushEventIgnoresWhatIsNotABranchPush(t *testing.T) {
	cases := map[string]struct {
		header http.Header
		body   string
	}{
		"ping":        {http.Header{"X-Github-Event": {"ping"}}, `{"zen":"x"}`},
		"tag":         {githubHeaders("", "", ""), pushPayload(t, "refs/tags/v1", shaA, shaB, nil)},
		"deletion":    {githubHeaders("", "", ""), pushPayload(t, "refs/heads/main", shaA, zero, map[string]any{"deleted": true})},
		"gitlab tag":  {http.Header{"X-Gitlab-Event": {"Tag Push Hook"}}, `{}`},
		"unknown obj": {http.Header{}, `{"object_kind":"issue","ref":"x"}`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			ev, err := parsePushEvent(c.header, []byte(c.body))
			if err != nil || ev.Ignored == "" {
				t.Fatalf("ev=%+v err=%v, want ignored", ev, err)
			}
		})
	}
	if _, err := parsePushEvent(githubHeaders("", "", ""), []byte("not json")); !errors.Is(err, ErrPushPayload) {
		t.Fatalf("garbage body = %v, want ErrPushPayload", err)
	}
}

func TestPathsAffectStack(t *testing.T) {
	src := StackSource{ComposePath: "stacks/web/compose.yml", EnvPath: "envs/web.env", WatchPaths: []string{"shared/**", "*.conf", "cfg/**/*.yml"}}
	cases := []struct {
		changed string
		want    bool
	}{
		{"stacks/web/compose.yml", true},
		{"stacks/web/nginx/site.conf", true},
		{"envs/web.env", true},
		{"stacks/other/compose.yml", false},
		{"README.md", false},
		{"shared/a/b.txt", true},
		{"top.conf", true},
		{"deep/top.conf", false},
		{"cfg/a/b/c.yml", true},
		{"cfg/x.yml", true},
	}
	for _, c := range cases {
		if got := pathsAffectStack(src, []string{c.changed}); got != c.want {
			t.Errorf("%s affects = %v, want %v", c.changed, got, c.want)
		}
	}
	if !pathsAffectStack(StackSource{ComposePath: "docker-compose.yml"}, []string{"anything/at/all"}) {
		t.Error("a compose file at the repository root watches its folder, which is the whole repository")
	}
}

func TestCleanWatchPaths(t *testing.T) {
	got, err := cleanWatchPaths([]string{" a/** ", "a/**", "", `b\c`})
	if err != nil || !slices.Equal(got, []string{"a/**", "b/c"}) {
		t.Fatalf("clean = %v, %v", got, err)
	}
	for _, bad := range []string{"/abs", "../up", "a/../b", ".git/config", strings.Repeat("x", 300)} {
		if _, err := cleanWatchPaths([]string{bad}); !errors.Is(err, ErrWatchPathInvalid) {
			t.Errorf("%q accepted", bad)
		}
	}
	tooMany := make([]string, maxWatchPaths+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("p%d", i)
	}
	if _, err := cleanWatchPaths(tooMany); !errors.Is(err, ErrWatchPathInvalid) {
		t.Error("an over-long list was accepted")
	}
}

func TestReceivePushVerifiesEachForgesSignature(t *testing.T) {
	body := pushPayload(t, "refs/heads/main", shaA, shaB, nil, modified("stacks/web/compose.yml"))
	good := map[string]http.Header{
		"github": githubHeaders(body, "s3cret", "d1"),
		"gitea":  giteaHeaders(body, "s3cret", "d2"),
		"gitlab": gitlabHeaders("s3cret", "d3"),
	}
	bad := map[string]http.Header{
		"github wrong secret": githubHeaders(body, "nope", "e1"),
		"gitea wrong secret":  giteaHeaders(body, "nope", "e2"),
		"gitlab wrong token":  gitlabHeaders("nope", "e3"),
		"github tampered":     githubHeaders(body+" ", "s3cret", "e4"),
		"unsigned": func() http.Header {
			h := http.Header{}
			h.Set("X-GitHub-Event", "push")
			return h
		}(),
	}
	for name, header := range good {
		t.Run("accepts "+name, func(t *testing.T) {
			h := newPushHarness(t)
			h.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
			if _, err := h.receive(t, header, body); err != nil {
				t.Fatalf("%s delivery refused: %v", name, err)
			}
			if got := h.results(t); got["web"] != resultOK {
				t.Fatalf("results = %v, want web succeeded", got)
			}
		})
	}
	for name, header := range bad {
		t.Run("refuses "+name, func(t *testing.T) {
			h := newPushHarness(t)
			h.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
			if _, err := h.receive(t, header, body); !errors.Is(err, ErrWebhookSignatureInvalid) {
				t.Fatalf("err = %v, want ErrWebhookSignatureInvalid", err)
			}
			if n := countRows(t, h.db, `SELECT COUNT(*) FROM gitops_push_deliveries`); n != 0 {
				t.Fatalf("a refused delivery was recorded (%d rows)", n)
			}
			if got := h.red.called(); len(got) != 0 {
				t.Fatalf("a refused delivery redeployed %v", got)
			}
		})
	}
	t.Run("refuses a repository without a secret and an unknown one alike", func(t *testing.T) {
		h := newPushHarness(t)
		setWebhookSecret(t, h.db, "repo-1", "")
		if _, err := h.receive(t, githubHeaders(body, "", ""), body); !errors.Is(err, ErrWebhookSecretMissing) {
			t.Fatalf("no secret = %v", err)
		}
		_, err := h.svc.ReceivePush(t.Context(), PushRequest{RepoID: "ghost", Header: githubHeaders(body, "s3cret", ""), Body: []byte(body)})
		if !errors.Is(err, ErrWebhookSignatureInvalid) {
			t.Fatalf("unknown repository = %v, want the same refusal as a bad signature", err)
		}
	})
}

func TestReceivePushRefusesAReplayedDelivery(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	body := pushPayload(t, "refs/heads/main", shaA, shaB, nil, modified("stacks/web/compose.yml"))
	if _, err := h.receive(t, githubHeaders(body, "s3cret", "same-id"), body); err != nil {
		t.Fatal(err)
	}
	if _, err := h.receive(t, githubHeaders(body, "s3cret", "same-id"), body); !errors.Is(err, ErrPushReplay) {
		t.Fatalf("replay = %v, want ErrPushReplay", err)
	}
	h.results(t)
	if got := h.red.called(); len(got) != 1 {
		t.Fatalf("the replay redeployed again: %v", got)
	}
	// The same push under a new delivery id (a captured body re-sent, a forge's redelivery) is refused too.
	if _, err := h.receive(t, githubHeaders(body, "s3cret", "another-id"), body); !errors.Is(err, ErrPushReplay) {
		t.Fatalf("same ref and commit under a new id = %v, want ErrPushReplay", err)
	}
	if _, err := h.receive(t, githubHeaders(body, "s3cret", ""), body); !errors.Is(err, ErrPushReplay) {
		t.Fatalf("same ref and commit with no id = %v, want ErrPushReplay", err)
	}
	h.results(t)
	if got := h.red.called(); len(got) != 1 {
		t.Fatalf("a content replay redeployed again: %v", got)
	}
	// A different commit on the same ref is a new push.
	next := pushPayload(t, "refs/heads/main", shaB, shaC, nil, modified("stacks/web/compose.yml"))
	if _, err := h.receive(t, githubHeaders(next, "s3cret", ""), next); err != nil {
		t.Fatalf("a new commit: %v", err)
	}
	// Another repository may reuse the id.
	mustExec(t, h.db, `INSERT INTO git_repos (id, name, url, branch, auth_type, webhook_secret) VALUES ('repo-2', 'two', 'https://github.com/acme/two', 'main', 'none', 's3cret')`)
	if _, err := h.svc.ReceivePush(t.Context(), PushRequest{RepoID: "repo-2", Header: githubHeaders(body, "s3cret", "same-id"), Body: []byte(body)}); err != nil {
		t.Fatalf("same id on another repository: %v", err)
	}
}

func TestReceivePushFallsBackWhenPathsCannotBeTrusted(t *testing.T) {
	many := make([]pushCommitJSON, forgeCommitCap)
	for i := range many {
		many[i] = modified("x.txt")
	}
	cases := []struct {
		name     string
		body     string
		diff     []string
		diffErr  error
		wantMode string
		wantDiff bool
		wantWeb  bool
		wantDb   bool
		wantNote string
	}{
		{name: "truncated payload diffs before..after", body: pushPayload(t, "refs/heads/main", shaA, shaB, nil, many...),
			diff: []string{"stacks/web/compose.yml"}, wantMode: changeModeDiff, wantDiff: true, wantWeb: true},
		{name: "a diff names only other files", body: pushPayload(t, "refs/heads/main", shaA, shaB, nil, many...),
			diff: []string{"docs/readme.md"}, wantMode: changeModeDiff, wantDiff: true},
		{name: "a failed diff treats every opted-in stack as changed", body: pushPayload(t, "refs/heads/main", shaA, shaB, nil, many...),
			diffErr: errors.New("fetch refused"), wantMode: changeModeAll, wantDiff: true, wantWeb: true, wantDb: true, wantNote: noteDiffFailed},
		{name: "force push", body: pushPayload(t, "refs/heads/main", shaA, shaB, map[string]any{"forced": true}, modified("docs/x.md")),
			wantMode: changeModeAll, wantWeb: true, wantDb: true, wantNote: noteForcePush},
		{name: "unknown before", body: pushPayload(t, "refs/heads/main", zero, shaB, nil, modified("docs/x.md")),
			wantMode: changeModeAll, wantWeb: true, wantDb: true, wantNote: noteUnknownBefore},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newPushHarness(t)
			h.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
			h.stack(t, "db", "stacks/db/compose.yml", "", "main", true)
			diffed := false
			h.svc.setPushDiffer(func(_ context.Context, repo, branch, before, after, _ string) ([]string, error) {
				diffed = true
				if repo != "repo-1" || branch != "main" || before != shaA || after != shaB {
					t.Errorf("diff args = %s %s %s %s", repo, branch, before, after)
				}
				return c.diff, c.diffErr
			})
			out, err := h.receive(t, githubHeaders(c.body, "s3cret", ""), c.body)
			if err != nil {
				t.Fatal(err)
			}
			res := h.results(t)
			var mode string
			if err := h.db.QueryRow(`SELECT mode FROM gitops_push_deliveries LIMIT 1`).Scan(&mode); err != nil {
				t.Fatal(err)
			}
			if mode != c.wantMode || diffed != c.wantDiff || out.Pending != c.wantDiff {
				t.Fatalf("mode=%s diffed=%v pending=%v, want %s/%v", mode, diffed, out.Pending, c.wantMode, c.wantDiff)
			}
			if (res["web"] == resultOK) != c.wantWeb || (res["db"] == resultOK) != c.wantDb {
				t.Fatalf("results = %v, want web=%v db=%v", res, c.wantWeb, c.wantDb)
			}
			var note string
			if err := h.db.QueryRow(`SELECT note FROM gitops_push_deliveries LIMIT 1`).Scan(&note); err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(note, c.wantNote) {
				t.Fatalf("note = %q, want prefix %q", note, c.wantNote)
			}
		})
	}
}

func TestReceivePushMatchesBranchOptInAndFiles(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	h.stack(t, "web-env", "stacks/webenv/compose.yml", "envs/web.env", "main", true)
	h.stack(t, "watcher", "stacks/watch/compose.yml", "", "main", true, "shared/**")
	h.stack(t, "optout", "stacks/web/compose.yml", "", "main", false)
	h.stack(t, "other-branch", "stacks/web/compose.yml", "", "dev", true)
	h.stack(t, "elsewhere", "stacks/zzz/compose.yml", "", "main", true)
	body := pushPayload(t, "refs/heads/main", shaA, shaB, nil,
		modified("stacks/web/nginx.conf"), modified("envs/web.env"), modified("shared/lib/x.txt"))
	out, err := h.receive(t, githubHeaders(body, "s3cret", ""), body)
	if err != nil {
		t.Fatal(err)
	}
	res := h.results(t)
	want := map[string]string{"web": resultOK, "web-env": resultOK, "watcher": resultOK}
	if fmt.Sprint(res) != fmt.Sprint(want) {
		t.Fatalf("results = %v, want exactly %v (opt-out, other branch and unrelated files left alone)", res, want)
	}
	if len(out.Stacks) != 3 || out.Status != pushAccepted {
		t.Fatalf("outcome = %+v", out)
	}
	for _, call := range h.red.called() {
		if !strings.HasSuffix(call, "=compose@22222222") {
			t.Errorf("redeploy %q did not use the compose file of the pushed commit", call)
		}
	}
	var last string
	if err := h.db.QueryRow(`SELECT last_commit FROM gitops_stack_sources WHERE id = 'src-web'`).Scan(&last); err != nil || last != shaB {
		t.Fatalf("recorded commit = %q, %v; want the pushed one so a writeback is not refused as a moved remote", last, err)
	}
}

func TestReceivePushRecordsNoMatchAndIgnoredDeliveries(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	body := pushPayload(t, "refs/heads/main", shaA, shaB, nil, modified("README.md"))
	out, err := h.receive(t, githubHeaders(body, "s3cret", ""), body)
	if err != nil || out.Status != pushNoMatch || len(out.Stacks) != 0 {
		t.Fatalf("out=%+v err=%v, want no_match", out, err)
	}
	tag := pushPayload(t, "refs/tags/v1", shaA, shaB, nil)
	if out, err := h.receive(t, githubHeaders(tag, "s3cret", ""), tag); err != nil || out.Status != pushIgnored {
		t.Fatalf("tag out=%+v err=%v, want ignored", out, err)
	}
	if got := h.red.called(); len(got) != 0 {
		t.Fatalf("redeployed %v", got)
	}
}

func TestReceivePushRedeploysEachStackOnce(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "stacks/web/.env", "main", true, "stacks/**")
	body := pushPayload(t, "refs/heads/main", shaA, shaB, nil,
		modified("stacks/web/compose.yml"), modified("stacks/web/compose.yml", "stacks/web/.env"), modified("stacks/web/x"))
	if _, err := h.receive(t, githubHeaders(body, "s3cret", ""), body); err != nil {
		t.Fatal(err)
	}
	h.results(t)
	if got := h.red.called(); len(got) != 1 {
		t.Fatalf("redeploys = %v, want exactly one for several matching commits", got)
	}
	if n := countRows(t, h.db, `SELECT COUNT(*) FROM gitops_push_results`); n != 1 {
		t.Fatalf("%d result rows, want 1", n)
	}
}

func TestReceivePushQueuesBehindARunningRedeploy(t *testing.T) {
	h := newPushHarness(t)
	h.red.gate = make(chan struct{})
	var release sync.Once
	t.Cleanup(func() { release.Do(func() { close(h.red.gate) }) }) // a failing run must not leave redeploys blocked
	h.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	push := func(after string) {
		t.Helper()
		body := pushPayload(t, "refs/heads/main", shaA, after, nil, modified("stacks/web/compose.yml"))
		if _, err := h.receive(t, githubHeaders(body, "s3cret", ""), body); err != nil {
			t.Fatal(err)
		}
	}
	push(shaB)
	waitFor(t, func() bool { return len(h.red.called()) == 1 })
	push(shaC) // queued behind the first
	push(strings.Repeat("4", 40))
	push(strings.Repeat("5", 40)) // replaces the previous queued one
	if got := h.red.called(); len(got) != 1 {
		t.Fatalf("a running redeploy was duplicated: %v", got)
	}
	statuses := h.statusCounts(t)
	if statuses[resultRunning] != 1 || statuses[resultQueued] != 1 || statuses[resultSuperset] != 2 {
		t.Fatalf("statuses = %v, want 1 running, 1 queued, 2 superseded", statuses)
	}
	release.Do(func() { close(h.red.gate) })
	res := h.results(t)
	calls := h.red.called()
	if len(calls) != 2 || h.red.maxRun != 1 || !strings.HasSuffix(calls[1], "=compose@55555555") {
		t.Fatalf("calls=%v maxConcurrent=%d, want the first and then only the newest push, never two at once", calls, h.red.maxRun)
	}
	if res["web"] == "" {
		t.Fatal("no result recorded")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestPushRedeployRecordsFailuresAndHonoursTheOptOutWhileQueued(t *testing.T) {
	h := newPushHarness(t)
	h.red.err = errors.New("stack lives in another environment")
	h.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	body := pushPayload(t, "refs/heads/main", shaA, shaB, nil, modified("stacks/web/compose.yml"))
	if _, err := h.receive(t, githubHeaders(body, "s3cret", ""), body); err != nil {
		t.Fatal(err)
	}
	h.results(t)
	var status, msg string
	if err := h.db.QueryRow(`SELECT status, message FROM gitops_push_results`).Scan(&status, &msg); err != nil {
		t.Fatal(err)
	}
	if status != resultFailed || !strings.Contains(msg, "another environment") {
		t.Fatalf("status=%s message=%q, want the failure kept verbatim", status, msg)
	}
	var last string
	if err := h.db.QueryRow(`SELECT last_commit FROM gitops_stack_sources`).Scan(&last); err != nil || last != shaA {
		t.Fatalf("a failed redeploy moved the recorded commit to %q", last)
	}

	// Switched off between queueing and running: skipped, not deployed.
	mustExec(t, h.db, `UPDATE gitops_stack_sources SET redeploy_on_push = 0`)
	h.red.err = nil
	before := len(h.red.called())
	h.svc.runPush(t.Context(), pushJob{resultID: "r-x", src: StackSource{StackID: "id-web"}})
	if len(h.red.called()) != before {
		t.Fatal("an opted-out stack was redeployed")
	}
}

func TestListPushDeliveriesIsTheLastFiftyNewestFirst(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	for i := range 55 {
		ts := time.Date(2026, 12, 18, 10, 0, i, 0, time.UTC).Format(time.RFC3339)
		id := fmt.Sprintf("d%02d", i)
		mustExec(t, h.db, `INSERT INTO gitops_push_deliveries (id, repo_id, delivery_id, branch, after_sha, status, received_at) VALUES (?, 'repo-1', ?, 'main', ?, 'accepted', ?)`, id, id, fmt.Sprintf("%040d", i), ts)
	}
	mustExec(t, h.db, `INSERT INTO gitops_push_results (id, delivery_id, stack_id, stack_name, status, message) VALUES ('r1', 'd54', 'id-web', 'web', 'failed', 'compose said no')`)
	mustExec(t, h.db, `INSERT INTO gitops_push_results (id, delivery_id, stack_id, stack_name, status) VALUES ('r2', 'd02', 'id-web', 'web', 'succeeded')`)
	got, err := h.svc.ListPushDeliveries(t.Context(), "repo-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 50 || got[0].ID != "d54" || got[49].ID != "d05" {
		t.Fatalf("listed %d, first %s last %s; want 50, d54 .. d05", len(got), got[0].ID, got[len(got)-1].ID)
	}
	if len(got[0].Results) != 1 || got[0].Results[0].Message != "compose said no" || got[0].Results[0].Status != "failed" {
		t.Fatalf("results = %+v", got[0].Results)
	}
	for _, d := range got {
		if d.ID == "d02" {
			t.Fatal("a delivery past the fiftieth was listed")
		}
	}
}

func TestSetStackSourceKeepsPushSettingsWhenOmittedAndValidatesPaths(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "", "main", true, "a/**")
	h.svc.AttachWritebackDeps(&fakeWritebackDeps{stackID: "id-web"})
	in := StackSourceInput{RepoID: "repo-1", Branch: "main", ComposePath: "stacks/web/compose.yml"}
	src, err := h.svc.SetStackSource(t.Context(), "web", "u1", in)
	if err != nil || !src.RedeployOnPush || !slices.Equal(src.WatchPaths, []string{"a/**"}) {
		t.Fatalf("src=%+v err=%v, want the opt-in and paths kept when the input omits them", src, err)
	}
	off, paths := false, []string{"b/*.yml"}
	in.RedeployOnPush, in.WatchPaths = &off, &paths
	src, err = h.svc.SetStackSource(t.Context(), "web", "u1", in)
	if err != nil || src.RedeployOnPush || !slices.Equal(src.WatchPaths, paths) {
		t.Fatalf("src=%+v err=%v, want it switched off with new paths", src, err)
	}
	bad := []string{"../x"}
	in.WatchPaths = &bad
	if _, err := h.svc.SetStackSource(t.Context(), "web", "u1", in); !errors.Is(err, ErrWritebackInvalid) {
		t.Fatalf("bad path = %v, want ErrWritebackInvalid", err)
	}
}

func TestDiffCommitsAtListsTheChangedPaths(t *testing.T) {
	bare, first := bareRemote(t)
	second := pushChange(t, bare, first, "other/readme.md", "hi", "second")
	got, err := diffCommitsAt(t.Context(), t.TempDir()+"/scratch", bare, nil, wbBranch, first, second, defaultCheckoutLimits())
	if err != nil {
		t.Skipf("local git transport unavailable here: %v", err)
	}
	if !slices.Equal(got, []string{"other/readme.md"}) {
		t.Fatalf("diff = %v, want only the file the second commit added", got)
	}
	if _, err := diffCommitsAt(t.Context(), t.TempDir()+"/x", bare, nil, wbBranch, "main", second, defaultCheckoutLimits()); err == nil {
		t.Fatal("a non-SHA commit was accepted")
	}
}
