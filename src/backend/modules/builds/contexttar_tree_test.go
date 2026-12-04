// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"errors"
	"io"
	"testing"
	"time"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage/memory"
)

// TestContextFromACraftedTreeIsRefused builds the commit a hostile repository can push: a
// tree holding b as both a link to .. and a directory, nested twice. The tree walk emits
// the chain a/b -> .., a/b/c -> .., a/b/c/evil, and the tar writer must refuse it.
func TestContextFromACraftedTreeIsRefused(t *testing.T) {
	st := memory.NewStorage()
	blob := func(s string) plumbing.Hash {
		t.Helper()
		o := st.NewEncodedObject()
		o.SetType(plumbing.BlobObject)
		w, err := o.Writer()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(s)); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		h, err := st.SetEncodedObject(o)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	tree := func(entries ...object.TreeEntry) plumbing.Hash {
		t.Helper()
		o := st.NewEncodedObject()
		if err := (&object.Tree{Entries: entries}).Encode(o); err != nil {
			t.Fatal(err)
		}
		h, err := st.SetEncodedObject(o)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	up := blob("..")
	c := tree(object.TreeEntry{Name: "evil", Mode: filemode.Regular, Hash: blob("x")})
	b := tree(object.TreeEntry{Name: "c", Mode: filemode.Symlink, Hash: up}, object.TreeEntry{Name: "c", Mode: filemode.Dir, Hash: c})
	a := tree(object.TreeEntry{Name: "b", Mode: filemode.Symlink, Hash: up}, object.TreeEntry{Name: "b", Mode: filemode.Dir, Hash: b})
	root := tree(object.TreeEntry{Name: "Dockerfile", Mode: filemode.Regular, Hash: blob("FROM alpine\n")}, object.TreeEntry{Name: "a", Mode: filemode.Dir, Hash: a})
	co := st.NewEncodedObject()
	if err := (&object.Commit{TreeHash: root, Message: "x"}).Encode(co); err != nil {
		t.Fatal(err)
	}
	ch, err := st.SetEncodedObject(co)
	if err != nil {
		t.Fatal(err)
	}
	commit, err := object.GetCommit(st, ch)
	if err != nil {
		t.Fatal(err)
	}
	files, err := contextFiles(commit, "", "Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeContextTar(io.Discard, files, defaultContextLimits(), time.Unix(0, 0)); !errors.Is(err, ErrContextEscape) {
		t.Fatalf("got %v, want ErrContextEscape", err)
	}
}
