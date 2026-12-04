// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Two nodes sweeping at the same moment must not both send the same agent an update: the
// attempt is claimed through the shared database, so exactly one claim wins.
func TestAgentUpdateAttemptIsClaimedOnceAcrossNodes(t *testing.T) {
	f := newReturnFixture(t, "native")
	nodeA := newAttemptStore(f.db, "node-a")
	nodeB := newAttemptStore(f.db, "node-b")
	ctx := context.Background()
	now := time.Now()

	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		store := nodeA
		if i%2 == 1 {
			store = nodeB
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := store.claim(ctx, "env1", "2026.12.01", now, false)
			if err != nil {
				t.Error(err)
			}
			if ok {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := wins.Load(); got != 1 {
		t.Fatalf("%d claims won for one agent and version, want exactly 1", got)
	}

	if recent, err := nodeB.recent(ctx, "env1", "2026.12.01", now); err != nil || !recent {
		t.Fatalf("the other node must see the attempt as recent (err %v)", err)
	}
	steps := []struct {
		store *attemptStore
		ver   string
		at    time.Time
		force bool
		want  bool
		why   string
	}{
		{nodeB, "2026.12.02", now, false, true, "a different target version is a new attempt"},
		{nodeA, "2026.12.02", now.Add(agentUpdateRetryBackoff + time.Minute), false, true, "past the retry backoff the attempt may be made again"},
		{nodeB, "2026.12.02", now.Add(agentUpdateRetryBackoff + 2*time.Minute), true, false, "even a forced sweep must not send while another node's request is in flight"},
		{nodeA, "2026.12.02", now.Add(agentUpdateRetryBackoff + 2*time.Minute), true, true, "a forced sweep on the node that made the attempt goes ahead, as it did before"},
	}
	for _, step := range steps {
		ok, err := step.store.claim(ctx, "env1", step.ver, step.at, step.force)
		if err != nil {
			t.Fatal(err)
		}
		if ok != step.want {
			t.Fatalf("claim = %v: %s", ok, step.why)
		}
	}
}

// The sweep consults the shared claim: an attempt another node recorded skips this node's
// unforced sweep for that agent.
func TestSweepSkipsAnAgentAnotherNodeJustAsked(t *testing.T) {
	f := newReturnFixture(t, "native")
	selectTarget(f, "2026.11.03")
	f.updater.ShareAttempts(f.db, "node-a")
	other := newAttemptStore(f.db, "node-b")
	if ok, err := other.claim(context.Background(), "env1", "2026.11.03", time.Now(), false); err != nil || !ok {
		t.Fatalf("seeding node-b's claim: ok=%v err=%v", ok, err)
	}
	summary := f.updater.UpdateOutdated(context.Background(), false, nil)
	for _, r := range summary.Results {
		if r.EnvID == "env1" && r.Status != "skipped" {
			t.Fatalf("env1 = %q, want skipped: node-b already asked it", r.Status)
		}
		if r.EnvID == "env2" && r.Status == "skipped" {
			t.Fatal("env2 has no attempt anywhere and must not be skipped")
		}
	}
}
