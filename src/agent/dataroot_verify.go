// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"iter"
	"slices"
	"strings"
)

// Entry types of a manifest line. Devices, FIFOs and sockets are never copied, so they never appear.
const (
	manifestTypeDir     = "dir"
	manifestTypeFile    = "file"
	manifestTypeSymlink = "symlink"
)

// manifestMaxMismatches bounds the mismatch list a verify returns; the rest are counted.
const manifestMaxMismatches = 100

// manifestBlockSlack is how far a file's allocation may exceed its source's before it counts as
// densified: filesystems differ in block size and inline storage, a dense copy of a sparse file does not.
const manifestBlockSlack = 64 << 10

// xattrDigest is one extended attribute, its value hashed so a manifest never carries an ACL or a capability verbatim.
type xattrDigest struct {
	Name   string `json:"name"`
	Sha256 string `json:"sha256"`
}

// manifestEntry is one line of a verify manifest. Path is relative to the item folder ("." for
// the folder itself); HardLink names the first path sharing this inode in walk order.
type manifestEntry struct {
	Path     string        `json:"path"`
	Type     string        `json:"type"`
	Mode     uint32        `json:"mode"`
	UID      uint32        `json:"uid"`
	GID      uint32        `json:"gid"`
	Size     int64         `json:"size,omitempty"`
	MtimeNs  int64         `json:"mtimeNs"`
	Sha256   string        `json:"sha256,omitempty"`
	Xattrs   []xattrDigest `json:"xattrs,omitempty"`
	Link     string        `json:"link,omitempty"`
	HardLink string        `json:"hardLink,omitempty"`
	Blocks   int64         `json:"blocks,omitempty"`
}

// cmpManifestPath orders paths the way the walk visits them: component by component, so a
// folder's contents come before its next sibling, with "." first.
func cmpManifestPath(a, b string) int {
	if a == b {
		return 0
	}
	if a == "." {
		return -1
	}
	if b == "." {
		return 1
	}
	return slices.Compare(strings.Split(a, "/"), strings.Split(b, "/"))
}

// diffManifestEntry lists the fields in which got differs from want. checkBlocks adds the
// densified-sparse-file test, which only means something between a source and its fresh copy.
func diffManifestEntry(want, got manifestEntry, checkBlocks bool) []string {
	var d []string
	add := func(field string, w, g any) { d = append(d, fmt.Sprintf("%s: %s %v != %v", want.Path, field, w, g)) }
	if want.Type != got.Type {
		add("type", want.Type, got.Type)
		return d
	}
	if want.Type != manifestTypeSymlink && want.Mode != got.Mode {
		add("mode", fmt.Sprintf("%o", want.Mode), fmt.Sprintf("%o", got.Mode))
	}
	if want.UID != got.UID {
		add("uid", want.UID, got.UID)
	}
	if want.GID != got.GID {
		add("gid", want.GID, got.GID)
	}
	if want.Size != got.Size {
		add("size", want.Size, got.Size)
	}
	if want.MtimeNs != got.MtimeNs {
		add("mtime", want.MtimeNs, got.MtimeNs)
	}
	if want.Sha256 != got.Sha256 {
		add("sha256", want.Sha256, got.Sha256)
	}
	if !slices.Equal(want.Xattrs, got.Xattrs) {
		add("xattrs", len(want.Xattrs), len(got.Xattrs))
	}
	if want.Link != got.Link {
		add("link", want.Link, got.Link)
	}
	if want.HardLink != got.HardLink {
		add("hardLink", want.HardLink, got.HardLink)
	}
	if checkBlocks && want.Type == manifestTypeFile {
		limit := (want.Blocks*512+manifestBlockSlack-1)/manifestBlockSlack*manifestBlockSlack + manifestBlockSlack
		if got.Blocks*512 > limit {
			add("allocated bytes", want.Blocks*512, got.Blocks*512)
		}
	}
	return d
}

// diffSealedEntry compares an old copy after its seal with its manifest: every write bit is gone
// from what is not a symlink, and allocation is not compared.
func diffSealedEntry(want, got manifestEntry) []string {
	if want.Type != manifestTypeSymlink {
		want.Mode = sealedMode(want.Mode)
	}
	return diffManifestEntry(want, got, false)
}

// sealedMode is mode with every write bit removed.
func sealedMode(mode uint32) uint32 { return mode &^ 0o222 }

// mergeManifest walks src and dst in lockstep, calls emit for every src entry and returns the
// count of src entries and the differences diff finds, capped at manifestMaxMismatches.
func mergeManifest(ctx context.Context, src, dst iter.Seq2[manifestEntry, error], diff func(want, got manifestEntry) []string,
	emit func(manifestEntry) error) (int64, []string, error) {
	nextSrc, stopSrc := iter.Pull2(src)
	defer stopSrc()
	nextDst, stopDst := iter.Pull2(dst)
	defer stopDst()

	var entries int64
	var mism []string
	extra := 0
	report := func(lines ...string) {
		for _, l := range lines {
			if len(mism) < manifestMaxMismatches {
				mism = append(mism, l)
			} else {
				extra++
			}
		}
	}
	pull := func(next func() (manifestEntry, error, bool)) (manifestEntry, bool, error) {
		e, err, ok := next()
		if err != nil {
			return manifestEntry{}, false, err
		}
		return e, ok, nil
	}
	a, okA, err := pull(nextSrc)
	if err != nil {
		return entries, nil, err
	}
	b, okB, err := pull(nextDst)
	if err != nil {
		return entries, nil, err
	}
	for okA || okB {
		if ctx.Err() != nil {
			return entries, nil, &dataRootOpError{Code: dataRootCodeCancelled}
		}
		c := 0
		switch {
		case !okB:
			c = -1
		case !okA:
			c = 1
		default:
			c = cmpManifestPath(a.Path, b.Path)
		}
		if c <= 0 {
			entries++
			if emit != nil {
				if err := emit(a); err != nil {
					return entries, nil, err
				}
			}
		}
		switch {
		case c < 0:
			report(a.Path + ": missing")
		case c > 0:
			report(b.Path + ": unexpected")
		default:
			report(diff(a, b)...)
		}
		if c <= 0 {
			if a, okA, err = pull(nextSrc); err != nil {
				return entries, nil, err
			}
		}
		if c >= 0 {
			if b, okB, err = pull(nextDst); err != nil {
				return entries, nil, err
			}
		}
	}
	if extra > 0 {
		mism = append(mism, fmt.Sprintf("and %d more", extra))
	}
	return entries, mism, nil
}

// manifestWriter writes JSONL lines while hashing exactly the bytes written.
type manifestWriter struct {
	buf *bufio.Writer
	sum hash.Hash
	enc *json.Encoder
}

func newManifestWriter(w io.Writer) *manifestWriter {
	sum := sha256.New()
	buf := bufio.NewWriter(io.MultiWriter(w, sum))
	return &manifestWriter{buf: buf, sum: sum, enc: json.NewEncoder(buf)}
}

func (m *manifestWriter) write(e manifestEntry) error { return m.enc.Encode(e) }

// finish flushes and returns the SHA-256 of the whole manifest, hex encoded.
func (m *manifestWriter) finish() (string, error) {
	if err := m.buf.Flush(); err != nil {
		return "", err
	}
	return hex.EncodeToString(m.sum.Sum(nil)), nil
}

// readManifestLines decodes a JSONL manifest one entry at a time, so a large tree is never held in memory.
func readManifestLines(r io.Reader) iter.Seq2[manifestEntry, error] {
	return func(yield func(manifestEntry, error) bool) {
		dec := json.NewDecoder(bufio.NewReader(r))
		for {
			var e manifestEntry
			err := dec.Decode(&e)
			if err == io.EOF {
				return
			}
			if err != nil {
				yield(manifestEntry{}, err)
				return
			}
			if !yield(e, nil) {
				return
			}
		}
	}
}

// sha256Reader hashes r to its end.
func sha256Reader(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
