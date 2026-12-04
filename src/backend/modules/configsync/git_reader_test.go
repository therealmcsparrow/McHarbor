// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/go-git/go-billy/v5/memfs"
	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage/memory"
)

func commitFiles(t *testing.T, repo *gogit.Repository, files map[string]string, links map[string]string) string {
	t.Helper()
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		f, err := wt.Filesystem.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := wt.Add(name); err != nil {
			t.Fatal(err)
		}
	}
	for name, target := range links {
		if err := wt.Filesystem.Symlink(target, name); err != nil {
			t.Fatal(err)
		}
		if _, err := wt.Add(name); err != nil {
			t.Fatal(err)
		}
	}
	hash, err := wt.Commit("config", &gogit.CommitOptions{Author: &object.Signature{Name: "t", Email: "t@example.invalid", When: time.Now()}})
	if err != nil {
		t.Fatal(err)
	}
	return hash.String()
}

func TestSnapshotReadsOnlyYAMLUnderTheDirAtTheCommit(t *testing.T) {
	repo, err := gogit.Init(memory.NewStorage(), memfs.New())
	if err != nil {
		t.Fatal(err)
	}
	first := commitFiles(t, repo, map[string]string{
		"config/roles/a.yaml":    "one",
		"config/stacks/b.yml":    "two",
		"config/README.md":       "skip",
		"other/c.yaml":           "outside",
		"configuration/d.yaml":   "prefix lookalike",
		"config/nested/x/e.yaml": "deep",
	}, map[string]string{"config/link.yaml": "/etc/passwd"})
	second := commitFiles(t, repo, map[string]string{"config/roles/a.yaml": "changed"}, nil)

	snap, err := snapshotAt(repo, first, "config")
	if err != nil {
		t.Fatal(err)
	}
	if snap.Commit != first {
		t.Fatalf("commit = %s, want %s", snap.Commit, first)
	}
	var names []string
	for _, f := range snap.Files {
		names = append(names, f.Name)
		if f.Name == "roles/a.yaml" && string(f.Data) != "one" {
			t.Fatalf("read %q at the first commit", f.Data)
		}
	}
	sort.Strings(names)
	want := []string{"nested/x/e.yaml", "roles/a.yaml", "stacks/b.yml"}
	if len(names) != len(want) {
		t.Fatalf("files = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("files = %v, want %v", names, want)
		}
	}

	head, err := snapshotAt(repo, "", "config")
	if err != nil {
		t.Fatal(err)
	}
	if head.Commit != second {
		t.Fatalf("head = %s, want %s", head.Commit, second)
	}
	if _, err := snapshotAt(repo, "0123456789abcdef0123456789abcdef01234567", "config"); !errors.Is(err, ErrGitCommitMissing) {
		t.Fatalf("unknown commit = %v, want ErrGitCommitMissing", err)
	}
}
