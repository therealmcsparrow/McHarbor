// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package hooks is the typed hook extension point: a Filter lets ordered gates
// transform or veto a value synchronously, an Event fans a value out to
// subscribers asynchronously without ever blocking the publisher.
//
// Points are typed keys declared once by the package that owns them; a Bus is
// the host-owned registry they are registered on, so there is no package-level
// state. It must never be imported from core/plugin/** or a plugin-linked
// package: plugins reach hooks through the plugin ABI only (Phase 8).
//
// Layer: prims.
package hooks

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// Default sizes for the event worker pool; both are bounded so a burst of
// events costs a fixed amount of memory and goroutines.
const (
	DefaultWorkers   = 4
	DefaultQueueSize = 1024
)

// ErrNoBus is returned when a hook is registered on a nil Bus, the one place
// absence is an error: a registration that silently vanished would never run.
var ErrNoBus = errors.New("hooks: no bus")

// ErrClosed is returned when a subscriber is added to a Bus that has been closed.
var ErrClosed = errors.New("hooks: bus closed")

// ErrNilHandler is returned when a nil filter or event handler is registered.
var ErrNilHandler = errors.New("hooks: nil handler")

// ErrFilterPanic wraps a panic recovered from a filter, so a broken gate fails
// closed with an error instead of taking the request goroutine down.
var ErrFilterPanic = errors.New("hooks: filter panicked")

// Veto is the error a filter returns to refuse a value; Code is the i18n code
// the caller responds with and Cause, when set, is the reason for the log.
type Veto struct {
	Code  i18n.MsgCode
	Cause error
}

// NewVeto returns a Veto for code; cause may be nil.
func NewVeto(code i18n.MsgCode, cause error) *Veto {
	return &Veto{Code: code, Cause: cause}
}

// Error renders the code and, when present, the cause.
func (v *Veto) Error() string {
	if v.Cause != nil {
		return fmt.Sprintf("vetoed (%s): %v", v.Code, v.Cause)
	}
	return fmt.Sprintf("vetoed (%s)", v.Code)
}

// Unwrap exposes the cause to errors.Is and errors.As.
func (v *Veto) Unwrap() error { return v.Cause }

// VetoOf returns the Veto in err's chain, so a caller can answer with its i18n code.
func VetoOf(err error) (*Veto, bool) {
	var v *Veto
	if errors.As(err, &v) {
		return v, true
	}
	return nil, false
}

// Option configures a Bus.
type Option func(*config)

type config struct {
	workers   int
	queueSize int
	logger    *slog.Logger
}

// WithWorkers sets the number of event workers; values below one mean one.
func WithWorkers(n int) Option {
	return func(c *config) { c.workers = max(n, 1) }
}

// WithQueueSize sets how many published events may wait for a worker before
// Publish starts dropping; values below one mean one.
func WithQueueSize(n int) Option {
	return func(c *config) { c.queueSize = max(n, 1) }
}

// WithLogger sets where recovered panics and drops are logged; nil keeps the default.
func WithLogger(l *slog.Logger) Option {
	return func(c *config) {
		if l != nil {
			c.logger = l
		}
	}
}

// Bus holds every registered filter and subscriber and owns the event workers.
// A nil *Bus is a valid, empty bus for RunFilter and Publish.
type Bus struct {
	log *slog.Logger

	regMu   sync.RWMutex
	filters map[any][]filterEntry
	subs    map[any][]subEntry
	seq     uint64

	// sendMu serialises Publish's send against Close's close(queue); Publish
	// holds it shared, so publishers never wait on one another.
	sendMu sync.RWMutex
	closed bool
	queue  chan func(context.Context)

	// cancel ends the workers' context when Close gives up draining.
	cancel  context.CancelFunc
	workers sync.WaitGroup

	dropped atomic.Uint64
	panics  atomic.Uint64
}

// NewBus starts a Bus and its event workers; the workers live until Close.
func NewBus(opts ...Option) *Bus {
	c := config{workers: DefaultWorkers, queueSize: DefaultQueueSize, logger: slog.Default()}
	for _, o := range opts {
		o(&c)
	}
	ctx, cancel := context.WithCancel(context.Background())
	b := &Bus{
		log:     c.logger,
		filters: map[any][]filterEntry{},
		subs:    map[any][]subEntry{},
		queue:   make(chan func(context.Context), c.queueSize),
		cancel:  cancel,
	}
	b.workers.Add(c.workers)
	for range c.workers {
		// goroutine lifecycle: each worker exits when Close closes the queue and it has drained.
		go b.work(ctx)
	}
	return b
}

func (b *Bus) work(ctx context.Context) {
	defer b.workers.Done()
	for job := range b.queue {
		job(ctx)
	}
}

// Dropped counts events Publish refused because the queue was full or the bus closed.
func (b *Bus) Dropped() uint64 {
	if b == nil {
		return 0
	}
	return b.dropped.Load()
}

// Panics counts event handlers that panicked and were recovered.
func (b *Bus) Panics() uint64 {
	if b == nil {
		return 0
	}
	return b.panics.Load()
}

// Close stops accepting events and waits for queued ones to finish. When ctx
// ends first, handlers see their context cancelled and Close returns ctx's error.
func (b *Bus) Close(ctx context.Context) error {
	if b == nil {
		return nil
	}
	b.sendMu.Lock()
	if !b.closed {
		b.closed = true
		close(b.queue)
	}
	b.sendMu.Unlock()

	done := make(chan struct{})
	// goroutine lifecycle: ends when every worker has returned, which closing the queue guarantees.
	go func() {
		b.workers.Wait()
		close(done)
	}()
	select {
	case <-done:
		b.cancel()
		return nil
	case <-ctx.Done():
		b.cancel()
		<-done
		return fmt.Errorf("hooks: drain: %w", ctx.Err())
	}
}

func (b *Bus) nextSeq() uint64 {
	b.seq++
	return b.seq
}
