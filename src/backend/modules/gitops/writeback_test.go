// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	gogitclient "github.com/go-git/go-git/v5/plumbing/transport"

	"github.com/therealmcsparrow/mcharbor/core/envredact"
)

const wbBranch = "master"

// fakeWritebackDeps stands in for the stacks and git modules.
type fakeWritebackDeps struct {
	mu      sync.Mutex
	stackID string
	compose string
	env     map[string]string
	url     string
	token   string
}

func (f *fakeWritebackDeps) StackIdentity(_ context.Context, name string) (string, string, error) {
	if name != "web" {
		return "", "", nil
	}
	return f.stackID, "", nil
}

func (f *fakeWritebackDeps) ComposeContent(context.Context, string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.compose, nil
}

func (f *fakeWritebackDeps) EnvVars(context.Context, string) (map[string]string, error) {
	return f.env, nil
}

func (f *fakeWritebackDeps) RemoteAccess(context.Context, string) (string, gogitclient.AuthMethod, string, error) {
	return f.url, nil, f.token, nil
}

// bareRemote creates a bare repository with one commit on master holding
// deploy/compose.yml, standing in for the forge.
func bareRemote(t *testing.T) (string, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("the git binary is needed for go-git's local file transport")
	}
	bare := t.TempDir()
	if _, err := gogit.PlainInit(bare, true); err != nil {
		t.Fatal(err)
	}
	sha := pushChange(t, bare, "", "deploy/compose.yml", "services:\n  web:\n    image: nginx:1\n", "initial")
	return bare, sha
}

// pushChange commits one file onto master of bare from a fresh clone, as a
// colleague pushing to the same branch would. from empty means the first commit.
func pushChange(t *testing.T, bare, from, path, content, msg string) string {
	t.Helper()
	work := t.TempDir()
	var repo *gogit.Repository
	var err error
	if from == "" {
		repo, err = gogit.PlainInit(work, false)
		if err == nil {
			_, err = repo.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{bare}})
		}
	} else {
		repo, err = gogit.PlainClone(work, false, &gogit.CloneOptions{URL: bare, ReferenceName: plumbing.NewBranchReferenceName(wbBranch)})
	}
	if err != nil {
		t.Fatal(err)
	}
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(work, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := wt.Add(path); err != nil {
		t.Fatal(err)
	}
	hash, err := wt.Commit(msg, &gogit.CommitOptions{Author: &object.Signature{Name: "colleague", Email: "c@example.com", When: time.Now()}})
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Push(&gogit.PushOptions{RemoteName: "origin", RefSpecs: []config.RefSpec{"refs/heads/master:refs/heads/master"}}); err != nil {
		t.Fatal(err)
	}
	return hash.String()
}

func refOf(t *testing.T, bare, branch string) string {
	t.Helper()
	repo, err := gogit.PlainOpen(bare)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := repo.Reference(plumbing.NewBranchReferenceName(branch), true)
	if err != nil {
		t.Fatalf("branch %s: %v", branch, err)
	}
	return ref.Hash().String()
}

func commitIn(t *testing.T, bare, sha string) *object.Commit {
	t.Helper()
	repo, err := gogit.PlainOpen(bare)
	if err != nil {
		t.Fatal(err)
	}
	c, err := repo.CommitObject(plumbing.NewHash(sha))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func fileAt(t *testing.T, bare, sha, path string) string {
	t.Helper()
	f, err := commitIn(t, bare, sha).File(path)
	if err != nil {
		t.Fatalf("%s at %s: %v", path, sha, err)
	}
	content, err := f.Contents()
	if err != nil {
		t.Fatal(err)
	}
	return content
}

// newWritebackService links stack "web" to bare in the given mode.
func newWritebackService(t *testing.T, bare, mode string) (*Service, *fakeWritebackDeps, *sql.DB) {
	t.Helper()
	database := newTestDB(t)
	now := time.Now().UTC().Format(time.RFC3339)
	mustExec(t, database,
		`INSERT INTO git_repos (id, name, url, branch, auth_type, created_at, updated_at) VALUES ('repo-w', 'repo-w', ?, 'master', 'token', ?, ?)`,
		bare, now, now)
	svc := NewService(database, nil)
	t.Cleanup(svc.Close)
	svc.SetDataDir(t.TempDir())
	deps := &fakeWritebackDeps{stackID: "stack-1", url: bare, token: "tok-secret-123",
		compose: "services:\n  web:\n    image: nginx:2\n"}
	svc.AttachWritebackDeps(deps)
	if _, err := svc.SetStackSource(context.Background(), "web", "user-1", StackSourceInput{
		RepoID: "repo-w", Branch: wbBranch, ComposePath: "deploy/compose.yml", Writeback: mode,
	}); err != nil {
		t.Fatalf("link: %v", err)
	}
	return svc, deps, database
}

var operator = WritebackAuthor{Username: "ada", Name: "Ada Operator", Email: "ada@example.com"}

// TestWritebackCommitsAsTheOperatorWithMcHarborAsCommitter: the commit on the
// branch names the person who saved the edit, McHarbor as the committer, the
// operator's message, and leaves credential-looking variables out of the env file.
func TestWritebackCommitsAsTheOperatorWithMcHarborAsCommitter(t *testing.T) {
	bare, first := bareRemote(t)
	svc, deps, database := newWritebackService(t, bare, WritebackBranch)
	deps.env = map[string]string{"PORT": "8080", "DB_PASSWORD": "hunter2-hunter2"}
	mustExec(t, database, `UPDATE gitops_stack_sources SET env_path = 'deploy/app.vars' WHERE stack_id = 'stack-1'`)

	res, err := svc.Writeback(context.Background(), "web", operator, WritebackInput{Message: "Bump web to nginx 2"})
	if err != nil {
		t.Fatalf("writeback: %v", err)
	}
	if got := refOf(t, bare, wbBranch); got != res.Commit {
		t.Fatalf("branch at %s, writeback reported %s", got, res.Commit)
	}
	c := commitIn(t, bare, res.Commit)
	if c.Author.Name != operator.Name || c.Author.Email != "ada@users.mcharbor.invalid" {
		t.Fatalf("author = %s <%s>, want the operator's username identity", c.Author.Name, c.Author.Email)
	}
	if c.Committer.Name != committerName || c.Committer.Email != committerEmail {
		t.Fatalf("committer = %s <%s>, want McHarbor", c.Committer.Name, c.Committer.Email)
	}
	if strings.TrimSpace(c.Message) != "Bump web to nginx 2" {
		t.Fatalf("message = %q", c.Message)
	}
	if len(c.ParentHashes) != 1 || c.ParentHashes[0].String() != first {
		t.Fatalf("parents = %v, want the recorded commit %s", c.ParentHashes, first)
	}
	if got := fileAt(t, bare, res.Commit, "deploy/compose.yml"); got != deps.compose {
		t.Fatalf("compose = %q", got)
	}
	env := fileAt(t, bare, res.Commit, "deploy/app.vars")
	if env != "PORT=8080\n" || strings.Contains(env, "hunter2") {
		t.Fatalf("env file = %q, want only PORT", env)
	}
	if len(res.Withheld) != 1 || res.Withheld[0] != "DB_PASSWORD" {
		t.Fatalf("withheld = %v", res.Withheld)
	}
	src, err := svc.StackSourceFor(context.Background(), "web")
	if err != nil || src.LastCommit != res.Commit || src.LastWritebackCommit != res.Commit {
		t.Fatalf("recorded source = %+v, %v", src, err)
	}
}

// TestWritebackRefusesAMovedRemoteAndNeverForcePushes: a colleague's commit
// on the branch is never overwritten. The refusal carries both sides and a
// diff, and only an explicit "on top of" that commit lands, as a fast-forward.
func TestWritebackRefusesAMovedRemoteAndNeverForcePushes(t *testing.T) {
	bare, _ := bareRemote(t)
	svc, deps, _ := newWritebackService(t, bare, WritebackBranch)
	theirs := pushChange(t, bare, "x", "deploy/compose.yml", "services:\n  web:\n    image: nginx:3\n", "theirs")

	_, err := svc.Writeback(context.Background(), "web", operator, WritebackInput{})
	var conflict *ConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("err = %v, want a conflict", err)
	}
	if got := refOf(t, bare, wbBranch); got != theirs {
		t.Fatalf("the remote branch moved to %s; the colleague's %s was overwritten", got, theirs)
	}
	c := conflict.Conflict
	if c.RemoteCommit != theirs || !strings.Contains(c.Remote, "nginx:3") || !strings.Contains(c.Local, "nginx:2") {
		t.Fatalf("conflict = %+v", c)
	}
	if !strings.Contains(c.Diff, "-    image: nginx:3") || !strings.Contains(c.Diff, "+    image: nginx:2") {
		t.Fatalf("diff = %q", c.Diff)
	}

	res, err := svc.Writeback(context.Background(), "web", operator, WritebackInput{OnTopOf: theirs})
	if err != nil {
		t.Fatalf("writeback on top: %v", err)
	}
	parent := commitIn(t, bare, res.Commit).ParentHashes
	if len(parent) != 1 || parent[0].String() != theirs {
		t.Fatalf("parents = %v, want a fast-forward from %s", parent, theirs)
	}
	_ = deps
}

// TestPushWritebackSurfacesNonFastForward drives the push itself against a
// remote that moved after the clone: the remote keeps its commit and the error
// is the conflict sentinel, not a generic failure.
func TestPushWritebackSurfacesNonFastForward(t *testing.T) {
	bare, _ := bareRemote(t)
	work := t.TempDir()
	repo, err := gogit.PlainClone(work, false, &gogit.CloneOptions{URL: bare, ReferenceName: plumbing.NewBranchReferenceName(wbBranch)})
	if err != nil {
		t.Fatal(err)
	}
	theirs := pushChange(t, bare, "x", "other.txt", "theirs\n", "theirs")
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "mine.txt"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := wt.Add("mine.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := wt.Commit("mine", &gogit.CommitOptions{Author: &object.Signature{Name: "m", Email: "m@example.com", When: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	err = pushWriteback(context.Background(), repo, nil, wbBranch)
	if !errors.Is(err, errNonFastForward) {
		t.Fatalf("err = %v, want errNonFastForward", err)
	}
	if got := refOf(t, bare, wbBranch); got != theirs {
		t.Fatalf("remote at %s, want %s kept", got, theirs)
	}
}

// TestWritebackRefSpecNeverForces: the only refspec writeback builds has no
// leading "+", and a branch name that could smuggle one in is refused.
func TestWritebackRefSpecNeverForces(t *testing.T) {
	for _, b := range []string{"main", "release/1.2", "mcharbor/web-20261202170400"} {
		spec := writebackRefSpec(b)
		if strings.HasPrefix(string(spec), "+") || spec.IsForceUpdate() {
			t.Fatalf("refspec %q forces", spec)
		}
		if spec.Validate() != nil {
			t.Fatalf("refspec %q is invalid", spec)
		}
	}
	for _, bad := range []string{"+main", "a..b", "-x", "main/", "x.lock", "", "a b", "refs/heads/../x"} {
		if validBranchName(bad) {
			t.Fatalf("branch %q was accepted", bad)
		}
	}
}

// TestWritebackPullRequestRoundTrip opens a pull request against a fake forge
// per API shape: the branch is pushed, the target branch is untouched, the
// forge got the token in its own header, and no token reaches the result.
func TestWritebackPullRequestRoundTrip(t *testing.T) {
	cases := []struct {
		kind   forgeKind
		path   string
		header string
		value  string
		head   string
		base   string
	}{
		{forgeGitea, "/api/v1/repos/acme/app/pulls", "Authorization", "token tok-secret-123", "head", "base"},
		{forgeGitLab, "/api/v4/projects/acme%2Fapp/merge_requests", "PRIVATE-TOKEN", "tok-secret-123", "source_branch", "target_branch"},
		{forgeGitHub, "/repos/acme/app/pulls", "Authorization", "Bearer tok-secret-123", "head", "base"},
	}
	for _, tc := range cases {
		t.Run(string(tc.kind), func(t *testing.T) {
			bare, first := bareRemote(t)
			svc, _, _ := newWritebackService(t, bare, WritebackPullRequest)
			var gotPath, gotAuth string
			var payload map[string]string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath, gotAuth = r.URL.EscapedPath(), r.Header.Get(tc.header)
				raw, err := io.ReadAll(r.Body)
				if err == nil {
					err = json.Unmarshal(raw, &payload)
				}
				if err != nil || r.Method != http.MethodPost {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				w.WriteHeader(http.StatusCreated)
				if _, err := w.Write([]byte(`{"html_url":"https://forge.example/acme/app/pull/7","web_url":"https://forge.example/acme/app/-/merge_requests/7"}`)); err != nil {
					t.Error(err)
				}
			}))
			t.Cleanup(srv.Close)
			base := srv.URL + map[forgeKind]string{forgeGitea: "/api/v1", forgeGitLab: "/api/v4", forgeGitHub: ""}[tc.kind]
			svc.wb.forgeFor = func(string) (forgeAPI, error) { return forgeAPI{kind: tc.kind, base: base, project: "acme/app"}, nil }
			svc.forgeClient = srv.Client()
			svc.wb.now = func() time.Time { return time.Date(2026, 12, 2, 17, 4, 5, 0, time.UTC) }

			res, err := svc.Writeback(context.Background(), "web", operator, WritebackInput{Message: "Proposed bump\n\nbody"})
			if err != nil {
				t.Fatalf("writeback: %v", err)
			}
			if res.Branch != "mcharbor/web-20261202170405" || res.ProviderError != "" || res.PullRequestURL == "" {
				t.Fatalf("result = %+v", res)
			}
			if gotPath != tc.path || gotAuth != tc.value {
				t.Fatalf("forge saw %s with %s=%q", gotPath, tc.header, gotAuth)
			}
			if payload[tc.head] != res.Branch || payload[tc.base] != wbBranch || payload["title"] != "Proposed bump" {
				t.Fatalf("payload = %v", payload)
			}
			if got := refOf(t, bare, res.Branch); got != res.Commit {
				t.Fatalf("pull request branch at %s, want %s", got, res.Commit)
			}
			if got := refOf(t, bare, wbBranch); got != first {
				t.Fatalf("target branch moved to %s", got)
			}
			raw, err := json.Marshal(res)
			if err != nil || strings.Contains(string(raw), "tok-secret") {
				t.Fatalf("result leaks the token: %s", raw)
			}
		})
	}
}

// TestWritebackUnchangedPushesNothing: saving the same compose creates no commit.
func TestWritebackUnchangedPushesNothing(t *testing.T) {
	bare, first := bareRemote(t)
	svc, deps, _ := newWritebackService(t, bare, WritebackBranch)
	deps.compose = "services:\n  web:\n    image: nginx:1\n"
	res, err := svc.Writeback(context.Background(), "web", operator, WritebackInput{})
	if err != nil || !res.Unchanged {
		t.Fatalf("res = %+v err = %v", res, err)
	}
	if got := refOf(t, bare, wbBranch); got != first {
		t.Fatalf("branch moved to %s", got)
	}
}

// TestWritebackRefusals covers the paths that must not touch the remote at all.
func TestWritebackRefusals(t *testing.T) {
	bare, first := bareRemote(t)
	svc, deps, _ := newWritebackService(t, bare, WritebackOff)
	if _, err := svc.Writeback(context.Background(), "web", operator, WritebackInput{}); !errors.Is(err, ErrWritebackOff) {
		t.Fatalf("off: %v", err)
	}
	if _, err := svc.Writeback(context.Background(), "nope", operator, WritebackInput{}); !errors.Is(err, ErrWritebackStackNotFound) {
		t.Fatalf("unknown stack: %v", err)
	}
	if _, err := svc.DeleteStackSource(context.Background(), "web"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Writeback(context.Background(), "web", operator, WritebackInput{}); !errors.Is(err, ErrWritebackNotLinked) {
		t.Fatalf("unlinked: %v", err)
	}

	pinned := "pinned-root-of-trust-4c1d9e"
	envredact.RegisterPinned(pinned)
	if _, err := svc.SetStackSource(context.Background(), "web", "u", StackSourceInput{RepoID: "repo-w", Branch: wbBranch, Writeback: WritebackBranch, ComposePath: "deploy/compose.yml"}); err != nil {
		t.Fatal(err)
	}
	deps.compose = "services:\n  web:\n    environment:\n      KEY: " + pinned + "\n"
	if _, err := svc.Writeback(context.Background(), "web", operator, WritebackInput{}); !errors.Is(err, ErrWritebackPinnedValue) {
		t.Fatalf("pinned: %v", err)
	}
	if got := refOf(t, bare, wbBranch); got != first {
		t.Fatalf("a refused writeback moved the branch to %s", got)
	}

	bareSvc := NewService(newTestDB(t), nil)
	t.Cleanup(bareSvc.Close)
	if _, err := bareSvc.Writeback(context.Background(), "web", operator, WritebackInput{}); !errors.Is(err, ErrWritebackUnavailable) {
		t.Fatalf("unwired: %v", err)
	}
}

// TestNormalizeSourceInput guards the settings an operator types.
func TestNormalizeSourceInput(t *testing.T) {
	ok := StackSourceInput{RepoID: "r", ComposePath: "", Writeback: ""}
	if err := normalizeSourceInput(&ok); err != nil || ok.Branch != "main" || ok.Writeback != WritebackOff || ok.ComposePath != defaultComposePath {
		t.Fatalf("defaults: %+v %v", ok, err)
	}
	for _, bad := range []StackSourceInput{
		{RepoID: "", Writeback: "off"},
		{RepoID: "r", Writeback: "force"},
		{RepoID: "r", Branch: "+main"},
		{RepoID: "r", ComposePath: "../x.yml"},
		{RepoID: "r", EnvPath: "/etc/passwd"},
		{RepoID: "r", ComposePath: "a.yml", EnvPath: "a.yml"},
	} {
		in := bad
		if err := normalizeSourceInput(&in); !errors.Is(err, ErrWritebackInvalid) {
			t.Fatalf("%+v accepted: %v", bad, err)
		}
	}
}

// TestPollSkipsSyncWhenTheRemoteHeadIsUnchanged is the skip-sync guarantee: the
// poller neither fetches nor deploys while the branch sits at the commit last
// seen, and promotes once it moves.
func TestPollSkipsSyncWhenTheRemoteHeadIsUnchanged(t *testing.T) {
	src, c1, c2 := localRepo(t, nil)
	database := newTestDB(t)
	now := time.Now().UTC().Format(time.RFC3339)
	mustExec(t, database,
		`INSERT INTO git_repos (id, name, url, branch, auth_type, created_at, updated_at) VALUES ('repo-p', 'repo-p', ?, 'main', 'none', ?, ?)`, src, now, now)
	mustExec(t, database,
		`INSERT INTO environments (id, name, connection_type, is_default, is_active, created_at, updated_at) VALUES ('env-p', 'p', 'socket', 0, 1, ?, ?)`, now, now)
	mustExec(t, database,
		`INSERT INTO gitops_pipelines (id, name, repo_id, enabled, trigger_type, created_at, updated_at) VALUES ('pipe-p', 'P', 'repo-p', 1, 'auto', ?, ?)`, now, now)
	mustExec(t, database,
		`INSERT INTO gitops_pipeline_stages (id, pipeline_id, stage_name, stage_index, target_environment_id, deploy_mode, branch, compose_path, requires_approval, last_seen_commit, created_at, updated_at)
		 VALUES ('stage-p', 'pipe-p', 'staging', 0, 'env-p', 'auto', ?, 'deploy/compose.yml', 0, ?, ?, ?)`, branchOf(t, src), c2, now, now)
	svc, _ := newPreviewService(t, database, allowAll{})
	fetches := 0
	svc.setComposeFetcher(func(context.Context, composeRequest) (string, error) {
		fetches++
		return "services: {web: {image: nginx}}", nil
	})
	pipeline, err := svc.PipelineByIDCtx(context.Background(), "pipe-p")
	if err != nil {
		t.Fatal(err)
	}
	sched := NewScheduler(svc, time.Minute)
	promotions := func() int {
		var n int
		if err := database.QueryRow(`SELECT COUNT(*) FROM gitops_promotions WHERE pipeline_id = 'pipe-p'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if err := sched.pollPipeline(context.Background(), pipeline); err != nil {
		t.Fatal(err)
	}
	if promotions() != 0 || fetches != 0 {
		t.Fatalf("unchanged head: %d promotions, %d fetches; want none", promotions(), fetches)
	}

	mustExec(t, database, `UPDATE gitops_pipeline_stages SET last_seen_commit = ? WHERE id = 'stage-p'`, c1)
	if err := sched.pollPipeline(context.Background(), pipeline); err != nil {
		t.Fatal(err)
	}
	if promotions() != 1 || fetches != 1 {
		t.Fatalf("moved head: %d promotions, %d fetches; want one each", promotions(), fetches)
	}
}
