// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5/plumbing/filemode"
)

func regular(name, content string) treeFile {
	return treeFile{
		name: name, mode: filemode.Regular, size: int64(len(content)),
		open: func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(content)), nil },
	}
}

func symlink(name, target string) treeFile {
	return treeFile{name: name, mode: filemode.Symlink, target: func() (string, error) { return target, nil }}
}

func TestContextTarKeepsFilesAndInternalSymlinks(t *testing.T) {
	var buf bytes.Buffer
	files := []treeFile{
		regular("Dockerfile", "FROM scratch\n"),
		regular("src/main.go", "package main\n"),
		symlink("src/link", "main.go"),
		symlink("docs/up", "../src/main.go"),
	}
	if err := writeContextTar(&buf, files, defaultContextLimits(), time.Unix(0, 0)); err != nil {
		t.Fatalf("writeContextTar failed: %v", err)
	}
	tr := tar.NewReader(&buf)
	var names []string
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("reading tar: %v", err)
		}
		names = append(names, h.Name)
	}
	if strings.Join(names, ",") != "Dockerfile,src/main.go,src/link,docs/up" {
		t.Fatalf("tar entries = %v", names)
	}
}

func TestContextTarRefusesEscapingSymlinks(t *testing.T) {
	cases := [][2]string{
		{"sub/link", "../../etc/passwd"},
		{"sub/link", "/etc/shadow"},
		{"link", "a/../../.."},
		{"link", ".."},
		{"sub/link", `..\..\x`},
		{"sub/link", ""},
	}
	for _, c := range cases {
		files := []treeFile{regular("Dockerfile", "FROM scratch\n"), symlink(c[0], c[1])}
		err := writeContextTar(io.Discard, files, defaultContextLimits(), time.Unix(0, 0))
		if !errors.Is(err, ErrContextEscape) {
			t.Errorf("symlink %s -> %q: got %v, want ErrContextEscape", c[0], c[1], err)
		}
	}
}

func TestContextTarRefusesEscapingNames(t *testing.T) {
	err := writeContextTar(io.Discard, []treeFile{regular("../evil", "x")}, defaultContextLimits(), time.Unix(0, 0))
	if !errors.Is(err, ErrContextEscape) {
		t.Fatalf("got %v, want ErrContextEscape", err)
	}
}

func TestContextTarEnforcesLimits(t *testing.T) {
	small := contextLimits{maxBytes: 10, maxFiles: 2}
	err := writeContextTar(io.Discard, []treeFile{regular("a", "123456"), regular("b", "123456")}, small, time.Unix(0, 0))
	if !errors.Is(err, ErrContextTooLarge) {
		t.Fatalf("byte limit: got %v", err)
	}
	err = writeContextTar(io.Discard, []treeFile{regular("a", ""), regular("b", ""), regular("c", "")}, small, time.Unix(0, 0))
	if !errors.Is(err, ErrContextTooLarge) {
		t.Fatalf("file limit: got %v", err)
	}
}

// TestContextTarRefusesEntriesBelowASymlink: each link passes checkSymlink on its own, but
// on disk a/b -> .. and a/b/c -> .. chain out of the context, so a/b/c/evil lands outside.
// Any entry under a link is refused, whichever comes first in the tree walk.
func TestContextTarRefusesEntriesBelowASymlink(t *testing.T) {
	cases := map[string][]treeFile{
		"chain":              {symlink("a/b", ".."), symlink("a/b/c", ".."), regular("a/b/c/evil", "x")},
		"file below a link":  {symlink("a/b", "."), regular("a/b/x", "x")},
		"file before a link": {regular("a/b/x", "x"), symlink("a/b", ".")},
		"link below a link":  {symlink("a", "."), symlink("a/c", "..")},
	}
	for name, files := range cases {
		files = append([]treeFile{regular("Dockerfile", "FROM scratch\n")}, files...)
		err := writeContextTar(io.Discard, files, defaultContextLimits(), time.Unix(0, 0))
		if !errors.Is(err, ErrContextEscape) {
			t.Errorf("%s: got %v, want ErrContextEscape", name, err)
		}
	}
}

// TestContextTarRefusesDuplicateNames: a git tree can carry the same name twice (a link and
// a directory), which is how a chained link reaches a tar extractor.
func TestContextTarRefusesDuplicateNames(t *testing.T) {
	cases := map[string][]treeFile{
		"two files":         {regular("Dockerfile", "FROM scratch\n"), regular("Dockerfile", "FROM alpine\n")},
		"a link and a file": {regular("Dockerfile", "FROM scratch\n"), symlink("x", "Dockerfile"), regular("x", "y")},
		"same after clean":  {regular("Dockerfile", "FROM scratch\n"), regular("x", "1"), regular("./x", "2")},
	}
	for name, files := range cases {
		err := writeContextTar(io.Discard, files, defaultContextLimits(), time.Unix(0, 0))
		if !errors.Is(err, ErrContextEscape) {
			t.Errorf("%s: got %v, want ErrContextEscape", name, err)
		}
	}
}
