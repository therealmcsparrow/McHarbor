// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/fnv"
	"testing"
)

const metaLen = boltPageHeader + boltMetaSumBytes + 8

// newestMeta returns a copy of the valid meta page (header included) with the higher txid.
func newestMeta(t *testing.T, raw []byte, pageSize int) []byte {
	t.Helper()
	best := -1
	var bestTx uint64
	for i := 0; i < 2; i++ {
		buf := raw[i*pageSize : i*pageSize+metaLen]
		if !boltMetaValid(buf) {
			continue
		}
		if tx := binary.LittleEndian.Uint64(buf[boltPageHeader+48:]); best < 0 || tx > bestTx {
			best, bestTx = i, tx
		}
	}
	if best < 0 {
		t.Fatal("the fixture has no valid meta")
	}
	return append([]byte(nil), raw[best*pageSize:best*pageSize+metaLen]...)
}

// writeMeta writes tmpl at off with the given stated page size, root and txid, and a correct
// checksum, so bbolt's Meta.Validate accepts it.
func writeMeta(raw []byte, off int, tmpl []byte, statedPageSize uint32, root, txid uint64) {
	m := append([]byte(nil), tmpl...)
	meta := m[boltPageHeader:]
	binary.LittleEndian.PutUint32(meta[8:], statedPageSize)
	binary.LittleEndian.PutUint64(meta[16:], root)
	binary.LittleEndian.PutUint64(meta[48:], txid)
	h := fnv.New64a()
	h.Write(meta[:boltMetaSumBytes]) //nolint:errcheck,gosec // hash.Hash.Write never returns an error
	binary.LittleEndian.PutUint64(meta[boltMetaSumBytes:], h.Sum64())
	copy(raw[off:], m)
}

// TestMetaAtBboltsOwnPageSizeIsWalked is the reviewer's case: a clean meta 0 at txid 10, and a
// valid meta 1 at txid 11 that states page size 8192 while sitting at 4096. bbolt takes the page
// size from meta 0, reads meta 1 at 4096 without comparing, and prefers it, so its tree is the
// one bbolt walks: hostile means refused, clean means read.
func TestMetaAtBboltsOwnPageSizeIsWalked(t *testing.T) {
	clean, pageSize, _ := branchFixture(t)
	_, selfRef := corruptFixtures(t)
	for name, c := range map[string]struct {
		raw     []byte
		hostile bool
	}{"hostile": {selfRef, true}, "clean": {clean, false}} {
		raw := append([]byte(nil), c.raw...)
		tmpl := newestMeta(t, raw, pageSize)
		root := binary.LittleEndian.Uint64(tmpl[boltPageHeader+16:])
		leaf := uint64(leafPageOffset(t, raw, pageSize) / pageSize)
		writeMeta(raw, 0, tmpl, uint32(pageSize), leaf, 10)
		writeMeta(raw, pageSize, tmpl, 8192, root, 11)
		p := writeDB(t, raw)
		verr := validateBoltFile(p)
		_, rerr := readPortainerDB(context.Background(), p, "")
		if c.hostile {
			if !errors.Is(verr, ErrDatabaseCorrupt) || !errors.Is(rerr, ErrDatabaseCorrupt) {
				t.Fatalf("%s: must be refused: validator %v, reader %v", name, verr, rerr)
			}
			continue
		}
		if verr != nil || rerr != nil {
			t.Fatalf("%s: must be read: validator %v, reader %v", name, verr, rerr)
		}
	}
}

// TestProbedMetaDecidesThePageSize: meta 0 is garbage and a valid meta found by bbolt's probe at
// 2 KiB states the page size; bbolt then reads meta 1 at that size. That tree is refused when
// hostile and read when clean.
func TestProbedMetaDecidesThePageSize(t *testing.T) {
	clean, pageSize, _ := branchFixture(t)
	_, selfRef := corruptFixtures(t)
	for name, c := range map[string]struct {
		raw     []byte
		hostile bool
	}{"hostile": {selfRef, true}, "clean": {clean, false}} {
		raw := append([]byte(nil), c.raw...)
		tmpl := newestMeta(t, raw, pageSize)
		root := binary.LittleEndian.Uint64(tmpl[boltPageHeader+16:])
		tx := binary.LittleEndian.Uint64(tmpl[boltPageHeader+48:])
		copy(raw[boltPageHeader:metaLen], make([]byte, metaLen-boltPageHeader)) // meta 0 is garbage now
		writeMeta(raw, 2048, tmpl, uint32(pageSize), root, tx)                  // found by the 2 KiB probe
		writeMeta(raw, pageSize, tmpl, uint32(pageSize), root, tx)              // meta 1 at that size
		ps, err := boltPageSize(bytes.NewReader(raw), int64(len(raw)), 16384)
		if err != nil || ps != int64(pageSize) {
			t.Fatalf("%s: the probed meta must decide the page size: %d %v", name, ps, err)
		}
		p := writeDB(t, raw)
		verr := validateBoltFile(p)
		_, rerr := readPortainerDB(context.Background(), p, "")
		if c.hostile {
			if !errors.Is(verr, ErrDatabaseCorrupt) || !errors.Is(rerr, ErrDatabaseCorrupt) {
				t.Fatalf("%s: must be refused: validator %v, reader %v", name, verr, rerr)
			}
			continue
		}
		if verr != nil || rerr != nil {
			t.Fatalf("%s: must be read: validator %v, reader %v", name, verr, rerr)
		}
	}
}

// TestMetaValidationMatchesBbolt: magic, version 2 and the FNV-64a checksum must all hold.
func TestMetaValidationMatchesBbolt(t *testing.T) {
	raw, pageSize, _ := branchFixture(t)
	good := newestMeta(t, raw, pageSize)
	if !boltMetaValid(good) {
		t.Fatal("a meta bbolt wrote must validate")
	}
	for name, mutate := range map[string]func([]byte){
		"magic":    func(m []byte) { m[boltPageHeader] ^= 0xff },
		"version":  func(m []byte) { binary.LittleEndian.PutUint32(m[boltPageHeader+4:], 3) },
		"checksum": func(m []byte) { m[boltPageHeader+boltMetaSumBytes] ^= 0x01 },
		"txid":     func(m []byte) { m[boltPageHeader+48] ^= 0x01 },
	} {
		m := append([]byte(nil), good...)
		mutate(m)
		if boltMetaValid(m) {
			t.Fatalf("a meta with a changed %s must not validate", name)
		}
	}
}

// TestPageSizeFallsBackToTheOSPageSize: with no valid meta at 0 or at any probe offset but a
// readable page, bbolt uses the OS page size; with nothing readable it refuses.
func TestPageSizeFallsBackToTheOSPageSize(t *testing.T) {
	raw := make([]byte, 4096+metaLen)
	tmpl := make([]byte, metaLen)
	binary.LittleEndian.PutUint32(tmpl[boltPageHeader:], boltMagic)
	binary.LittleEndian.PutUint32(tmpl[boltPageHeader+4:], boltVersion)
	binary.LittleEndian.PutUint64(tmpl[boltPageHeader+40:], 3)
	writeMeta(raw, 4096, tmpl, 16384, 2, 1) // past the probe range of so small a file
	for _, osSize := range []int64{4096, 16384} {
		ps, err := boltPageSize(bytes.NewReader(raw), int64(len(raw)), osSize)
		if err != nil || ps != osSize {
			t.Fatalf("OS page size %d: got %d %v", osSize, ps, err)
		}
	}
	metas, err := boltMetas(bytes.NewReader(raw), 4096)
	if err != nil || len(metas) != 1 || metas[0].hwm != 3 {
		t.Fatalf("meta 1 at the OS page size: %+v %v", metas, err)
	}
	if _, err := boltPageSize(bytes.NewReader(make([]byte, 100)), 100, 4096); !errors.Is(err, ErrDatabaseCorrupt) {
		t.Fatalf("nothing readable: %v", err)
	}
}
