// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package users

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// flipLeader is not the leader until promote is called.
type flipLeader struct {
	leader atomic.Bool
}

func (f *flipLeader) LeaderOf(context.Context, string) bool { return f.leader.Load() }
func (f *flipLeader) NodeID() string                        { return "n1" }

func TestRetentionSweepsSoonAfterLeadershipIsGained(t *testing.T) {
	coord := &flipLeader{}
	var mu sync.Mutex
	sweeps := 0
	swept := make(chan struct{}, 4)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go retentionLoop(ctx, coord, 5*time.Millisecond, 24*time.Hour, func(context.Context) {
		mu.Lock()
		sweeps++
		mu.Unlock()
		swept <- struct{}{}
	})

	time.Sleep(30 * time.Millisecond)
	mu.Lock()
	if sweeps != 0 {
		mu.Unlock()
		t.Fatalf("swept %d times as a follower; want 0", sweeps)
	}
	mu.Unlock()

	coord.leader.Store(true)
	select {
	case <-swept:
	case <-time.After(2 * time.Second):
		t.Fatal("no sweep after leadership was gained; the first one must not wait a whole day")
	}
	time.Sleep(30 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if sweeps != 1 {
		t.Fatalf("swept %d times within the daily interval; want exactly 1", sweeps)
	}
}
