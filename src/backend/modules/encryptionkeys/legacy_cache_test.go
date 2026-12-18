// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/contracts/fingerprints"
)

// fakeFingerprints stands in for the agent module: a counter that is costly (it decrypts every token)
// and a mover that moves every legacy fingerprint.
type fakeFingerprints struct {
	mu     sync.Mutex
	left   int
	counts int
	moves  int
}

func (f *fakeFingerprints) count(context.Context) (map[string]int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.counts++
	return map[string]int{"environments.agent_token_hash": f.left}, nil
}

func (f *fakeFingerprints) move(context.Context) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.moves++
	n := f.left
	f.left = 0
	return n, nil
}

func (f *fakeFingerprints) snapshot() (counts, moves int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.counts, f.moves
}

// TestLegacyCountersAreCachedAndClearAfterAMove: the status route, polled every two seconds, counts
// legacy fingerprints at most once a minute; a move (after the switch or a sweep) clears the count at
// once, without a restart.
func TestLegacyCountersAreCachedAndClearAfterAMove(t *testing.T) {
	fp := &fakeFingerprints{left: 3}
	n := loadedNode(t, fp.count)
	now := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	n.svc.clock = func() time.Time { return now }
	n.svc.d.Movers = func() []fingerprints.Mover { return []fingerprints.Mover{fp.move} }

	for range 3 {
		if st := n.status(); st.LegacyFingerprints["environments.agent_token_hash"] != 3 {
			t.Fatalf("legacy = %v, want 3", st.LegacyFingerprints)
		}
	}
	if counts, _ := fp.snapshot(); counts != 1 {
		t.Fatalf("three status reads counted %d times, want 1", counts)
	}

	if err := n.svc.Refingerprint(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := n.status(); st.LegacyFingerprints["environments.agent_token_hash"] != 0 {
		t.Fatalf("after the move legacy = %v, want 0 without a restart", st.LegacyFingerprints)
	}
	if _, moves := fp.snapshot(); moves != 1 {
		t.Fatalf("moves %d, want 1", moves)
	}

	fp.mu.Lock()
	fp.left = 2
	fp.mu.Unlock()
	now = now.Add(legacyCacheTTL + time.Second)
	if st := n.status(); st.LegacyFingerprints["environments.agent_token_hash"] != 2 {
		t.Fatalf("after the cache window legacy = %v, want a fresh count of 2", st.LegacyFingerprints)
	}
}

// TestSwitchMovesLegacyFingerprints: the operator's switch moves the fingerprints the node made with
// the raw master onto the new ring HMAC key, so the counter does not stay up until a restart.
func TestSwitchMovesLegacyFingerprints(t *testing.T) {
	s := pendingInstall(t, newEnc(t, masterA), nil)
	moved := make(chan struct{}, 1)
	s.sw.onSwitched = func(context.Context) { moved <- struct{}{} }
	if _, err := s.sw.SwitchToKeyRing(context.Background(), "user-1", false, ""); err != nil {
		t.Fatal(err)
	}
	select {
	case <-moved:
	default:
		t.Fatal("the switch did not move the legacy fingerprints")
	}
}
