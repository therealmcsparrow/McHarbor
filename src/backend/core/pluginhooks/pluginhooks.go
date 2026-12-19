// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package pluginhooks lets a loaded plugin subscribe to host bus events through the plugin
// ABI: the plugin names the events in its manifest and receives each as JSON built from
// builtin types, so no core type crosses the .so boundary. Delivery is bounded per plugin and
// never blocks the bus.
//
// Layer: host.
package pluginhooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/alertnotice"
	"github.com/therealmcsparrow/mcharbor/core/contracts/containers"
	"github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/contracts/environments"
	"github.com/therealmcsparrow/mcharbor/core/contracts/itsm"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// DefaultQueueSize is how many events may wait for one plugin's handler before further ones are
// dropped and counted; a stuck plugin costs this much memory and nothing else.
const DefaultQueueSize = 256

// DefaultDetachTimeout bounds how long Detach waits for a handler that is still running; past it
// the plugin is logged as stuck and unload proceeds, with no further handler ever started.
const DefaultDetachTimeout = 5 * time.Second

// ErrClosed is returned by a subscribe function once its registration is over: register has
// returned, or the plugin was detached.
var ErrClosed = errors.New("pluginhooks: subscriptions are closed")

// ErrNotDeclared is returned for a subscription to an event the plugin's manifest does not
// list, or that the host has no such event for.
var ErrNotDeclared = errors.New("pluginhooks: event not declared by the plugin")

// binder subscribes emit to one bus event, encoding each value as the plugin-facing payload.
type binder func(b *hooks.Bus, emit func([]byte), logger *slog.Logger) (func(), error)

func bind[T any](e *hooks.Event[T], enc func(T) map[string]any) binder {
	return func(b *hooks.Bus, emit func([]byte), logger *slog.Logger) (func(), error) {
		return hooks.Subscribe(b, e, func(_ context.Context, v T) {
			data, err := json.Marshal(enc(v))
			if err != nil {
				logger.Error("pluginhooks: encoding an event payload failed", "event", e.Name(), "error", err)
				return
			}
			emit(data)
		})
	}
}

// binders is the whole set of events a plugin may subscribe to, each with the payload keys the
// plugin reads. A key is only ever added, because a built plugin cannot be recompiled with the host.
var binders = map[string]binder{
	environments.DeletedEvent.Name(): bind(environments.DeletedEvent, func(v environments.Deleted) map[string]any {
		return map[string]any{"id": v.ID}
	}),
	environments.MergedEvent.Name(): bind(environments.MergedEvent, func(v environments.Merged) map[string]any {
		return map[string]any{"sourceId": v.SourceID, "targetId": v.TargetID}
	}),
	containers.StateChangedEvent.Name(): bind(containers.StateChangedEvent, func(v containers.StateChanged) map[string]any {
		return map[string]any{"environmentId": v.EnvironmentID, "containerId": v.ContainerID, "name": v.Name, "action": v.Action}
	}),
	containers.ImagePulledEvent.Name(): bind(containers.ImagePulledEvent, func(v containers.ImagePulled) map[string]any {
		return map[string]any{"environmentId": v.EnvironmentID, "ref": v.Ref, "action": v.Action}
	}),
	alertnotice.Event.Name(): bind(alertnotice.Event, func(v alertnotice.Notice) map[string]any {
		return map[string]any{
			"alertId": v.AlertID, "name": v.Name, "title": v.Title, "message": v.Message, "severity": v.Severity,
			"state": v.State, "sourceType": v.SourceType, "environmentId": v.EnvironmentID,
			"subjectId": v.SubjectID, "subjectName": v.SubjectName,
		}
	}),
	itsm.StatusChangedEvent.Name(): bind(itsm.StatusChangedEvent, func(v itsm.StatusChanged) map[string]any {
		return map[string]any{"channelId": v.ChannelID, "state": v.State, "payload": v.Payload}
	}),
	dataroot.ChangedEvent.Name(): bind(dataroot.ChangedEvent, func(v dataroot.Changed) map[string]any {
		// delegated is never null, so a plugin can test membership without a nil check.
		delegated := append([]string{}, v.Delegated...)
		return map[string]any{
			"environmentId": v.EnvironmentID, "dataRoot": v.DataRoot, "previousRoot": v.PreviousRoot,
			"moveId": v.MoveID, "reason": v.Reason, "delegated": delegated,
		}
	}),
}

// Events lists the event names a plugin may subscribe to.
func Events() []string {
	out := make([]string, 0, len(binders))
	for name := range binders {
		out = append(out, name)
	}
	return out
}

// Option configures a Hub.
type Option func(*Hub)

// WithQueueSize sets each plugin's delivery queue; values below one mean one.
func WithQueueSize(n int) Option {
	return func(h *Hub) { h.queueSize = max(n, 1) }
}

// WithDetachTimeout sets how long Detach waits for an in-flight handler; values below one
// millisecond mean DefaultDetachTimeout.
func WithDetachTimeout(d time.Duration) Option {
	return func(h *Hub) {
		if d >= time.Millisecond {
			h.detachTimeout = d
		}
	}
}

// Hub owns every plugin's subscriptions. A nil *Hub, or one without a bus, accepts and ignores
// every attach, so a host with no bus still loads its plugins.
type Hub struct {
	bus       *hooks.Bus
	logger    *slog.Logger
	queueSize int

	detachTimeout  time.Duration
	busSubs        atomic.Int64
	registerPanics atomic.Uint64

	mu      sync.Mutex
	plugins map[string]*attachment
}

// NewHub returns a Hub over bus; logger may be nil.
func NewHub(bus *hooks.Bus, logger *slog.Logger, opts ...Option) *Hub {
	if logger == nil {
		logger = slog.Default()
	}
	h := &Hub{bus: bus, logger: logger, queueSize: DefaultQueueSize, detachTimeout: DefaultDetachTimeout, plugins: map[string]*attachment{}}
	for _, o := range opts {
		o(h)
	}
	return h
}

type delivery struct {
	handler func([]byte)
	payload []byte
}

type attachment struct {
	slug     string
	hub      *Hub
	declared []string
	queue    chan delivery
	stop     chan struct{}
	// gate is held while a handler runs; close takes it for good, so after close returns no
	// handler can start.
	gate    chan struct{}
	dropped atomic.Uint64
	panics  atomic.Uint64

	mu       sync.Mutex
	sealed   bool
	closed   bool
	unsub    []func()
	handlers map[string]bool
}

// Attach calls register with a subscribe function that binds one declared event to a plugin
// handler. A slug attached before is detached first, which is what a reload needs. When
// register fails, nothing it subscribed stays.
func (h *Hub) Attach(slug string, declared []string, register func(subscribe func(event string, handler func(payload []byte)) error) error) error {
	if h == nil || h.bus == nil {
		return nil
	}
	h.Detach(slug)
	a := &attachment{
		slug: slug, hub: h, declared: slices.Clone(declared), handlers: map[string]bool{},
		queue: make(chan delivery, h.queueSize), stop: make(chan struct{}), gate: make(chan struct{}, 1),
	}
	// goroutine lifecycle: ends when close closes stop; the delivery in flight finishes first.
	go a.run()
	if err := a.register(register); err != nil {
		a.close(h.detachTimeout)
		return fmt.Errorf("pluginhooks: %s: %w", slug, err)
	}
	h.mu.Lock()
	previous := h.plugins[slug]
	h.plugins[slug] = a
	h.mu.Unlock()
	if previous != nil {
		previous.close(h.detachTimeout)
	}
	return nil
}

// register runs the plugin's SubscribeHooks, seals the subscribe function afterwards and turns
// a panic in plugin code into an error, so a plugin bug cannot unwind the loader.
func (a *attachment) register(register func(subscribe func(event string, handler func(payload []byte)) error) error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			n := a.hub.registerPanics.Add(1)
			a.hub.logger.Error("pluginhooks: plugin SubscribeHooks panicked", "origin", a.slug,
				"panic", fmt.Sprint(r), "panics_total", n, "stack", string(debug.Stack()))
			err = fmt.Errorf("plugin SubscribeHooks panicked: %v", r)
		}
		a.mu.Lock()
		a.sealed = true
		a.mu.Unlock()
	}()
	return register(a.subscribe)
}

// RegisterPanics counts plugin SubscribeHooks calls that panicked and were contained.
func (h *Hub) RegisterPanics() uint64 {
	if h == nil {
		return 0
	}
	return h.registerPanics.Load()
}

// BusSubscriptions is how many bus subscriptions the hub holds for all plugins; it is zero once
// every plugin has detached, which is what a leak would break.
func (h *Hub) BusSubscriptions() int {
	if h == nil {
		return 0
	}
	return int(h.busSubs.Load())
}

// Detach removes slug's subscriptions from the bus and stops its delivery; events still queued
// for the plugin are discarded. It is a no-op for a plugin that never attached.
func (h *Hub) Detach(slug string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	a := h.plugins[slug]
	delete(h.plugins, slug)
	h.mu.Unlock()
	if a != nil {
		a.close(h.detachTimeout)
	}
}

// Attached reports whether slug has a live subscription set.
func (h *Hub) Attached(slug string) bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	_, ok := h.plugins[slug]
	return ok
}

// Dropped counts events refused because slug's queue was full.
func (h *Hub) Dropped(slug string) uint64 {
	if a := h.find(slug); a != nil {
		return a.dropped.Load()
	}
	return 0
}

// Panics counts handler panics recovered for slug.
func (h *Hub) Panics(slug string) uint64 {
	if a := h.find(slug); a != nil {
		return a.panics.Load()
	}
	return 0
}

func (h *Hub) find(slug string) *attachment {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.plugins[slug]
}

func (a *attachment) subscribe(event string, handler func([]byte)) error {
	if handler == nil {
		return hooks.ErrNilHandler
	}
	bind, known := binders[event]
	if !known || !slices.Contains(a.declared, event) {
		return fmt.Errorf("%w: %q", ErrNotDeclared, event)
	}
	// The lock spans the bus call so close cannot run between the closed check and the append,
	// which would leave a subscription nothing removes.
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sealed || a.closed {
		return ErrClosed
	}
	if a.handlers[event] {
		return fmt.Errorf("pluginhooks: %q is already subscribed", event)
	}
	unsub, err := bind(a.hub.bus, func(payload []byte) { a.enqueue(event, handler, payload) }, a.hub.logger)
	if err != nil {
		return fmt.Errorf("pluginhooks: subscribing %q: %w", event, err)
	}
	a.hub.busSubs.Add(1)
	a.handlers[event] = true
	var once sync.Once
	a.unsub = append(a.unsub, func() {
		once.Do(func() {
			unsub()
			a.hub.busSubs.Add(-1)
		})
	})
	return nil
}

// enqueue never blocks: a full queue drops the event, so the bus worker that called it moves on.
func (a *attachment) enqueue(event string, handler func([]byte), payload []byte) {
	select {
	case <-a.stop:
		return
	default:
	}
	select {
	case a.queue <- delivery{handler: handler, payload: payload}:
	default:
		n := a.dropped.Add(1)
		if n == 1 || n%100 == 0 {
			a.hub.logger.Warn("pluginhooks: plugin event queue full, event dropped",
				"origin", a.slug, "event", event, "dropped_total", n)
		}
	}
}

func (a *attachment) run() {
	for {
		select {
		case <-a.stop:
			return
		case d := <-a.queue:
			if !a.acquire() {
				return
			}
			a.call(d)
			<-a.gate
		}
	}
}

// acquire takes the gate and reports whether the plugin is still live; the check sits under the
// gate, so a handler never starts once close holds it.
func (a *attachment) acquire() bool {
	select {
	case a.gate <- struct{}{}:
	case <-a.stop:
		return false
	}
	select {
	case <-a.stop:
		<-a.gate
		return false
	default:
		return true
	}
}

func (a *attachment) call(d delivery) {
	defer func() {
		if r := recover(); r != nil {
			n := a.panics.Add(1)
			a.hub.logger.Error("pluginhooks: plugin event handler panicked", "origin", a.slug,
				"panic", fmt.Sprint(r), "panics_total", n, "stack", string(debug.Stack()))
		}
	}()
	d.handler(d.payload)
}

// close unsubscribes from the bus first, so nothing new is queued, stops the worker, then waits
// up to timeout for a handler still running. It takes the gate for good on success; on timeout
// the stuck handler keeps the gate, so the worker still never starts another.
func (a *attachment) close(timeout time.Duration) {
	a.mu.Lock()
	a.closed = true
	unsub := a.unsub
	a.unsub = nil
	a.mu.Unlock()
	for _, u := range unsub {
		u()
	}
	select {
	case <-a.stop:
		return
	default:
		close(a.stop)
	}
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case a.gate <- struct{}{}:
	case <-t.C:
		a.hub.logger.Warn("pluginhooks: a plugin handler did not finish before unload; it will start no further events",
			"origin", a.slug, "waited", timeout)
	}
}
