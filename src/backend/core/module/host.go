// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package module

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// entry is one added module and everything its Register declared.
type entry struct {
	mod     Module
	name    string
	deps    map[KeyRef]depKind
	mount   MountFunc
	start   LifecycleFunc
	stop    LifecycleFunc
	hostBus *hooks.Bus
}

func (e *entry) Module() string           { return e.name }
func (e *entry) Hooks() *hooks.Bus        { return e.hostBus }
func (e *entry) OnMount(fn MountFunc)     { e.mount = fn }
func (e *entry) OnStart(fn LifecycleFunc) { e.start = fn }
func (e *entry) OnStop(fn LifecycleFunc)  { e.stop = fn }

// declare keeps the strongest claim on a key: providing beats requiring, and
// requiring beats an optional use.
func (e *entry) declare(k KeyRef, kind depKind) {
	if k == nil {
		return
	}
	if cur, ok := e.deps[k]; !ok || kind < cur {
		e.deps[k] = kind
	}
}

// sortedDeps returns the declared keys in name order, so errors are deterministic.
func (e *entry) sortedDeps() []KeyRef {
	keys := make([]KeyRef, 0, len(e.deps))
	for k := range e.deps {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b KeyRef) int { return cmp.Compare(a.Name(), b.Name()) })
	return keys
}

// HostOption configures a Host.
type HostOption func(*Host)

// WithBus gives every module the host's hook bus through Registrar.Hooks.
func WithBus(b *hooks.Bus) HostOption { return func(h *Host) { h.bus = b } }

// WithLogger sets the boot logger; nil keeps slog.Default.
func WithLogger(l *slog.Logger) HostOption {
	return func(h *Host) {
		if l != nil {
			h.log = l
		}
	}
}

// Host collects modules, resolves their order and runs their lifecycle. It
// is not safe for concurrent Add and Boot; Stop may be called from any goroutine.
type Host struct {
	mu       sync.Mutex
	log      *slog.Logger
	bus      *hooks.Bus
	entries  []*entry
	names    map[string]bool
	supplied map[KeyRef]bool
	values   map[KeyRef]any
	order    []*entry
	planned  bool
	booted   bool
	started  []*entry
}

// NewHost returns an empty Host; booting it with nothing added is valid.
func NewHost(opts ...HostOption) *Host {
	h := &Host{
		log:      slog.Default(),
		names:    map[string]bool{},
		supplied: map[KeyRef]bool{},
		values:   map[KeyRef]any{},
	}
	for _, o := range opts {
		o(h)
	}
	return h
}

// Add queues modules in the order the host should prefer when nothing else
// decides; a duplicate name is refused with a DuplicateError.
func (h *Host) Add(mods ...Module) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.planned {
		return ErrBooted
	}
	for _, m := range mods {
		if m == nil {
			continue
		}
		name := m.Name()
		if h.names[name] {
			return &DuplicateError{What: "module", Name: name, First: name, Then: name}
		}
		h.names[name] = true
		h.entries = append(h.entries, &entry{mod: m, name: name, deps: map[KeyRef]depKind{}, hostBus: h.bus})
	}
	return nil
}

// Supply sets a value the host itself provides, such as a platform service
// built before any module; a module requiring k then needs no provider module.
func Supply[T any](h *Host, k *Key[T], v T) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.planned {
		return ErrBooted
	}
	h.supplied[k] = true
	h.values[k] = v
	return nil
}

// Plan registers every module and returns the resolved order without mounting
// anything; Boot uses the same plan.
func (h *Host) Plan() ([]string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.planLocked(); err != nil {
		return nil, err
	}
	return h.orderNames(), nil
}

func (h *Host) planLocked() error {
	if h.planned {
		return nil
	}
	for _, e := range h.entries {
		e.hostBus = h.bus
		if err := e.mod.Register(e); err != nil {
			return fmt.Errorf("module %s: register: %w", e.name, err)
		}
	}
	order, err := resolve(h.entries, h.supplied)
	if err != nil {
		return err
	}
	h.order, h.planned = order, true
	return nil
}

func (h *Host) orderNames() []string {
	out := make([]string, len(h.order))
	for i, e := range h.order {
		out[i] = e.name
	}
	return out
}

// Boot mounts every module in resolved order, then starts them in that order.
// On any failure it stops what already started, in reverse, and returns the error.
func (h *Host) Boot(ctx context.Context) error {
	h.mu.Lock()
	if h.booted {
		h.mu.Unlock()
		return ErrBooted
	}
	if err := h.planLocked(); err != nil {
		h.mu.Unlock()
		return err
	}
	h.booted = true
	order := slices.Clone(h.order)
	h.mu.Unlock()

	for _, e := range order {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("module boot: %w", err)
		}
		if err := h.mountOne(ctx, e); err != nil {
			return err
		}
	}
	for _, e := range order {
		if err := ctx.Err(); err != nil {
			return errors.Join(fmt.Errorf("module start: %w", err), h.Stop(context.WithoutCancel(ctx)))
		}
		if e.start != nil {
			if err := e.start(ctx); err != nil {
				return errors.Join(fmt.Errorf("module %s: start: %w", e.name, err), h.Stop(context.WithoutCancel(ctx)))
			}
		}
		h.mu.Lock()
		h.started = append(h.started, e)
		h.mu.Unlock()
		h.log.Debug("module started", "module", e.name)
	}
	return nil
}

func (h *Host) mountOne(ctx context.Context, e *entry) error {
	if e.mount != nil {
		if err := e.mount(ctx, &Scope{h: h, e: e}); err != nil {
			return fmt.Errorf("module %s: mount: %w", e.name, err)
		}
	}
	for _, k := range e.sortedDeps() {
		if e.deps[k] != provides {
			continue
		}
		if _, ok := h.value(k); !ok {
			return &MissingValueError{Module: e.name, Key: k.Name()}
		}
	}
	return nil
}

// Stop stops every started module in reverse order, each under ctx, and
// returns every failure joined; calling it twice stops nothing twice.
func (h *Host) Stop(ctx context.Context) error {
	h.mu.Lock()
	started := h.started
	h.started = nil
	h.mu.Unlock()

	var errs []error
	for i := len(started) - 1; i >= 0; i-- {
		e := started[i]
		if e.stop == nil {
			continue
		}
		if err := e.stop(ctx); err != nil {
			errs = append(errs, fmt.Errorf("module %s: stop: %w", e.name, err))
		}
	}
	return errors.Join(errs...)
}

func (h *Host) set(k KeyRef, v any, by string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.values[k]; ok {
		return &DuplicateError{What: "value for", Name: k.Name(), First: "an earlier set", Then: by}
	}
	h.values[k] = v
	return nil
}

func (h *Host) value(k KeyRef) (any, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	v, ok := h.values[k]
	return v, ok
}
