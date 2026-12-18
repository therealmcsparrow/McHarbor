// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	bolt "go.etcd.io/bbolt"
)

// The test binary stands in for the McHarbor binary: TestMain runs the child entry when the
// parent's test launcher starts it, so the parent's real process handling is what is tested.
const (
	testChildEnv     = "MCHARBOR_IMPORTER_TEST_CHILD"
	testChildPathEnv = "MCHARBOR_IMPORTER_TEST_CHILD_PATH"
)

// testChildMode is what the next child does: read (the real entry), crash or hang.
var testChildMode = "read"

func TestMain(m *testing.M) {
	switch os.Getenv(testChildEnv) {
	case "":
	case "crash":
		// A fatal runtime error, the way a bbolt fault ends a process: no recover runs.
		fmt.Fprintln(os.Stderr, "fatal error: fault")
		os.Exit(2)
	case "hang":
		select {}
	case "env":
		if _, err := fmt.Fprint(os.Stdout, strings.Join(os.Environ(), "\n")); err != nil {
			os.Exit(2)
		}
		os.Exit(0)
	default:
		os.Exit(runDBChild([]string{os.Getenv(testChildPathEnv)}, os.Stdin, os.Stdout, os.Stderr))
	}
	dbChildCommand = func(ctx context.Context, path string) (*exec.Cmd, error) {
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$")
		// The production environment plus only what tells the test binary to act as the child.
		cmd.Env = append(childEnv(), testChildEnv+"="+testChildMode, testChildPathEnv+"="+path)
		return cmd, nil
	}
	os.Exit(m.Run())
}

// branchFixture builds a store whose stacks bucket is big enough to need a branch page and
// returns the file, the page size and the offset of that branch page.
func branchFixture(t testing.TB) ([]byte, int, int) {
	t.Helper()
	f := standardDB()
	f.stacks = nil
	for i := 1; i <= 300; i++ {
		f.stacks = append(f.stacks, map[string]any{"Id": i, "Name": fmt.Sprintf("stack-%03d", i), "Type": 2, "EndpointId": 1,
			"EntryPoint": "docker-compose.yml", "Env": []map[string]string{{"name": "FILLER", "value": fmt.Sprintf("%0120d", i)}}})
	}
	raw := f.build(t)
	p := filepath.Join(t.TempDir(), "probe.db")
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := bolt.Open(p, 0o600, &bolt.Options{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	pageSize := db.Info().PageSize
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for off := 2 * pageSize; off+pageSize <= len(raw); off += pageSize {
		id := binary.LittleEndian.Uint64(raw[off:])
		if int(id)*pageSize == off && binary.LittleEndian.Uint16(raw[off+8:]) == boltBranchFlag {
			return raw, pageSize, off
		}
	}
	t.Fatal("the fixture has no branch page")
	return nil, 0, 0
}

// corruptFixtures returns a store whose branch page points past the high-water mark, and one
// whose branch page points at itself.
func corruptFixtures(t testing.TB) (outOfRange, selfRef []byte) {
	t.Helper()
	raw, pageSize, off := branchFixture(t)
	outOfRange = append([]byte(nil), raw...)
	binary.LittleEndian.PutUint64(outOfRange[off+boltPageHeader+8:], 1<<40)
	selfRef = append([]byte(nil), raw...)
	binary.LittleEndian.PutUint64(selfRef[off+boltPageHeader+8:], uint64(off/pageSize))
	return outOfRange, selfRef
}

func writeDB(t *testing.T, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "portainer.db")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestCorruptPagesAreUnreadableAndTheParentSurvives: a branch page out of range and a branch page
// that references itself both end as ErrDatabaseCorrupt, in time, and the file can be removed.
func TestCorruptPagesAreUnreadableAndTheParentSurvives(t *testing.T) {
	outOfRange, selfRef := corruptFixtures(t)
	for name, data := range map[string][]byte{"out of range": outOfRange, "self reference": selfRef} {
		p := writeDB(t, data)
		if err := validateBoltFile(p); !errors.Is(err, ErrDatabaseCorrupt) {
			t.Fatalf("%s: the in-process validator must refuse it: %v", name, err)
		}
		start := time.Now()
		_, err := readPortainerDB(context.Background(), p, "")
		if !errors.Is(err, ErrDatabaseCorrupt) {
			t.Fatalf("%s: want ErrDatabaseCorrupt, got %v", name, err)
		}
		if time.Since(start) > dbChildTimeout {
			t.Fatalf("%s: took %s", name, time.Since(start))
		}
		if err := os.Remove(p); err != nil {
			t.Fatalf("%s: the child must have closed the file: %v", name, err)
		}
	}
	good := writeDB(t, standardDB().build(t))
	if err := validateBoltFile(good); err != nil {
		t.Fatalf("a sound store must pass the validator: %v", err)
	}
}

// TestParentSurvivesACrashingOrHangingChild: whatever slips past the validator, a child that dies
// with a fatal error or never answers is reported as unreadable and the parent carries on.
func TestParentSurvivesACrashingOrHangingChild(t *testing.T) {
	p := writeDB(t, standardDB().build(t))
	defer func(mode string, timeout time.Duration) { testChildMode, dbChildTimeout = mode, timeout }(testChildMode, dbChildTimeout)
	dbChildTimeout = 2 * time.Second
	for _, mode := range []string{"crash", "hang"} {
		testChildMode = mode
		start := time.Now()
		_, err := readPortainerDB(context.Background(), p, "")
		if !errors.Is(err, ErrDatabaseCorrupt) {
			t.Fatalf("%s: want ErrDatabaseCorrupt, got %v", mode, err)
		}
		if elapsed := time.Since(start); elapsed > dbChildTimeout+dbChildWaitDelay+5*time.Second {
			t.Fatalf("%s: the parent waited %s", mode, elapsed)
		}
	}
	testChildMode = "read"
	if _, err := readPortainerDB(context.Background(), p, ""); err != nil {
		t.Fatalf("a sound store after the failures: %v", err)
	}
}

// TestChildOutputIsCapped: an answer larger than the cap is refused, not buffered.
func TestChildOutputIsCapped(t *testing.T) {
	c := &cappedBuffer{limit: 8}
	if n, err := c.Write([]byte("0123456789")); err != nil || n != 10 || !c.over || c.buf.Len() != 8 {
		t.Fatalf("cap: n=%d err=%v over=%v len=%d", n, err, c.over, c.buf.Len())
	}
}
