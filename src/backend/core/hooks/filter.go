// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package hooks

import (
	"cmp"
	"context"
	"fmt"
	"slices"
)

// Filter is the typed key of a synchronous gate over values of type T. The
// pointer is the identity, so two filters with the same name never collide.
type Filter[T any] struct {
	name string
}

// NewFilter declares a filter point; the owning package keeps it in a var.
func NewFilter[T any](name string) *Filter[T] {
	return &Filter[T]{name: name}
}

// Name is the point's name, used only in logs and errors.
func (f *Filter[T]) Name() string { return f.name }

// FilterFunc transforms v or refuses it; returning a *Veto (or any error)
// stops the chain and RunFilter returns that error.
type FilterFunc[T any] func(ctx context.Context, v T) (T, error)

type filterEntry struct {
	priority int
	seq      uint64
	fn       any
}

// AddFilter registers fn on f. Lower priorities run first; equal priorities run
// in registration order. The returned func removes the filter again.
func AddFilter[T any](b *Bus, f *Filter[T], priority int, fn FilterFunc[T]) (func(), error) {
	if b == nil {
		return nil, ErrNoBus
	}
	if fn == nil || f == nil {
		return nil, ErrNilHandler
	}
	b.regMu.Lock()
	defer b.regMu.Unlock()
	e := filterEntry{priority: priority, seq: b.nextSeq(), fn: fn}
	// Copy on write: RunFilter reads a snapshot without holding the lock.
	next := append(slices.Clone(b.filters[f]), e)
	slices.SortStableFunc(next, func(x, y filterEntry) int {
		if c := cmp.Compare(x.priority, y.priority); c != 0 {
			return c
		}
		return cmp.Compare(x.seq, y.seq)
	})
	b.filters[f] = next
	return func() { b.removeFilter(f, e.seq) }, nil
}

func (b *Bus) removeFilter(key any, seq uint64) {
	b.regMu.Lock()
	defer b.regMu.Unlock()
	b.filters[key] = slices.DeleteFunc(slices.Clone(b.filters[key]), func(e filterEntry) bool { return e.seq == seq })
}

// RunFilter passes v through every filter on f in order and returns the
// result. On a veto or error the input comes back with the error, never a
// half-filtered value. With no filters, or a nil Bus, v comes back unchanged.
func RunFilter[T any](ctx context.Context, b *Bus, f *Filter[T], v T) (T, error) {
	if b == nil || f == nil {
		return v, nil
	}
	b.regMu.RLock()
	chain := b.filters[f]
	b.regMu.RUnlock()
	in := v
	for _, e := range chain {
		if err := ctx.Err(); err != nil {
			return in, fmt.Errorf("hooks: filter %s: %w", f.name, err)
		}
		fn, ok := e.fn.(FilterFunc[T])
		if !ok {
			continue
		}
		out, err := callFilter(ctx, fn, v)
		if err != nil {
			return in, fmt.Errorf("hooks: filter %s: %w", f.name, err)
		}
		v = out
	}
	return v, nil
}

func callFilter[T any](ctx context.Context, fn FilterFunc[T], v T) (out T, err error) {
	defer func() {
		if r := recover(); r != nil {
			out, err = v, fmt.Errorf("%w: %v", ErrFilterPanic, r)
		}
	}()
	return fn(ctx, v)
}
