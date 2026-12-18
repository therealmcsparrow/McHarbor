// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

var errMismatch = errors.New("key mismatch")

// checkRow mirrors cluster.VerifyEncryptionKey over one in-memory row (record, match, migrate a
// legacy digest once, reset), so the boot ordering can be raced without importing the cluster module.
type checkRow struct {
	mu     sync.Mutex
	value  string
	writes []string
}

func (c *checkRow) checker(enc *encryption.Service, reset bool) func(context.Context, bool) error {
	return func(_ context.Context, allowReset bool) error {
		c.mu.Lock()
		defer c.mu.Unlock()
		digest := enc.StableHash("mcharbor-key-check")
		legacy := enc.LegacyStableHash("mcharbor-key-check")
		switch {
		case c.value == "":
		case c.value == digest:
			return nil
		case legacy != digest && c.value == legacy:
		case reset && allowReset:
		default:
			return errMismatch
		}
		c.value = digest
		c.writes = append(c.writes, digest)
		return nil
	}
}

// TestConcurrentFirstBootNoFalseMismatch guards the upgrade race: node B reads no keys, then node A
// creates the ring and migrates the check row before B's check runs. B must load A's ring and pass,
// and with a reset requested it must never write its legacy digest over A's ring digest.
func TestConcurrentFirstBootNoFalseMismatch(t *testing.T) {
	for _, reset := range []bool{false, true} {
		database, path := migratedDB(t)
		a, b := newEnc(t, masterA), newEnc(t, masterA)
		row := &checkRow{value: a.LegacyStableHash("mcharbor-key-check")}
		legacy := row.value

		bCheck := row.checker(b, reset)
		raced := false
		racingCheck := func(ctx context.Context, allowReset bool) error {
			if !raced {
				raced = true
				if err := bootNode(ctx, NewStore(database), a, row.checker(a, reset)); err != nil {
					t.Fatalf("node A boot: %v", err)
				}
			}
			return bCheck(ctx, allowReset)
		}
		if err := bootNode(context.Background(), NewStore(openDB(t, path)), b, racingCheck); err != nil {
			t.Fatalf("reset=%v: node B boot after the race = %v, want success", reset, err)
		}
		if b.ActiveKid() == "" || b.ActiveKid() != a.ActiveKid() {
			t.Fatalf("reset=%v: B active %q, A active %q", reset, b.ActiveKid(), a.ActiveKid())
		}
		if row.value != a.StableHash("mcharbor-key-check") {
			t.Fatalf("reset=%v: the check row does not hold the ring digest", reset)
		}
		ringWritten := false
		for _, w := range row.writes {
			if w != legacy {
				ringWritten = true
			} else if ringWritten {
				t.Fatalf("reset=%v: a legacy digest was written over the ring digest", reset)
			}
		}
		if rowCount(t, database) != 2 {
			t.Fatalf("reset=%v: %d key rows, want 2", reset, rowCount(t, database))
		}
	}
}

// TestBootStateReportsSkippedRing guards what the status page reads: a boot whose key check failed
// leaves no ring, says why, and logs it distinctly; a good boot reports the ring loaded.
func TestBootStateReportsSkippedRing(t *testing.T) {
	database, _ := migratedDB(t)
	var logs bytes.Buffer
	r := NewReloader(NewStore(database), newEnc(t, masterA), slog.New(slog.NewTextHandler(&logs, nil)))
	if err := r.Boot(context.Background(), (&countingCheck{err: errMismatch}).check); !errors.Is(err, errMismatch) {
		t.Fatalf("Boot = %v, want the check error", err)
	}
	if s := r.State(); s.Loaded || s.Reason != ReasonKeyCheckFailed {
		t.Fatalf("State after a failed check = %+v", s)
	}
	if !strings.Contains(logs.String(), "key ring not created: key check failed") {
		t.Fatalf("no distinct warning logged: %q", logs.String())
	}

	ok := NewReloader(NewStore(database), newEnc(t, masterA), quiet())
	if err := ok.Boot(context.Background(), (&countingCheck{}).check); err != nil {
		t.Fatal(err)
	}
	if s := ok.State(); !s.Loaded || s.Reason != "" {
		t.Fatalf("State after a good boot = %+v", s)
	}
}
