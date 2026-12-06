// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"iter"
	"slices"
	"strings"
	"testing"
)

func seqOf(entries ...manifestEntry) iter.Seq2[manifestEntry, error] {
	return func(yield func(manifestEntry, error) bool) {
		for _, e := range entries {
			if !yield(e, nil) {
				return
			}
		}
	}
}

func fileEntry(p string) manifestEntry {
	return manifestEntry{Path: p, Type: manifestTypeFile, Mode: 0o644, UID: 1, GID: 2, Size: 3, MtimeNs: 4, Sha256: "aa", Blocks: 8}
}

func TestManifestPathOrderFollowsTheWalk(t *testing.T) {
	// The walk visits a directory's children before its next sibling, so "a/b" sorts before
	// "a.txt" even though '/' > '.' in a plain string compare.
	ordered := []string{".", "a", "a/b", "a/b/c", "a.txt", "b"}
	for i := 0; i+1 < len(ordered); i++ {
		if cmpManifestPath(ordered[i], ordered[i+1]) >= 0 {
			t.Errorf("%q should sort before %q", ordered[i], ordered[i+1])
		}
		if cmpManifestPath(ordered[i+1], ordered[i]) <= 0 {
			t.Errorf("%q should sort after %q", ordered[i+1], ordered[i])
		}
	}
	if cmpManifestPath("a/b", "a/b") != 0 {
		t.Error("equal paths do not compare equal")
	}
}

func TestManifestDiffReportsEveryField(t *testing.T) {
	base := fileEntry("f")
	base.Xattrs = []xattrDigest{{Name: "user.a", Sha256: "11"}}
	if d := diffManifestEntry(base, base, true); len(d) != 0 {
		t.Fatalf("identical entries differ: %v", d)
	}
	mutations := map[string]func(e *manifestEntry){
		"type":     func(e *manifestEntry) { e.Type = manifestTypeDir },
		"mode":     func(e *manifestEntry) { e.Mode = 0o600 },
		"uid":      func(e *manifestEntry) { e.UID = 9 },
		"gid":      func(e *manifestEntry) { e.GID = 9 },
		"size":     func(e *manifestEntry) { e.Size = 4 },
		"mtime":    func(e *manifestEntry) { e.MtimeNs = 5 },
		"sha256":   func(e *manifestEntry) { e.Sha256 = "bb" },
		"xattrs":   func(e *manifestEntry) { e.Xattrs = []xattrDigest{{Name: "user.a", Sha256: "22"}} },
		"link":     func(e *manifestEntry) { e.Link = "/elsewhere" },
		"hardLink": func(e *manifestEntry) { e.HardLink = "g" },
	}
	for field, mutate := range mutations {
		other := base
		other.Xattrs = slices.Clone(base.Xattrs)
		mutate(&other)
		d := diffManifestEntry(base, other, true)
		if len(d) == 0 || !strings.Contains(strings.Join(d, ";"), field) {
			t.Errorf("a %s change gave %v", field, d)
		}
	}
}

func TestManifestDiffAllocatedBlocks(t *testing.T) {
	sparse := fileEntry("sparse")
	sparse.Size = 1 << 30
	sparse.Blocks = 8
	dense := sparse
	dense.Blocks = (1 << 30) / 512
	if d := diffManifestEntry(sparse, dense, true); len(d) == 0 {
		t.Fatal("a sparse file copied dense was not reported")
	}
	if d := diffManifestEntry(sparse, dense, false); len(d) != 0 {
		t.Fatalf("the blocks check ran when it was off: %v", d)
	}
	inline := fileEntry("small")
	inline.Blocks = 0
	onExt4 := inline
	onExt4.Blocks = 8
	if d := diffManifestEntry(inline, onExt4, true); len(d) != 0 {
		t.Fatalf("a small file landing in one block was reported: %v", d)
	}
}

func TestMergeManifestReportsMissingAndUnexpected(t *testing.T) {
	src := seqOf(manifestEntry{Path: ".", Type: manifestTypeDir}, fileEntry("a"), fileEntry("b"))
	dst := seqOf(manifestEntry{Path: ".", Type: manifestTypeDir}, fileEntry("b"), fileEntry("c"))
	var emitted []string
	n, mism, err := mergeManifest(context.Background(), src, dst, func(a, b manifestEntry) []string { return diffManifestEntry(a, b, true) },
		func(e manifestEntry) error { emitted = append(emitted, e.Path); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 || !slices.Equal(emitted, []string{".", "a", "b"}) {
		t.Fatalf("entries %d emitted %v", n, emitted)
	}
	joined := strings.Join(mism, "\n")
	if !strings.Contains(joined, "a: missing") || !strings.Contains(joined, "c: unexpected") || len(mism) != 2 {
		t.Fatalf("mismatches %v", mism)
	}
}

func TestMergeManifestCapsTheMismatchList(t *testing.T) {
	var src []manifestEntry
	for i := 0; i < manifestMaxMismatches+20; i++ {
		src = append(src, fileEntry("f"+strings.Repeat("x", i)))
	}
	_, mism, err := mergeManifest(context.Background(), seqOf(src...), seqOf(), func(a, b manifestEntry) []string { return nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(mism) != manifestMaxMismatches+1 || !strings.Contains(mism[len(mism)-1], "20 more") {
		t.Fatalf("got %d mismatches, last %q", len(mism), mism[len(mism)-1])
	}
}

func TestSealedExpectationAllowsOnlyTheRemovedWriteBits(t *testing.T) {
	want := fileEntry("f")
	got := want
	got.Mode = 0o444
	if d := diffSealedEntry(want, got); len(d) != 0 {
		t.Fatalf("a sealed file was reported: %v", d)
	}
	got.Mode = 0o644
	if d := diffSealedEntry(want, got); len(d) == 0 {
		t.Fatal("an old copy that lost its seal was not reported")
	}
	got = want
	got.Mode = 0o444
	got.Blocks = 999999
	if d := diffSealedEntry(want, got); len(d) != 0 {
		t.Fatalf("the re-hash compared allocated blocks: %v", d)
	}
	link := manifestEntry{Path: "l", Type: manifestTypeSymlink, Mode: 0o777, Link: "/etc/shadow"}
	if d := diffSealedEntry(link, link); len(d) != 0 {
		t.Fatalf("a symlink (never sealed) was reported: %v", d)
	}
}

func TestManifestJSONLRoundTrip(t *testing.T) {
	in := []manifestEntry{{Path: ".", Type: manifestTypeDir, Mode: 0o755}, fileEntry("a"), {Path: "l", Type: manifestTypeSymlink, Link: "x"}}
	var buf bytes.Buffer
	w := newManifestWriter(&buf)
	for _, e := range in {
		if err := w.write(e); err != nil {
			t.Fatal(err)
		}
	}
	sum, err := w.finish()
	if err != nil {
		t.Fatal(err)
	}
	raw := sha256.Sum256(buf.Bytes())
	if sum != hex.EncodeToString(raw[:]) {
		t.Fatalf("manifest sha %s does not match its bytes", sum)
	}
	if lines := strings.Count(buf.String(), "\n"); lines != len(in) {
		t.Fatalf("%d lines for %d entries", lines, len(in))
	}
	var out []manifestEntry
	for e, err := range readManifestLines(bytes.NewReader(buf.Bytes())) {
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	if len(out) != len(in) || out[1].Sha256 != "aa" || out[2].Link != "x" {
		t.Fatalf("round trip gave %+v", out)
	}
}
