// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package hooks_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

func quiet() hooks.Option { return hooks.WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))) }

func newBus(t *testing.T, opts ...hooks.Option) *hooks.Bus {
	t.Helper()
	b := hooks.NewBus(append([]hooks.Option{quiet()}, opts...)...)
	t.Cleanup(func() {
		if err := b.Close(context.Background()); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	return b
}

func mustFilter[T any](t *testing.T, b *hooks.Bus, f *hooks.Filter[T], prio int, fn hooks.FilterFunc[T]) func() {
	t.Helper()
	rm, err := hooks.AddFilter(b, f, prio, fn)
	if err != nil {
		t.Fatalf("add filter: %v", err)
	}
	return rm
}

func mustSub[T any](t *testing.T, b *hooks.Bus, e *hooks.Event[T], fn hooks.EventFunc[T]) {
	t.Helper()
	if _, err := hooks.Subscribe(b, e, fn); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
}

func appendFilter(tag string) hooks.FilterFunc[[]string] {
	return func(_ context.Context, v []string) ([]string, error) { return append(v, tag), nil }
}

// TestFilterRunsByPriorityThenRegistration guards the declared order: lower
// priority first, and registration order among equal priorities.
func TestFilterRunsByPriorityThenRegistration(t *testing.T) {
	b := newBus(t)
	f := hooks.NewFilter[[]string]("test.order")
	for _, r := range []struct {
		prio int
		tag  string
	}{{10, "c"}, {0, "a"}, {10, "d"}, {5, "b"}, {-1, "first"}} {
		if _, err := hooks.AddFilter(b, f, r.prio, appendFilter(r.tag)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := hooks.RunFilter(t.Context(), b, f, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"first", "a", "b", "c", "d"}; !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
}

// TestFilterVetoStopsTheChainWithItsCode guards that a veto stops later filters
// and reaches the caller with its i18n code intact.
func TestFilterVetoStopsTheChainWithItsCode(t *testing.T) {
	b := newBus(t)
	f := hooks.NewFilter[int]("test.veto")
	cause := errors.New("policy says no")
	ran := false
	mustFilter(t, b, f, 0, func(_ context.Context, v int) (int, error) { return v + 1, nil })
	mustFilter(t, b, f, 1, func(_ context.Context, v int) (int, error) {
		return v, hooks.NewVeto(i18n.MsgCode("err.test.vetoed"), cause)
	})
	mustFilter(t, b, f, 2, func(_ context.Context, v int) (int, error) { ran = true; return v, nil })

	got, err := hooks.RunFilter(t.Context(), b, f, 1)
	v, ok := hooks.VetoOf(err)
	if !ok || v.Code != "err.test.vetoed" || !errors.Is(err, cause) {
		t.Fatalf("err = %v, want a veto with code err.test.vetoed wrapping the cause", err)
	}
	if ran {
		t.Fatal("a filter after the veto ran")
	}
	if got != 1 {
		t.Fatalf("value = %d, want the input 1 back on veto", got)
	}
}

// TestFilterPanicFailsClosed guards that a panicking gate becomes an error, not a crash.
func TestFilterPanicFailsClosed(t *testing.T) {
	b := newBus(t)
	f := hooks.NewFilter[int]("test.panic")
	mustFilter(t, b, f, 0, func(context.Context, int) (int, error) { panic("boom") })
	if _, err := hooks.RunFilter(t.Context(), b, f, 1); !errors.Is(err, hooks.ErrFilterPanic) {
		t.Fatalf("err = %v, want ErrFilterPanic", err)
	}
}

// TestFilterRemove guards the unregister func returned by AddFilter.
func TestFilterRemove(t *testing.T) {
	b := newBus(t)
	f := hooks.NewFilter[[]string]("test.remove")
	remove := mustFilter(t, b, f, 0, appendFilter("x"))
	mustFilter(t, b, f, 1, appendFilter("y"))
	remove()
	got, err := hooks.RunFilter(t.Context(), b, f, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"y"}) {
		t.Fatalf("got %v, want [y]", got)
	}
}

// TestAbsenceIsValid guards nil-safety: nothing registered, or no bus at all,
// passes values through and publishes nowhere without panicking.
func TestAbsenceIsValid(t *testing.T) {
	f := hooks.NewFilter[int]("test.absent")
	e := hooks.NewEvent[int]("test.absent")
	var nilBus *hooks.Bus
	for name, b := range map[string]*hooks.Bus{"nil bus": nilBus, "empty bus": newBus(t)} {
		got, err := hooks.RunFilter(t.Context(), b, f, 7)
		if err != nil || got != 7 {
			t.Errorf("%s: RunFilter = %d, %v; want 7, nil", name, got, err)
		}
		if !hooks.Publish(b, e, 1) {
			t.Errorf("%s: Publish with no subscribers reported a drop", name)
		}
		if b.Dropped() != 0 || b.Panics() != 0 {
			t.Errorf("%s: counters moved", name)
		}
	}
	if _, err := hooks.AddFilter(nilBus, f, 0, func(_ context.Context, v int) (int, error) { return v, nil }); !errors.Is(err, hooks.ErrNoBus) {
		t.Errorf("AddFilter on nil bus = %v, want ErrNoBus", err)
	}
	if _, err := hooks.Subscribe(nilBus, e, func(context.Context, int) {}); !errors.Is(err, hooks.ErrNoBus) {
		t.Errorf("Subscribe on nil bus = %v, want ErrNoBus", err)
	}
	if err := nilBus.Close(t.Context()); err != nil {
		t.Errorf("Close on nil bus = %v", err)
	}
}

// TestEventPanicIsRecoveredAndLaterSubscribersRun guards that one broken
// subscriber neither kills its worker nor starves the others.
func TestEventPanicIsRecoveredAndLaterSubscribersRun(t *testing.T) {
	b := newBus(t, hooks.WithWorkers(1))
	e := hooks.NewEvent[int]("test.panic")
	var got atomic.Int64
	mustSub(t, b, e, func(context.Context, int) { panic("boom") })
	mustSub(t, b, e, func(_ context.Context, v int) { got.Add(int64(v)) })
	for i := 1; i <= 3; i++ {
		if !hooks.Publish(b, e, i) {
			t.Fatal("publish dropped")
		}
	}
	if err := b.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got.Load() != 6 {
		t.Fatalf("later subscriber saw %d, want 6", got.Load())
	}
	if b.Panics() != 3 {
		t.Fatalf("panics = %d, want 3", b.Panics())
	}
}

// TestPublishNeverBlocksWhenFull guards the publisher: with the only worker
// stuck and the queue full, Publish returns at once and counts the drop.
func TestPublishNeverBlocksWhenFull(t *testing.T) {
	b := newBus(t, hooks.WithWorkers(1), hooks.WithQueueSize(1))
	e := hooks.NewEvent[int]("test.full")
	release := make(chan struct{})
	entered := make(chan struct{}, 1)
	mustSub(t, b, e, func(context.Context, int) {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-release
	})
	defer close(release)

	if !hooks.Publish(b, e, 1) {
		t.Fatal("first publish dropped")
	}
	<-entered // the worker now holds event 1
	if !hooks.Publish(b, e, 2) {
		t.Fatal("second publish should fill the one-slot queue")
	}
	done := make(chan bool, 1)
	go func() { done <- hooks.Publish(b, e, 3) }()
	select {
	case ok := <-done:
		if ok {
			t.Fatal("publish into a full queue reported success")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Publish blocked on a full queue")
	}
	if b.Dropped() != 1 {
		t.Fatalf("dropped = %d, want 1", b.Dropped())
	}
}

// TestCloseDrainsQueuedEvents guards shutdown: everything accepted before
// Close is delivered, and nothing is accepted after it.
func TestCloseDrainsQueuedEvents(t *testing.T) {
	b := hooks.NewBus(quiet(), hooks.WithWorkers(2), hooks.WithQueueSize(64))
	e := hooks.NewEvent[int]("test.drain")
	var mu sync.Mutex
	var seen []int
	mustSub(t, b, e, func(_ context.Context, v int) {
		time.Sleep(time.Millisecond)
		mu.Lock()
		seen = append(seen, v)
		mu.Unlock()
	})
	accepted := 0
	for i := range 50 {
		if hooks.Publish(b, e, i) {
			accepted++
		}
	}
	if err := b.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	n := len(seen)
	mu.Unlock()
	if n != accepted || accepted != 50 {
		t.Fatalf("delivered %d of %d accepted (published 50)", n, accepted)
	}
	if hooks.Publish(b, e, 99) {
		t.Fatal("publish after close was accepted")
	}
	if _, err := hooks.Subscribe(b, e, func(context.Context, int) {}); !errors.Is(err, hooks.ErrClosed) {
		t.Fatalf("subscribe after close = %v, want ErrClosed", err)
	}
	if err := b.Close(t.Context()); err != nil {
		t.Fatalf("second close = %v", err)
	}
}

// TestCloseGivesUpAtTheDeadline guards that a stuck handler cannot hold
// shutdown forever: its context is cancelled and Close reports the deadline.
func TestCloseGivesUpAtTheDeadline(t *testing.T) {
	b := hooks.NewBus(quiet(), hooks.WithWorkers(1))
	e := hooks.NewEvent[int]("test.deadline")
	mustSub(t, b, e, func(ctx context.Context, _ int) { <-ctx.Done() })
	hooks.Publish(b, e, 1)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := b.Close(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("close = %v, want DeadlineExceeded", err)
	}
}

// TestConcurrentUse exercises registration, filtering and publishing from many
// goroutines at once; it exists for the race detector.
func TestConcurrentUse(t *testing.T) {
	b := newBus(t)
	f := hooks.NewFilter[int]("test.race")
	e := hooks.NewEvent[int]("test.race")
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			rm, err := hooks.AddFilter(b, f, i, func(_ context.Context, v int) (int, error) { return v + 1, nil })
			if err != nil {
				t.Error(err)
				return
			}
			if _, err := hooks.Subscribe(b, e, func(context.Context, int) {}); err != nil {
				t.Error(err)
			}
			for j := range 50 {
				if _, err := hooks.RunFilter(context.Background(), b, f, j); err != nil {
					t.Error(err)
				}
				hooks.Publish(b, e, j)
			}
			rm()
		})
	}
	wg.Wait()
}
