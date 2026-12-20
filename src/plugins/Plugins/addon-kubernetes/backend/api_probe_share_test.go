// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestVersionProbe_OversizedReplyIsUnverified: the probed address is the untrusted one, so a
// /version reply past maxVersionBody is refused without being buffered whole, even when the
// document it carries would otherwise parse.
func TestVersionProbe_OversizedReplyIsUnverified(t *testing.T) {
	pad := strings.Repeat("x", 4<<20)
	f := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// The probe stops reading past its limit and hangs up, so a failed write here is the expected outcome.
		if _, err := io.WriteString(w, `{"major":"1","minor":"30","gitVersion":"v1.30.2","pad":"`+pad+`"}`); err != nil {
			t.Logf("the probe hung up on the oversized reply: %v", err)
		}
	})
	pool, id := probePool(t, f)
	if _, err := pool.Get(context.Background(), id); !errors.Is(err, errAPIUnverified) {
		t.Fatalf("err = %v, want errAPIUnverified for an oversized /version reply", err)
	}
}

// TestAPITrust_ConcurrentCallersShareOneFailedProbe: a dozen requests at an unreachable cluster
// must cost it one /version, and every caller gets that probe's error.
func TestAPITrust_ConcurrentCallersShareOneFailedProbe(t *testing.T) {
	trust := newAPITrust(nil)
	release := make(chan struct{})
	var probes atomic.Int32
	boom := errors.New("cluster unreachable")
	probe := func(context.Context) error {
		probes.Add(1)
		<-release
		return boom
	}
	const callers = 12
	errs := make(chan error, callers)
	var started sync.WaitGroup
	for range callers {
		started.Add(1)
		go func() {
			started.Done()
			errs <- trust.ensure(context.Background(), probe)
		}()
	}
	started.Wait()
	// Give every caller time to reach the in-flight probe before it finishes.
	time.Sleep(100 * time.Millisecond)
	close(release)
	for range callers {
		if err := <-errs; !errors.Is(err, boom) {
			t.Fatalf("caller got %v, want the shared probe error", err)
		}
	}
	if n := probes.Load(); n != 1 {
		t.Fatalf("%d probes ran for %d concurrent callers, want 1", n, callers)
	}
	if trust.confirmed() {
		t.Fatal("a failed probe left the address trusted")
	}
}

// TestAPITrust_WaiterHonoursItsOwnContext: a caller whose request ends stops waiting on another
// caller's slow probe instead of hanging until that probe returns.
func TestAPITrust_WaiterHonoursItsOwnContext(t *testing.T) {
	trust := newAPITrust(nil)
	release := make(chan struct{})
	defer close(release)
	leaderIn := make(chan struct{})
	leaderErr := make(chan error, 1)
	go func() {
		leaderErr <- trust.ensure(context.Background(), func(context.Context) error {
			close(leaderIn)
			<-release
			return nil
		})
	}()
	<-leaderIn
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- trust.ensure(ctx, func(context.Context) error { return nil }) }()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("waiter err = %v, want its own deadline", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the waiter ignored its context and hung on another caller's probe")
	}
}
