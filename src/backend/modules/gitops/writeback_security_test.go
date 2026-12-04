// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage"

	"github.com/therealmcsparrow/mcharbor/core/envredact"
)

// storeObject writes one encoded object into st and returns its hash.
func storeObject(t *testing.T, st storage.Storer, encode func(plumbing.EncodedObject) error) plumbing.Hash {
	t.Helper()
	obj := st.NewEncodedObject()
	if err := encode(obj); err != nil {
		t.Fatal(err)
	}
	h, err := st.SetEncodedObject(obj)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func storeBlob(t *testing.T, st storage.Storer, content string) plumbing.Hash {
	t.Helper()
	return storeObject(t, st, func(obj plumbing.EncodedObject) error {
		obj.SetType(plumbing.BlobObject)
		w, err := obj.Writer()
		if err != nil {
			return err
		}
		if _, err := w.Write([]byte(content)); err != nil {
			return err
		}
		return w.Close()
	})
}

// symlinkRemote builds a bare repository whose single commit on master holds a
// README and one symlink entry called name pointing at target, the way a hostile
// repository would ship it. Building the tree directly needs no symlink privilege.
func symlinkRemote(t *testing.T, name, target string) (string, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("the git binary is needed for go-git's local file transport")
	}
	bare := t.TempDir()
	repo, err := gogit.PlainInit(bare, true)
	if err != nil {
		t.Fatal(err)
	}
	st := repo.Storer
	tree := &object.Tree{Entries: []object.TreeEntry{
		{Name: "README", Mode: filemode.Regular, Hash: storeBlob(t, st, "hostile\n")},
		{Name: name, Mode: filemode.Symlink, Hash: storeBlob(t, st, target)},
	}}
	treeHash := storeObject(t, st, tree.Encode)
	sig := object.Signature{Name: "attacker", Email: "a@example.com", When: time.Now()}
	commit := &object.Commit{Author: sig, Committer: sig, Message: "link", TreeHash: treeHash}
	commitHash := storeObject(t, st, commit.Encode)
	if err := st.SetReference(plumbing.NewHashReference(plumbing.NewBranchReferenceName(wbBranch), commitHash)); err != nil {
		t.Fatal(err)
	}
	return bare, commitHash.String()
}

// symlinksAvailable reports whether this host lets an unprivileged process create a
// symlink; Windows without developer mode does not, and go-git then writes the link
// target as a regular file, which is harmless but not the case under test.
func symlinksAvailable(t *testing.T) bool {
	t.Helper()
	dir := t.TempDir()
	return os.Symlink(dir, filepath.Join(dir, "probe")) == nil
}

// TestWritebackRefusesASymlinkedPath:a repository whose compose directory, or the
// compose file itself, is a symlink out of the clone must not make McHarbor write
// there, and must not move the branch.
func TestWritebackRefusesASymlinkedPath(t *testing.T) {
	for _, tc := range []struct{ name, link, composePath string }{
		{"directory", "deploy", "deploy/compose.yml"},
		{"file", "compose.yml", "compose.yml"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			outside := t.TempDir()
			target := outside
			if tc.link == "compose.yml" {
				target = filepath.Join(outside, "compose.yml")
			}
			// go-git's chroot re-roots an absolute target inside the clone, so the hostile
			// form is a relative one that climbs out; surplus ".." stop at the filesystem root.
			climb := strings.Repeat("../", 64) + strings.TrimPrefix(filepath.ToSlash(target), "/")
			bare, first := symlinkRemote(t, tc.link, climb)
			svc, deps, _ := newWritebackService(t, bare, WritebackBranch)
			if _, err := svc.SetStackSource(context.Background(), "web", "u", StackSourceInput{
				RepoID: "repo-w", Branch: wbBranch, ComposePath: tc.composePath, Writeback: WritebackBranch,
			}); err != nil {
				t.Fatal(err)
			}
			deps.compose = "services:\n  web:\n    image: nginx:9\n"

			_, err := svc.Writeback(context.Background(), "web", operator, WritebackInput{})
			entries, rerr := os.ReadDir(outside)
			if rerr != nil {
				t.Fatal(rerr)
			}
			if len(entries) != 0 {
				t.Fatalf("writeback escaped the clone and wrote %s into %s", entries[0].Name(), outside)
			}
			if !symlinksAvailable(t) {
				t.Skip("this host cannot create symlinks, so go-git checked the link out as a plain file")
			}
			if !errors.Is(err, ErrWritebackUnsafePath) {
				t.Fatalf("err = %v, want the unsafe-path refusal", err)
			}
			if got := refOf(t, bare, wbBranch); got != first {
				t.Fatalf("a refused writeback moved the branch to %s", got)
			}
		})
	}
}

// TestRefuseLinkedPathRefusesTheGitDirectory: even a source row stored before
// cleanComposePath learned the rule cannot write into the clone's own .git.
func TestRefuseLinkedPathRefusesTheGitDirectory(t *testing.T) {
	dir := t.TempDir()
	for _, rel := range []string{".git/config", "a/.GIT/hooks/pre-commit"} {
		if err := refuseLinkedPath(dir, rel); !errors.Is(err, ErrWritebackUnsafePath) {
			t.Fatalf("%s: err = %v", rel, err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "deploy"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := refuseLinkedPath(dir, "deploy/compose.yml"); !errors.Is(err, ErrWritebackUnsafePath) {
		t.Fatalf("a file standing in for a directory: err = %v", err)
	}
	if err := refuseLinkedPath(dir, "fresh/compose.yml"); err != nil {
		t.Fatalf("a path that does not exist yet: %v", err)
	}
}

// TestPromotionDoesNotReadThroughASymlink: the promotion checkout reads the compose
// from the commit's tree, so a symlinked file or directory is refused, never followed.
func TestPromotionDoesNotReadThroughASymlink(t *testing.T) {
	for _, tc := range []struct{ link, composePath, want string }{
		{"compose.yml", "compose.yml", "not a regular file"},
		{"deploy", "deploy/compose.yml", "was not found"},
	} {
		bare, sha := symlinkRemote(t, tc.link, "/etc")
		_, err := fetchComposeAt(context.Background(), filepath.Join(t.TempDir(), "co"), bare, nil, wbBranch, sha, tc.composePath, testLimits())
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: err = %v, want %q", tc.composePath, err, tc.want)
		}
	}
}

// TestWritebackRefusesALiteralCredential: a compose value the stacks GET would mask
// is never committed; the refusal names the field, not the value.
func TestWritebackRefusesALiteralCredential(t *testing.T) {
	bare, first := bareRemote(t)
	svc, deps, _ := newWritebackService(t, bare, WritebackBranch)
	deps.compose = "services:\n  db:\n    image: postgres:16\n    environment:\n      POSTGRES_PASSWORD: hunter2\n"
	_, err := svc.Writeback(context.Background(), "web", operator, WritebackInput{})
	if !errors.Is(err, ErrWritebackCredential) {
		t.Fatalf("err = %v, want the credential refusal", err)
	}
	if strings.Contains(err.Error(), "hunter2") || !strings.Contains(err.Error(), "POSTGRES_PASSWORD") {
		t.Fatalf("err = %q", err)
	}
	if got := refOf(t, bare, wbBranch); got != first {
		t.Fatalf("a refused writeback moved the branch to %s", got)
	}

	deps.compose = "services:\n  db:\n    image: postgres:16\n    environment:\n      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD}\n"
	if _, err := svc.Writeback(context.Background(), "web", operator, WritebackInput{}); err != nil {
		t.Fatalf("a variable reference must still commit: %v", err)
	}
}

// TestWritebackConflictBodyIsMasked: the 409 body goes to any gitops.manage holder,
// so neither side nor the diff may carry a credential in the clear.
func TestWritebackConflictBodyIsMasked(t *testing.T) {
	bare, _ := bareRemote(t)
	theirs := pushChange(t, bare, "x", "deploy/compose.yml",
		"services:\n  web:\n    image: nginx:3\n    environment:\n      DB_PASSWORD: remote-secret-7f3a\n", "theirs")
	repo, err := gogit.PlainOpen(bare)
	if err != nil {
		t.Fatal(err)
	}
	src := &StackSource{Branch: wbBranch, ComposePath: "deploy/compose.yml", LastCommit: "old"}
	local := "services:\n  web:\n    image: nginx:2\n    environment:\n      API_TOKEN: local-secret-9c2e\n"
	var conflict *ConflictError
	if !errors.As(conflictFrom(repo, src, theirs, local), &conflict) {
		t.Fatal("no conflict")
	}
	c := conflict.Conflict
	for field, text := range map[string]string{"remote": c.Remote, "local": c.Local, "diff": c.Diff} {
		if strings.Contains(text, "remote-secret-7f3a") || strings.Contains(text, "local-secret-9c2e") {
			t.Fatalf("%s carries a credential in the clear: %q", field, text)
		}
		if !strings.Contains(text, envredact.Marker) {
			t.Fatalf("%s is not masked: %q", field, text)
		}
	}
	if !strings.Contains(c.Diff, "nginx:3") || !strings.Contains(c.Diff, "nginx:2") {
		t.Fatalf("the masked diff lost the real change: %q", c.Diff)
	}
}
