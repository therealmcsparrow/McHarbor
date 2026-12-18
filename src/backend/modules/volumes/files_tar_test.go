// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package volumes

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

type tarItem struct {
	name, link string
	typ        byte
	body       string
	size       int64
}

func buildTar(t *testing.T, items ...tarItem) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, it := range items {
		h := &tar.Header{Name: it.name, Typeflag: it.typ, Mode: 0o644, ModTime: time.Unix(1_700_000_000, 0), Linkname: it.link, Uid: 1000, Gid: 1000}
		if it.typ == tar.TypeReg {
			h.Size = int64(len(it.body))
			if it.size > 0 {
				h.Size = it.size
			}
		}
		if it.typ == tar.TypeDir {
			h.Mode = 0o755
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if it.typ == tar.TypeReg {
			body := it.body
			if it.size > 0 {
				body = strings.Repeat("x", int(it.size))
			}
			if _, err := io.WriteString(tw, body); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf
}

// TestListTarKeepsOnlyDirectChildren: descendants, the folder itself and names that would climb
// out are not listed; types, sizes, modes and link targets are.
func TestListTarKeepsOnlyDirectChildren(t *testing.T) {
	buf := buildTar(t,
		tarItem{name: "v/", typ: tar.TypeDir},
		tarItem{name: "v/a.txt", typ: tar.TypeReg, body: "hello"},
		tarItem{name: "v/sub/", typ: tar.TypeDir},
		tarItem{name: "v/sub/deep.txt", typ: tar.TypeReg, body: "x"},
		tarItem{name: "v/link", typ: tar.TypeSymlink, link: "/etc/passwd"},
		tarItem{name: "v/../escape", typ: tar.TypeReg, body: "x"},
		tarItem{name: "other/x", typ: tar.TypeReg, body: "x"},
	)
	got, err := listTar(buf, "v", defaultListLimits)
	if err != nil {
		t.Fatal(err)
	}
	if got.Truncated || len(got.Entries) != 3 {
		t.Fatalf("listing = %+v", got)
	}
	byName := map[string]FileEntry{}
	for _, e := range got.Entries {
		byName[e.Name] = e
	}
	if e := byName["a.txt"]; e.Type != FileTypeFile || e.Size != 5 || e.Mode != "0644" {
		t.Fatalf("a.txt = %+v", e)
	}
	if e := byName["sub"]; e.Type != FileTypeDir {
		t.Fatalf("sub = %+v", e)
	}
	if e := byName["link"]; e.Type != FileTypeSymlink || e.LinkTarget != "/etc/passwd" {
		t.Fatalf("link = %+v", e)
	}
	if got.owner.uid != 1000 || got.owner.gid != 1000 {
		t.Fatalf("owner = %+v", got.owner)
	}
}

// TestListTarCapsEntriesAndScanAndSaysSo: past 1,000 entries, or past the scan budget, the
// listing stops and is flagged truncated rather than reading on.
func TestListTarCapsEntriesAndScanAndSaysSo(t *testing.T) {
	items := []tarItem{{name: "v/", typ: tar.TypeDir}}
	for i := range maxListEntries + 5 {
		items = append(items, tarItem{name: fmt.Sprintf("v/f%05d", i), typ: tar.TypeReg, body: "x"})
	}
	got, err := listTar(buildTar(t, items...), "v", defaultListLimits)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Entries) != maxListEntries || !got.Truncated {
		t.Fatalf("entries %d truncated %v; want %d and true", len(got.Entries), got.Truncated, maxListEntries)
	}

	exact := []tarItem{{name: "v/", typ: tar.TypeDir}}
	for i := range maxListEntries {
		exact = append(exact, tarItem{name: fmt.Sprintf("v/f%05d", i), typ: tar.TypeReg, body: "x"})
	}
	if got, err := listTar(buildTar(t, exact...), "v", defaultListLimits); err != nil || got.Truncated {
		t.Fatalf("exactly %d entries: truncated %v err %v", maxListEntries, got.Truncated, err)
	}

	big := buildTar(t,
		tarItem{name: "v/", typ: tar.TypeDir},
		tarItem{name: "v/big", typ: tar.TypeReg, size: 64 << 10},
		tarItem{name: "v/after", typ: tar.TypeReg, body: "x"},
	)
	got, err = listTar(big, "v", listLimits{maxEntries: maxListEntries, maxScanBytes: 16 << 10})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Truncated {
		t.Fatal("a listing past its scan budget was not flagged truncated")
	}
}

// TestReadTarFileTakesOnlyTheRequestedEntryUnderTheCap: the single regular file named base is
// returned; a different name, a symlink, a folder or an oversize file is refused.
func TestReadTarFileTakesOnlyTheRequestedEntryUnderTheCap(t *testing.T) {
	_, body, err := readTarFile(buildTar(t, tarItem{name: "a.txt", typ: tar.TypeReg, body: "hello"}), "a.txt", 10)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(body)
	if err != nil || string(b) != "hello" {
		t.Fatalf("body = %q, %v", b, err)
	}
	refused := map[string]*bytes.Buffer{
		"other name": buildTar(t, tarItem{name: "b.txt", typ: tar.TypeReg, body: "x"}),
		"symlink":    buildTar(t, tarItem{name: "a.txt", typ: tar.TypeSymlink, link: "/etc/shadow"}),
		"folder":     buildTar(t, tarItem{name: "a.txt/", typ: tar.TypeDir}),
		"slip":       buildTar(t, tarItem{name: "../a.txt", typ: tar.TypeReg, body: "x"}),
	}
	for what, buf := range refused {
		if _, _, err := readTarFile(buf, "a.txt", 10); err == nil {
			t.Errorf("%s: accepted", what)
		}
	}
	if _, _, err := readTarFile(buildTar(t, tarItem{name: "a.txt", typ: tar.TypeReg, size: 11}), "a.txt", 10); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("oversize file: %v, want ErrFileTooLarge", err)
	}
}

// TestCopyFolderTarStopsAtTheCapAndDropsEscapes is the folder-download cap and sanitiser.
func TestCopyFolderTarStopsAtTheCapAndDropsEscapes(t *testing.T) {
	src := buildTar(t,
		tarItem{name: "d/", typ: tar.TypeDir},
		tarItem{name: "d/a", typ: tar.TypeReg, body: "aaaa"},
		tarItem{name: "d/../../etc/x", typ: tar.TypeReg, body: "x"},
		tarItem{name: "/abs", typ: tar.TypeReg, body: "x"},
		tarItem{name: "d/hard", typ: tar.TypeLink, link: "../../etc/shadow"},
		tarItem{name: "d/b", typ: tar.TypeReg, body: "bbbb"},
	)
	var out bytes.Buffer
	if err := copyFolderTar(&out, src, "d", 100, "d"); err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(&out)
	var names []string
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, h.Name)
	}
	if strings.Join(names, ",") != "d/,d/a,d/b" {
		t.Fatalf("names = %v", names)
	}

	over := buildTar(t, tarItem{name: "d/", typ: tar.TypeDir}, tarItem{name: "d/a", typ: tar.TypeReg, body: "aaaa"}, tarItem{name: "d/b", typ: tar.TypeReg, body: "bbbb"})
	if err := copyFolderTar(io.Discard, over, "d", 6, "d"); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("folder past the cap: %v, want ErrFileTooLarge", err)
	}
}

// TestFileTarHasExactlyOneSafeEntry: the archives built for writes carry one entry named as
// asked, owned as asked, and refuse a name that is not one element (no tar-slip).
func TestFileTarHasExactlyOneSafeEntry(t *testing.T) {
	var buf bytes.Buffer
	if err := writeFileTar(&buf, "a.txt", fileOwner{uid: 33, gid: 33, mode: 0o640}, strings.NewReader("hi"), 2); err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(&buf)
	h, err := tr.Next()
	if err != nil {
		t.Fatal(err)
	}
	if h.Name != "a.txt" || h.Uid != 33 || h.Gid != 33 || h.Mode != 0o640 || h.Size != 2 {
		t.Fatalf("header = %+v", h)
	}
	if _, err := tr.Next(); err != io.EOF {
		t.Fatalf("a second entry: %v", err)
	}
	for _, bad := range []string{"../a", "a/b", "/a", ".."} {
		if err := writeFileTar(io.Discard, bad, fileOwner{}, strings.NewReader(""), 0); !errors.Is(err, ErrFileNameInvalid) {
			t.Errorf("writeFileTar(%q) = %v", bad, err)
		}
	}
	if err := writeFileTar(io.Discard, "short", fileOwner{}, strings.NewReader("a"), 5); err == nil {
		t.Fatal("a body shorter than its declared size was archived")
	}
}
