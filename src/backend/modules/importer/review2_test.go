// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"context"
	"encoding/binary"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// leafPageOffset finds a leaf page in a fixture, for a meta to point at as a harmless root.
func leafPageOffset(t *testing.T, raw []byte, pageSize int) int {
	t.Helper()
	for off := 2 * pageSize; off+pageSize <= len(raw); off += pageSize {
		if int(binary.LittleEndian.Uint64(raw[off:]))*pageSize == off && binary.LittleEndian.Uint16(raw[off+8:]) == boltLeafFlag {
			return off
		}
	}
	t.Fatal("the fixture has no leaf page")
	return 0
}

// TestEveryMetaPageIsValidated is the reviewer's case: the meta with the higher transaction id
// has a bad checksum and points at a clean tree, so bbolt falls back to the valid meta with the
// lower id, whose tree is hostile. The validator must walk that tree too and refuse the file.
func TestEveryMetaPageIsValidated(t *testing.T) {
	_, selfRef := corruptFixtures(t)
	raw := append([]byte(nil), selfRef...)
	pageSize := int(binary.LittleEndian.Uint32(raw[boltPageHeader+8:]))
	txid := func(i int) uint64 { return binary.LittleEndian.Uint64(raw[i*pageSize+boltPageHeader+48:]) }
	valid := 0
	if txid(1) > txid(0) {
		valid = 1
	}
	stale := 1 - valid
	// Overwrite the stale meta with the valid one's fields, a higher txid and a clean root, and
	// leave its checksum as it was, so bbolt rejects it and reads the valid (hostile) meta.
	vm := raw[valid*pageSize+boltPageHeader : valid*pageSize+boltPageHeader+64]
	sm := raw[stale*pageSize+boltPageHeader : stale*pageSize+boltPageHeader+64]
	oldChecksum := binary.LittleEndian.Uint64(sm[56:])
	copy(sm, vm)
	binary.LittleEndian.PutUint64(sm[48:], txid(valid)+1)
	binary.LittleEndian.PutUint64(sm[16:], uint64(leafPageOffset(t, raw, pageSize)/pageSize))
	binary.LittleEndian.PutUint64(sm[56:], oldChecksum)

	p := writeDB(t, raw)
	if err := validateBoltFile(p); !errors.Is(err, ErrDatabaseCorrupt) {
		t.Fatalf("the hostile tree behind the lower-txid meta must be refused: %v", err)
	}
	if _, err := readPortainerDB(context.Background(), p, ""); !errors.Is(err, ErrDatabaseCorrupt) {
		t.Fatalf("through the child: %v", err)
	}
}

// overlappingInline builds a leaf page with two bucket entries whose inline buckets are the same
// bytes, nested depth levels deep: 2^depth walks without a work budget.
func overlappingInline(depth int) []byte {
	page := make([]byte, boltPageHeader) // an empty leaf
	binary.LittleEndian.PutUint16(page[8:], boltLeafFlag)
	for d := 0; d < depth; d++ {
		next := make([]byte, boltPageHeader+2*boltLeafElem+boltBucketHeader+len(page))
		binary.LittleEndian.PutUint16(next[8:], boltLeafFlag)
		binary.LittleEndian.PutUint16(next[10:], 2)
		valueAt := boltPageHeader + 2*boltLeafElem
		for i := 0; i < 2; i++ {
			at := boltPageHeader + i*boltLeafElem
			binary.LittleEndian.PutUint32(next[at:], boltBucketLeafFlag)
			binary.LittleEndian.PutUint32(next[at+4:], uint32(valueAt-at))
			binary.LittleEndian.PutUint32(next[at+8:], 0)
			binary.LittleEndian.PutUint32(next[at+12:], uint32(boltBucketHeader+len(page)))
		}
		copy(next[valueAt+boltBucketHeader:], page)
		page = next
	}
	return page
}

// TestOverlappingInlineBucketsHitTheWorkBudget: inline buckets that share their bytes cannot
// make the check exponential; it stops on the budget, quickly.
func TestOverlappingInlineBucketsHitTheWorkBudget(t *testing.T) {
	page := overlappingInline(40)
	done := make(chan error, 1)
	// goroutine lifecycle: it returns when the walk returns; the test fails if that takes too long.
	go func() {
		b := &boltFile{visited: map[uint64]bool{}, budget: boltWorkBudget}
		done <- b.walkBytes(page, 0)
	}()
	select {
	case err := <-done:
		if !errors.Is(err, ErrDatabaseCorrupt) || !strings.Contains(err.Error(), "more work") {
			t.Fatalf("want the work budget refusal, got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the walk did not stop on its budget")
	}
}

// TestBranchKeysMustLieInThePage: a branch separator key reaching past its page is refused before
// its child page is read.
func TestBranchKeysMustLieInThePage(t *testing.T) {
	page := make([]byte, 256)
	binary.LittleEndian.PutUint16(page[8:], boltBranchFlag)
	binary.LittleEndian.PutUint16(page[10:], 1)
	binary.LittleEndian.PutUint32(page[boltPageHeader:], 200)   // pos
	binary.LittleEndian.PutUint32(page[boltPageHeader+4:], 100) // ksize: 16+200+100 > 256
	binary.LittleEndian.PutUint64(page[boltPageHeader+8:], 5)
	b := &boltFile{visited: map[uint64]bool{}, budget: boltWorkBudget, hwm: 1}
	err := b.walkBytes(page, 0)
	if !errors.Is(err, ErrDatabaseCorrupt) || !strings.Contains(err.Error(), "branch key") {
		t.Fatalf("want the branch key refusal, got %v", err)
	}
}

// TestReadersAreLimitedAndTheRestAreBusy: with both reader slots taken, another read is refused
// with ErrBusy at once and starts no process.
func TestReadersAreLimitedAndTheRestAreBusy(t *testing.T) {
	for i := 0; i < cap(dbChildSlots); i++ {
		dbChildSlots <- struct{}{}
	}
	launcher := dbChildCommand
	started := 0
	dbChildCommand = func(ctx context.Context, path string) (*exec.Cmd, error) {
		started++
		return launcher(ctx, path)
	}
	defer func() {
		dbChildCommand = launcher
		for i := 0; i < cap(dbChildSlots); i++ {
			<-dbChildSlots
		}
	}()
	start := time.Now()
	if _, err := readPortainerDB(context.Background(), "unused", ""); !errors.Is(err, ErrBusy) {
		t.Fatalf("want ErrBusy, got %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("a busy refusal must not wait")
	}
	if started != 0 {
		t.Fatalf("a busy refusal must start no process, %d were built", started)
	}
}

// TestChildGetsNoServerEnvironment: nothing in McHarbor's environment reaches the reader.
func TestChildGetsNoServerEnvironment(t *testing.T) {
	t.Setenv("MCHARBOR_ENCRYPTION_KEY_TEST", "server-secret-value")
	defer func(mode string) { testChildMode = mode }(testChildMode)
	testChildMode = "env"
	cmd, err := dbChildCommand(context.Background(), "unused")
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), testChildEnv+"=env") {
		t.Fatalf("the child did not report its environment: %q", out)
	}
	if strings.Contains(string(out), "server-secret-value") {
		t.Fatal("the server's environment reached the child")
	}
	for _, kv := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		name, _, _ := strings.Cut(kv, "=")
		if name == "" || name == testChildEnv || name == testChildPathEnv || strings.EqualFold(name, "SYSTEMROOT") {
			continue
		}
		t.Fatalf("unexpected variable in the child: %s", name)
	}
}
