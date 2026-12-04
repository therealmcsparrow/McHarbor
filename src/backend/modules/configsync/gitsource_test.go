// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// fakeGitReader serves commits from memory; head names the branch tip.
type fakeGitReader struct {
	repos   map[string]bool
	commits map[string][]File
	head    string
	reads   []string
}

func (f *fakeGitReader) RepoExists(_ context.Context, id string) (bool, error) {
	return f.repos[id], nil
}

func (f *fakeGitReader) ReadConfig(_ context.Context, _, _, _, commit string) (GitSnapshot, error) {
	if commit == "" {
		commit = f.head
	}
	f.reads = append(f.reads, commit)
	files, ok := f.commits[commit]
	if !ok {
		return GitSnapshot{}, ErrGitCommitMissing
	}
	return GitSnapshot{Commit: commit, Files: files}, nil
}

// thingFile is a plain resource; with grant it is a guarded Policy instead.
func thingFile(name string, v int, grant bool) File {
	kind := "Thing"
	if grant {
		kind = "Policy"
	}
	return docFile(kind, name, v, grant)
}

func docFile(kind, name string, v int, grant bool) File {
	body := fmt.Sprintf("apiVersion: mcharbor.io/v1\nkind: %s\nmetadata:\n  name: %s\nspec:\n  v: %d\n  grant: %t\n  perm: x.y\n", kind, name, v, grant)
	return File{Name: kind + "/" + name + ".yaml", Data: []byte(body)}
}

const (
	commitOne = "1111111111111111111111111111111111111111"
	commitTwo = "2222222222222222222222222222222222222222"
)

// newGitFixture returns the plain Thing kind; the guarded Policy kind beside it
// shares its keys and must never be applied unattended.
func newGitFixture(t *testing.T, owner OwnerAuthorizer) (*GitSync, *fakeGitReader, *fakeKind) {
	t.Helper()
	thing := newFakeKind("Thing", "pol")
	svc := NewService(guardedKind{newFakeKind("Policy", "pol")}, thing)
	reader := &fakeGitReader{repos: map[string]bool{"repo1": true}, commits: map[string][]File{}}
	return NewGitSync(svc, NewGitStore(openRunsDB(t)), reader, owner, nil), reader, thing
}

func mustSource(t *testing.T, g *GitSync) *GitSource {
	t.Helper()
	src, err := g.Source(context.Background())
	if err != nil || src == nil {
		t.Fatalf("loading the source: %v %v", src, err)
	}
	return src
}

func ownerAllowing(keys ...string) OwnerAuthorizer {
	return func(string) Authorizer { return allowOnly(keys...) }
}

func TestGitSourceSaveValidates(t *testing.T) {
	g, _, _ := newGitFixture(t, nil)
	ctx := context.Background()
	bad := []GitSourceInput{
		{RepoID: "repo1", Mode: "yolo"},
		{RepoID: "repo1", Path: "../etc"},
		{RepoID: "repo1", Path: "a/../../b"},
		{RepoID: "repo1", Branch: "main..evil"},
		{RepoID: "repo1", IntervalMinutes: 1},
		{RepoID: "nope"},
	}
	for _, in := range bad {
		if _, err := g.SaveSource(ctx, in, "u1", "alice"); !errors.Is(err, ErrGitSourceInvalid) {
			t.Errorf("SaveSource(%+v) = %v, want ErrGitSourceInvalid", in, err)
		}
	}
	src, err := g.SaveSource(ctx, GitSourceInput{RepoID: "repo1", Branch: "main", Path: "config/", Enabled: true}, "u1", "alice")
	if err != nil {
		t.Fatal(err)
	}
	if src.Path != "config" || src.Mode != GitModePropose || src.OwnerUserID != "u1" || src.IntervalMinutes != defaultGitInterval {
		t.Fatalf("saved source = %+v", src)
	}
}

func TestGitApplyAppliesThePinnedCommitNotTheHead(t *testing.T) {
	g, reader, k := newGitFixture(t, nil)
	ctx := context.Background()
	if _, err := g.SaveSource(ctx, GitSourceInput{RepoID: "repo1"}, "u1", "alice"); err != nil {
		t.Fatal(err)
	}
	reader.commits[commitOne] = []File{thingFile("a", 1, false)}
	reader.commits[commitTwo] = []File{thingFile("a", 2, false), thingFile("b", 1, false)}
	reader.head = commitOne
	planned, err := g.PlanCommit(ctx, "", allowAll)
	if err != nil {
		t.Fatal(err)
	}
	if planned.Commit != commitOne {
		t.Fatalf("plan read %s, want the head %s", planned.Commit, commitOne)
	}
	reader.head = commitTwo
	out, err := g.ApplyCommit(ctx, GitApplyRequest{Commit: planned.Commit, Fingerprint: planned.Plan.Fingerprint}, allowAll, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Commit != commitOne || len(k.applied) != 1 || k.applied[0].Spec["v"] != float64(1) {
		t.Fatalf("applied %+v from %s, want only a@v1 from %s", k.applied, out.Commit, commitOne)
	}
	src := mustSource(t, g)
	if src.AppliedCommit != commitOne || src.LastStatus != GitStatusApplied {
		t.Fatalf("source after apply = %+v", src)
	}
	if _, err := g.ApplyCommit(ctx, GitApplyRequest{Fingerprint: "x"}, allowAll, nil); !errors.Is(err, ErrGitCommitMissing) {
		t.Fatalf("apply without a commit = %v, want ErrGitCommitMissing", err)
	}
}

func TestGitCheckProposesInProposeMode(t *testing.T) {
	g, reader, k := newGitFixture(t, ownerAllowing("pol.view", "pol.manage", "config_sync.manage"))
	ctx := context.Background()
	if _, err := g.SaveSource(ctx, GitSourceInput{RepoID: "repo1", Enabled: true}, "u1", "alice"); err != nil {
		t.Fatal(err)
	}
	reader.commits[commitOne] = []File{thingFile("a", 1, false)}
	reader.head = commitOne
	if err := g.Check(ctx); err != nil {
		t.Fatal(err)
	}
	src := mustSource(t, g)
	if src.LastStatus != GitStatusProposed || src.PendingCommit != commitOne || src.PendingFingerprint == "" || src.PendingSummary.Create != 1 {
		t.Fatalf("source after check = %+v", src)
	}
	if len(k.applied) != 0 {
		t.Fatal("propose mode applied a change")
	}
	out, err := g.ApplyCommit(ctx, GitApplyRequest{Commit: src.PendingCommit, Fingerprint: src.PendingFingerprint}, allowAll, nil)
	if err != nil || out.Result.Applied != 1 {
		t.Fatalf("applying the stored proposal: %+v %v", out, err)
	}
	src = mustSource(t, g)
	if src.PendingCommit != "" {
		t.Fatalf("the applied proposal is still pending: %+v", src)
	}
}

func TestGitCheckAppliesUnattendedButNeverWidens(t *testing.T) {
	g, reader, k := newGitFixture(t, ownerAllowing("pol.view", "pol.manage", "config_sync.manage", "x.y"))
	ctx := context.Background()
	if _, err := g.SaveSource(ctx, GitSourceInput{RepoID: "repo1", Mode: GitModeApply, Enabled: true}, "u1", "alice"); err != nil {
		t.Fatal(err)
	}
	reader.commits[commitOne] = []File{thingFile("a", 1, false)}
	reader.head = commitOne
	if err := g.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if len(k.applied) != 1 {
		t.Fatalf("apply mode did not apply: %+v", k.applied)
	}
	reader.commits[commitTwo] = []File{thingFile("a", 1, false), thingFile("open", 1, true)}
	reader.head = commitTwo
	g.now = func() time.Time { return time.Now().Add(time.Hour) }
	if err := g.Check(ctx); err != nil {
		t.Fatal(err)
	}
	src := mustSource(t, g)
	if len(k.applied) != 1 || src.LastStatus != GitStatusNeedsReview || src.PendingCommit != commitTwo {
		t.Fatalf("a widening commit was applied unattended: applied=%+v source=%+v", k.applied, src)
	}
}

func TestGitCheckLeavesItForReviewWhenTheOwnerLostManage(t *testing.T) {
	g, reader, k := newGitFixture(t, ownerAllowing("pol.view", "pol.manage"))
	ctx := context.Background()
	if _, err := g.SaveSource(ctx, GitSourceInput{RepoID: "repo1", Mode: GitModeApply, Enabled: true}, "u1", "alice"); err != nil {
		t.Fatal(err)
	}
	reader.commits[commitOne] = []File{thingFile("a", 1, false)}
	reader.head = commitOne
	if err := g.Check(ctx); err != nil {
		t.Fatal(err)
	}
	src := mustSource(t, g)
	if len(k.applied) != 0 || src.LastStatus != GitStatusNeedsReview {
		t.Fatalf("owner without %s applied: %+v %+v", rbac.PermConfigSyncManage, k.applied, src)
	}
}

func TestGitCheckNeverChangesAccessRulesUnattendedEvenWhenNarrowing(t *testing.T) {
	g, reader, _ := newGitFixture(t, ownerAllowing("pol.view", "pol.manage", "config_sync.manage", "x.y"))
	ctx := context.Background()
	if _, err := g.SaveSource(ctx, GitSourceInput{RepoID: "repo1", Mode: GitModeApply, Enabled: true}, "u1", "alice"); err != nil {
		t.Fatal(err)
	}
	reader.commits[commitOne] = []File{docFile("Policy", "lockdown", 1, false)}
	reader.head = commitOne
	if err := g.Check(ctx); err != nil {
		t.Fatal(err)
	}
	src := mustSource(t, g)
	if src.LastStatus != GitStatusNeedsReview || src.PendingCommit != commitOne {
		t.Fatalf("a policy change was applied unattended: %+v", src)
	}
}
