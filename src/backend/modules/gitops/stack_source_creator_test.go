// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"errors"
	"testing"
	"time"

	gitc "github.com/therealmcsparrow/mcharbor/core/contracts/gitops"
)

// fakeRepoCreator stands in for the git module: it writes a git_repos row pointing at the test
// remote and records what it was asked to create and remove.
type fakeRepoCreator struct {
	t       *testing.T
	bare    string
	imports []RepoImport
	removed [][2]string
	fail    error
}

func (f *fakeRepoCreator) CreateRepo(ctx context.Context, _ string, in RepoImport) (*RepoCreated, error) {
	if f.fail != nil {
		return nil, f.fail
	}
	f.imports = append(f.imports, in)
	return &RepoCreated{RepoID: "repo-w", SecretID: map[bool]string{true: "sec-1", false: ""}[in.Credential != ""]}, nil
}

func (f *fakeRepoCreator) RemoveRepo(_ context.Context, repoID, secretID string) error {
	f.removed = append(f.removed, [2]string{repoID, secretID})
	return nil
}

func newCreatorFixture(t *testing.T) (gitc.Creator, *fakeRepoCreator, *Service) {
	t.Helper()
	bare, _ := bareRemote(t)
	database := newTestDB(t)
	now := time.Now().UTC().Format(time.RFC3339)
	mustExec(t, database,
		`INSERT INTO git_repos (id, name, url, branch, auth_type, created_at, updated_at) VALUES ('repo-w', 'repo-w', ?, 'master', 'token', ?, ?)`,
		bare, now, now)
	svc := NewService(database, nil)
	t.Cleanup(svc.Close)
	svc.SetDataDir(t.TempDir())
	svc.AttachWritebackDeps(&fakeWritebackDeps{stackID: "stack-1", url: bare, compose: "services: {}\n"})
	repos := &fakeRepoCreator{t: t, bare: bare}
	return NewStackSourceCreator(svc, repos), repos, svc
}

// TestStackSourceCreatorLinksTheStackAndMapsTheLogin: the repository is created first, the stack
// is linked to it on the given branch and compose path, and a username makes the login basic.
func TestStackSourceCreatorLinksTheStackAndMapsTheLogin(t *testing.T) {
	c, repos, svc := newCreatorFixture(t)
	linked, err := c.CreateStackSource(context.Background(), "u1", gitc.StackSource{
		StackName: "web", RepoName: "web (imported)", URL: "https://git.example/r.git", Branch: wbBranch,
		ComposePath: "deploy/compose.yml", Username: "bob", Password: "pw", SecretName: "GIT_WEB_CREDENTIAL"})
	if err != nil {
		t.Fatal(err)
	}
	if linked.RepoID != "repo-w" || linked.SecretID != "sec-1" {
		t.Fatalf("linked: %+v", linked)
	}
	if got := repos.imports[0]; got.AuthType != "basic" || got.Credential != "bob:pw" || got.SecretName != "GIT_WEB_CREDENTIAL" || got.Branch != wbBranch {
		t.Fatalf("a username and password make a basic login: %+v", got)
	}
	src, err := svc.StackSourceFor(context.Background(), "web")
	if err != nil || src.RepoID != "repo-w" || src.Branch != wbBranch || src.ComposePath != "deploy/compose.yml" || src.RedeployOnPush {
		t.Fatalf("source: %+v %v", src, err)
	}
	if _, err := c.CreateStackSource(context.Background(), "u1", gitc.StackSource{
		StackName: "web", RepoName: "n", URL: "https://git.example/r.git", Branch: wbBranch, ComposePath: "deploy/compose.yml", Password: "tok", SecretName: "S"}); err != nil {
		t.Fatal(err)
	}
	if got := repos.imports[1]; got.AuthType != "token" || got.Credential != "tok" {
		t.Fatalf("a password alone is a token: %+v", got)
	}
	if _, err := c.CreateStackSource(context.Background(), "u1", gitc.StackSource{
		StackName: "web", RepoName: "n", URL: "https://git.example/r.git", Branch: wbBranch, ComposePath: "deploy/compose.yml"}); err != nil {
		t.Fatal(err)
	}
	if got := repos.imports[2]; got.AuthType != "none" || got.Credential != "" {
		t.Fatalf("no password needs no login: %+v", got)
	}
}

// TestStackSourceCreatorRemovesWhatItMadeWhenTheLinkIsRefused: a stack that does not exist or a
// bad compose path takes the repository and its secret away again, with the contract's errors.
func TestStackSourceCreatorRemovesWhatItMadeWhenTheLinkIsRefused(t *testing.T) {
	c, repos, _ := newCreatorFixture(t)
	_, err := c.CreateStackSource(context.Background(), "u1", gitc.StackSource{
		StackName: "ghost", RepoName: "n", URL: "u", Branch: wbBranch, ComposePath: "c.yml", Password: "p", SecretName: "S"})
	if !errors.Is(err, gitc.ErrStackNotFound) {
		t.Fatalf("an unknown stack: %v", err)
	}
	_, err = c.CreateStackSource(context.Background(), "u1", gitc.StackSource{
		StackName: "web", RepoName: "n", URL: "u", Branch: wbBranch, ComposePath: "../escape.yml", Password: "p", SecretName: "S"})
	if !errors.Is(err, gitc.ErrInvalid) {
		t.Fatalf("a bad compose path: %v", err)
	}
	if len(repos.removed) != 2 || repos.removed[0] != [2]string{"repo-w", "sec-1"} {
		t.Fatalf("each refusal removes the repository and its secret: %v", repos.removed)
	}
	repos.fail = errors.New("git refused")
	if _, err := c.CreateStackSource(context.Background(), "u1", gitc.StackSource{StackName: "web", RepoName: "n", URL: "u", ComposePath: "c.yml"}); err == nil || len(repos.removed) != 2 {
		t.Fatalf("a failed repository create has nothing to remove: %v %v", err, repos.removed)
	}
}

// TestStackSourceCreatorRemoveUnlinksAndToleratesAbsence: removal drops the link and the
// repository, and repeating it is not an error.
func TestStackSourceCreatorRemoveUnlinksAndToleratesAbsence(t *testing.T) {
	c, repos, svc := newCreatorFixture(t)
	if _, err := c.CreateStackSource(context.Background(), "u1", gitc.StackSource{StackName: "web", RepoName: "n", URL: "u", Branch: wbBranch, ComposePath: "deploy/compose.yml"}); err != nil {
		t.Fatal(err)
	}
	l := gitc.Linked{RepoID: "repo-w"}
	for i := 0; i < 2; i++ {
		if err := c.RemoveStackSource(context.Background(), "web", l); err != nil {
			t.Fatalf("remove %d: %v", i, err)
		}
	}
	if _, err := svc.StackSourceFor(context.Background(), "web"); !errors.Is(err, ErrWritebackNotLinked) {
		t.Fatalf("the link must be gone: %v", err)
	}
	if len(repos.removed) != 2 {
		t.Fatalf("removed: %v", repos.removed)
	}
}
