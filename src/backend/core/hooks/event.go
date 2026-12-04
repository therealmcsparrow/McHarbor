// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package hooks

import (
	"context"
	"fmt"
	"runtime/debug"
	"slices"
)

// Event is the typed key of an asynchronous fan-out of values of type T. The
// pointer is the identity, so two events with the same name never collide.
type Event[T any] struct {
	name string
}

// NewEvent declares an event point; the owning package keeps it in a var.
func NewEvent[T any](name string) *Event[T] {
	return &Event[T]{name: name}
}

// Name is the point's name, used only in logs and errors.
func (e *Event[T]) Name() string { return e.name }

// EventFunc handles one published value; ctx is cancelled when Close gives up draining.
type EventFunc[T any] func(ctx context.Context, v T)

type subEntry struct {
	seq uint64
	fn  any
}

// Subscribe registers fn on e. Subscribers of one event run in registration
// order on one worker; separate events carry no ordering guarantee.
func Subscribe[T any](b *Bus, e *Event[T], fn EventFunc[T]) (func(), error) {
	if b == nil {
		return nil, ErrNoBus
	}
	if fn == nil || e == nil {
		return nil, ErrNilHandler
	}
	b.sendMu.RLock()
	closed := b.closed
	b.sendMu.RUnlock()
	if closed {
		return nil, ErrClosed
	}
	b.regMu.Lock()
	defer b.regMu.Unlock()
	s := subEntry{seq: b.nextSeq(), fn: fn}
	b.subs[e] = append(slices.Clone(b.subs[e]), s)
	return func() { b.removeSub(e, s.seq) }, nil
}

func (b *Bus) removeSub(key any, seq uint64) {
	b.regMu.Lock()
	defer b.regMu.Unlock()
	b.subs[key] = slices.DeleteFunc(slices.Clone(b.subs[key]), func(s subEntry) bool { return s.seq == seq })
}

// Publish queues v for every subscriber of e and returns at once. It reports
// false, and counts a drop, when the queue is full or the bus is closed; with
// no subscribers, or a nil Bus, there is nothing to deliver and it reports true.
func Publish[T any](b *Bus, e *Event[T], v T) bool {
	return publish(b, e, v, "")
}

// remoteOriginKey carries, on a delivery's context, the node a bridged event came from.
type remoteOriginKey struct{}

// RemoteOrigin reports the node an event was received from when a Bridge delivered it,
// so a subscriber can tell another node's change from one made here.
func RemoteOrigin(ctx context.Context) (string, bool) {
	origin, ok := ctx.Value(remoteOriginKey{}).(string)
	return origin, ok && origin != ""
}

// publish is Publish with the delivering node's id, empty for a value published here.
func publish[T any](b *Bus, e *Event[T], v T, origin string) bool {
	if b == nil || e == nil {
		return true
	}
	b.regMu.RLock()
	subs := b.subs[e]
	b.regMu.RUnlock()
	if len(subs) == 0 {
		return true
	}
	job := func(ctx context.Context) {
		if origin != "" {
			ctx = context.WithValue(ctx, remoteOriginKey{}, origin)
		}
		for _, s := range subs {
			if fn, ok := s.fn.(EventFunc[T]); ok {
				b.deliver(ctx, e.name, func(ctx context.Context) { fn(ctx, v) })
			}
		}
	}

	b.sendMu.RLock()
	defer b.sendMu.RUnlock()
	if b.closed {
		b.drop(e.name, "closed")
		return false
	}
	select {
	case b.queue <- job:
		return true
	default:
		b.drop(e.name, "queue full")
		return false
	}
}

func (b *Bus) drop(event, why string) {
	n := b.dropped.Add(1)
	// A full queue drops in bursts; logging each one would add load exactly when there is too much.
	if n != 1 && n%1000 != 0 {
		return
	}
	b.log.Warn("hooks: event dropped", "event", event, "reason", why, "dropped_total", n)
}

// deliver runs one handler and turns a panic into a log line, so one broken
// subscriber neither kills its worker nor skips the subscribers after it.
func (b *Bus) deliver(ctx context.Context, event string, call func(context.Context)) {
	defer func() {
		if r := recover(); r != nil {
			n := b.panics.Add(1)
			b.log.Error("hooks: event handler panicked", "event", event,
				"panic", fmt.Sprint(r), "panics_total", n, "stack", string(debug.Stack()))
		}
	}()
	call(ctx)
}
