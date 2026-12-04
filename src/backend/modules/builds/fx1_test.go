// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	dockerclient "github.com/moby/moby/client"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// TestBuildMultiSendsABaseImageLoginOnlyWhenTheCreatorMayUseIt: the push login goes as
// before, but a stored login for a FROM registry is a credential the definition's author
// chose to read, so it travels only when that author holds registry.view.
func TestBuildMultiSendsABaseImageLoginOnlyWhenTheCreatorMayUseIt(t *testing.T) {
	for name, tc := range map[string]struct {
		allowed bool
		err     error
		creator string
		want    bool
	}{
		"creator may view registries": {allowed: true, creator: "u1", want: true},
		"creator may not":             {allowed: false, creator: "u1"},
		"permission check failed":     {err: errors.New("db down"), creator: "u1"},
		"no creator id kept":          {allowed: true},
	} {
		t.Run(name, func(t *testing.T) {
			svc, _ := newTestService(t)
			svc.registries = fakeLogins{
				"registry.example.com": {"pusher", "push-pass-123"},
				"ghcr.io":              {"puller", "pull-pass-456"},
			}
			var asked []string
			svc.registryUse = func(_ context.Context, userID string) (bool, error) {
				asked = append(asked, userID)
				return tc.allowed, tc.err
			}
			target := &fakeTarget{isRemote: true, result: &coreagent.BuildxPayload{Success: true, Digest: "sha256:list"}}
			svc.buildxFor = func(context.Context, string) (buildxTarget, error) { return target, nil }
			d := storedMulti()
			d.creatorID = tc.creator
			run := &Run{ID: "r1", ImageRefs: []string{"registry.example.com/team/app:latest"}}
			logbuf := &runLog{}
			err := svc.buildMulti(context.Background(), d, run, logbuf, buildxJob{
				tarPath: writeTestTar(t, map[string]string{"Dockerfile": "FROM ghcr.io/acme/base:1\n"}), dockerfile: "FROM ghcr.io/acme/base:1\n", refs: run.ImageRefs,
			})
			if err != nil {
				t.Fatalf("buildMulti: %v", err)
			}
			if target.got.Auths["registry.example.com"].Password != "push-pass-123" {
				t.Fatalf("the push login must always go: %+v", target.got.Auths)
			}
			_, sent := target.got.Auths["ghcr.io"]
			if sent != tc.want {
				t.Fatalf("base-image login sent = %v, want %v (asked %v)", sent, tc.want, asked)
			}
			if tc.creator != "" && (len(asked) != 1 || asked[0] != tc.creator) {
				t.Fatalf("permission asked for %v, want once for the creator %q", asked, tc.creator)
			}
			if text, _ := logbuf.snapshot(); !tc.want && !strings.Contains(text, "ghcr.io") {
				t.Fatalf("the run log must say which login was withheld:\n%s", text)
			}
		})
	}
}

// TestRegistryUseFollowsTheCreatorsRegistryView: the wired check answers from the creator's
// own global grants, and a deactivated creator reads as not permitted.
func TestRegistryUseFollowsTheCreatorsRegistryView(t *testing.T) {
	svc, database := newTestService(t)
	if err := rbac.UpsertCatalog(database); err != nil {
		t.Fatal(err)
	}
	seed := func(user string, active int, perms string) {
		t.Helper()
		for _, q := range []struct {
			sql  string
			args []any
		}{
			{`INSERT INTO users (id, username, password_hash, is_active) VALUES (?, ?, 'x', ?)`, []any{user, user, active}},
			{`INSERT INTO roles (id, name, permissions) VALUES (?, ?, ?)`, []any{"r-" + user, "r-" + user, perms}},
			{`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES (?, ?, ?, NULL)`, []any{"ur-" + user, user, "r-" + user}},
		} {
			if _, err := database.Exec(q.sql, q.args...); err != nil {
				t.Fatalf("seed %q: %v", q.sql, err)
			}
		}
	}
	seed("viewer", 1, `["registry.view"]`)
	seed("builder", 1, `["builds.view","builds.manage"]`)
	seed("gone", 0, `["registry.view"]`)
	use := registryUseFor(rbac.NewService(database), svc.store)
	for user, want := range map[string]bool{"viewer": true, "builder": false, "gone": false, "missing": false} {
		got, err := use(context.Background(), user)
		if err != nil || got != want {
			t.Errorf("%s: got %v, %v; want %v", user, got, err, want)
		}
	}
	if registryUseFor(nil, svc.store) != nil {
		t.Error("with no RBAC service the check must be absent, so base-image logins stay home")
	}
}

// TestContextTransferTokensCarry256RandomBits: the token is the only thing between a
// network peer and a private source tree, so it is 32 random bytes and never repeats.
func TestContextTransferTokensCarry256RandomBits(t *testing.T) {
	svc, _ := newTestService(t)
	tarPath := stagedTar(t, "x")
	seen := map[string]bool{}
	for i := 0; i < 256; i++ {
		tr, err := svc.transfers.create(context.Background(), "run", tarPath)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := hex.DecodeString(tr.token)
		if err != nil || len(raw) < 32 {
			t.Fatalf("token %q decodes to %d bytes (%v), want at least 32", tr.token, len(raw), err)
		}
		if seen[tr.token] || bytes.Equal(raw, make([]byte, len(raw))) {
			t.Fatalf("token %q repeats or is all zero", tr.token)
		}
		seen[tr.token] = true
	}
}

// TestExtractContextStaysInsideItsRoot: the local executor unpacks through os.Root, so a
// tar that a hand-built writer let through (a link to .. and a file below it) cannot write
// outside the run's context directory.
func TestExtractContextStaysInsideItsRoot(t *testing.T) {
	probe := filepath.Join(t.TempDir(), "probe")
	if err := os.Symlink(".", probe); err != nil {
		t.Skipf("symlinks are not available here (%v); this runs on Linux", err)
	}
	for name, hdrs := range map[string][]*tar.Header{
		"link then file":  {{Name: "up", Linkname: "..", Typeflag: tar.TypeSymlink}, {Name: "up/evil", Size: 1, Mode: 0o644, Typeflag: tar.TypeReg}},
		"chained links":   {{Name: "a/b", Linkname: "..", Typeflag: tar.TypeSymlink}, {Name: "a/b/c", Linkname: "..", Typeflag: tar.TypeSymlink}, {Name: "a/b/c/evil", Size: 1, Mode: 0o644, Typeflag: tar.TypeReg}},
		"absolute target": {{Name: "abs", Linkname: "/tmp", Typeflag: tar.TypeSymlink}, {Name: "abs/evil", Size: 1, Mode: 0o644, Typeflag: tar.TypeReg}},
	} {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			tw := tar.NewWriter(&buf)
			for _, h := range hdrs {
				if err := tw.WriteHeader(h); err != nil {
					t.Fatal(err)
				}
				if h.Size > 0 {
					if _, err := tw.Write([]byte("x")); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := tw.Close(); err != nil {
				t.Fatal(err)
			}
			work := t.TempDir()
			tarPath := filepath.Join(work, "context.tar")
			if err := os.WriteFile(tarPath, buf.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
			ctxDir := filepath.Join(work, "ctx", "context")
			if err := extractContext(tarPath, ctxDir); err == nil {
				t.Fatal("the escaping tar was extracted")
			}
			for _, outside := range []string{filepath.Join(work, "ctx", "evil"), filepath.Join(work, "evil"), "/tmp/evil"} {
				if _, err := os.Lstat(outside); err == nil {
					t.Fatalf("%s was written outside the context", outside)
				}
			}
		})
	}
}

// refusingBuilder fails the test when the classic single-platform path is taken.
type refusingBuilder struct{ t *testing.T }

func (r refusingBuilder) ImageBuild(context.Context, io.Reader, dockerclient.ImageBuildOptions) (dockerclient.ImageBuildResult, error) {
	r.t.Error("a multi-platform definition reached the classic ImageBuild path")
	return dockerclient.ImageBuildResult{}, errors.New("not here")
}

func (r refusingBuilder) ImagePush(context.Context, string, dockerclient.ImagePushOptions) (dockerclient.ImagePushResponse, error) {
	r.t.Error("a multi-platform definition reached the classic push")
	return nil, errors.New("not here")
}

func (r refusingBuilder) BuildCachePrune(context.Context, dockerclient.BuildCachePruneOptions) (dockerclient.BuildCachePruneResult, error) {
	return dockerclient.BuildCachePruneResult{}, nil
}

// localRepo commits files to a fresh repository on disk and returns its path and branch.
func localRepo(t *testing.T, files map[string]string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	repo, err := gogit.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := wt.Add(name); err != nil {
			t.Fatal(err)
		}
	}
	sig := &object.Signature{Name: "t", Email: "t@example.invalid", When: time.Unix(1_700_000_000, 0)}
	if _, err := wt.Commit("init", &gogit.CommitOptions{Author: sig, Committer: sig}); err != nil {
		t.Fatal(err)
	}
	head, err := repo.Head()
	if err != nil {
		t.Fatal(err)
	}
	return dir, head.Name().Short()
}

// TestBuildHandsAMultiPlatformDefinitionToBuildx: after the context tar is written, two or
// more platforms take the buildx path with that tar, and the classic ImageBuild never runs.
func TestBuildHandsAMultiPlatformDefinitionToBuildx(t *testing.T) {
	repoDir, branch := localRepo(t, map[string]string{"Dockerfile": "FROM alpine\n"})
	svc, _ := newTestService(t)
	svc.clients = func(context.Context, string) (builderClient, error) { return refusingBuilder{t}, nil }
	target := &fakeTarget{result: &coreagent.BuildxPayload{Success: true, Digest: "sha256:list"}}
	svc.buildxFor = func(context.Context, string) (buildxTarget, error) { return target, nil }
	d := storedMulti()
	d.RepoURL, d.Ref, d.Target = repoDir, branch, ""
	d.TagTemplates = []string{"latest"}
	run := &Run{ID: "r-multi"}
	if err := svc.build(context.Background(), d, run, &runLog{}); err != nil {
		t.Fatalf("build: %v", err)
	}
	if target.runs != 1 || !bytes.Contains(target.gotTar, []byte("FROM alpine")) {
		t.Fatalf("buildx ran %d times with a %d-byte context", target.runs, len(target.gotTar))
	}
	if run.ImageDigest != "sha256:list" {
		t.Fatalf("digest = %q", run.ImageDigest)
	}
}
