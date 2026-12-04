// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package hooks

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Default bounds of a Bridge: queued outbound events, remembered inbound ids, and how long
// one broadcast may take before the sender moves on to the next event.
const (
	DefaultBridgeQueue       = 256
	DefaultBridgeSeen        = 4096
	DefaultBridgeSendTimeout = 10 * time.Second
)

// maxBridgeMessage bounds one bridged envelope; an invalidation is a few fields of JSON.
const maxBridgeMessage = 64 << 10

// bridgeEnvelopeVersion labels the wire shape, so a node on another build refuses what it
// cannot read instead of decoding it wrongly.
const bridgeEnvelopeVersion = 1

// ErrNoBridge is returned when an event is shared on, or received by, a nil Bridge.
var ErrNoBridge = errors.New("hooks: no cluster bridge")

// ErrNoTransport is returned by NewBridge without a transport to send through.
var ErrNoTransport = errors.New("hooks: cluster bridge has no transport")

// ErrNoNodeID is returned by NewBridge without this node's id, which every envelope names.
var ErrNoNodeID = errors.New("hooks: cluster bridge has no node id")

// ErrAlreadyShared is returned when one event, or two events of one name, are shared twice.
var ErrAlreadyShared = errors.New("hooks: event already shared")

// ErrBridgeRefused wraps every reason an inbound envelope is not delivered.
var ErrBridgeRefused = errors.New("hooks: cluster event refused")

// ClusterTransport carries one encoded envelope to every other live node. The receiving
// node hands it to its own Bridge's ReceiveClusterEvent with the authenticated sender.
type ClusterTransport interface {
	BroadcastClusterEvent(ctx context.Context, msg []byte) error
}

// BridgeOption configures a Bridge.
type BridgeOption func(*bridgeConfig)

type bridgeConfig struct {
	queue   int
	seen    int
	timeout time.Duration
	logger  *slog.Logger
}

// WithBridgeQueue sets how many outbound events wait for the sender before the oldest is dropped.
func WithBridgeQueue(n int) BridgeOption { return func(c *bridgeConfig) { c.queue = max(n, 1) } }

// WithBridgeSeen sets how many inbound event ids are remembered for deduplication.
func WithBridgeSeen(n int) BridgeOption { return func(c *bridgeConfig) { c.seen = max(n, 1) } }

// WithBridgeSendTimeout bounds one broadcast, so a dead peer cannot stall the queue forever.
func WithBridgeSendTimeout(d time.Duration) BridgeOption {
	return func(c *bridgeConfig) {
		if d > 0 {
			c.timeout = d
		}
	}
}

// WithBridgeLogger sets where drops and send failures are logged; nil keeps the default.
func WithBridgeLogger(l *slog.Logger) BridgeOption {
	return func(c *bridgeConfig) {
		if l != nil {
			c.logger = l
		}
	}
}

// bridgeEnvelope is the wire form of one bridged event.
type bridgeEnvelope struct {
	V       int             `json:"v"`
	ID      string          `json:"id"`
	Event   string          `json:"event"`
	Origin  string          `json:"origin"`
	Payload json.RawMessage `json:"payload"`
}

// Bridge fans the events it was told to share out to the other nodes of a cluster and
// delivers theirs here as the same typed events. Only events passed to ShareEvent cross;
// an event received from another node is delivered locally and never sent on again.
type Bridge struct {
	bus       *Bus
	node      string
	transport ClusterTransport
	log       *slog.Logger
	timeout   time.Duration

	regMu    sync.Mutex
	decoders map[string]func(origin string, payload json.RawMessage) error
	removes  []func()

	qMu    sync.Mutex
	queue  [][]byte
	qCap   int
	closed bool
	wake   chan struct{}

	seenMu    sync.Mutex
	seen      map[string]struct{}
	seenOrder []string
	seenCap   int

	// cancel ends the sender and any broadcast in flight; done closes when the sender has returned.
	cancel context.CancelFunc
	done   chan struct{}

	dropped    atomic.Uint64
	duplicates atomic.Uint64
	failures   atomic.Uint64
}

// NewBridge starts a Bridge on bus that sends through transport as nodeID; its sender
// goroutine lives until Close.
func NewBridge(bus *Bus, nodeID string, transport ClusterTransport, opts ...BridgeOption) (*Bridge, error) {
	if bus == nil {
		return nil, ErrNoBus
	}
	if transport == nil {
		return nil, ErrNoTransport
	}
	if strings.TrimSpace(nodeID) == "" {
		return nil, ErrNoNodeID
	}
	c := bridgeConfig{queue: DefaultBridgeQueue, seen: DefaultBridgeSeen, timeout: DefaultBridgeSendTimeout, logger: bus.log}
	for _, o := range opts {
		o(&c)
	}
	ctx, cancel := context.WithCancel(context.Background())
	br := &Bridge{
		bus: bus, node: nodeID, transport: transport, log: c.logger, timeout: c.timeout,
		decoders: map[string]func(string, json.RawMessage) error{},
		qCap:     c.queue, wake: make(chan struct{}, 1),
		seen: map[string]struct{}{}, seenCap: c.seen,
		cancel: cancel, done: make(chan struct{}),
	}
	// goroutine lifecycle: send returns when Close cancels ctx; done tells Close it has.
	go br.send(ctx)
	return br, nil
}

// Bus is the bus the bridge publishes received events on and listens to for shared ones.
func (br *Bridge) Bus() *Bus {
	if br == nil {
		return nil
	}
	return br.bus
}

// ShareEvent opts e in to the cluster: values published on this node go to every other
// node, and values received from another node are published here. T must survive a JSON
// round trip, because that is what crosses the wire.
func ShareEvent[T any](br *Bridge, e *Event[T]) error {
	if br == nil {
		return ErrNoBridge
	}
	if e == nil {
		return ErrNilHandler
	}
	br.regMu.Lock()
	defer br.regMu.Unlock()
	if _, dup := br.decoders[e.name]; dup {
		return fmt.Errorf("%w: %s", ErrAlreadyShared, e.name)
	}
	remove, err := Subscribe(br.bus, e, func(ctx context.Context, v T) {
		// A received value is published here with its origin; sending it again is how a
		// cluster would echo one event forever.
		if _, remote := RemoteOrigin(ctx); remote {
			return
		}
		br.enqueue(e.name, v)
	})
	if err != nil {
		return err
	}
	br.decoders[e.name] = func(origin string, payload json.RawMessage) error {
		var v T
		if err := json.Unmarshal(payload, &v); err != nil {
			return fmt.Errorf("%w: %s payload: %w", ErrBridgeRefused, e.name, err)
		}
		publish(br.bus, e, v, origin)
		return nil
	}
	br.removes = append(br.removes, remove)
	return nil
}

func newEventID() (string, error) {
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

// enqueue encodes v and queues it for the sender, dropping the oldest queued event when the
// queue is full; it never waits, because it runs on a bus worker.
func (br *Bridge) enqueue(event string, v any) {
	payload, err := json.Marshal(v)
	if err != nil {
		br.countDrop(event, "encoding: "+err.Error())
		return
	}
	id, err := newEventID()
	if err != nil {
		br.countDrop(event, "event id: "+err.Error())
		return
	}
	msg, err := json.Marshal(bridgeEnvelope{V: bridgeEnvelopeVersion, ID: id, Event: event, Origin: br.node, Payload: payload})
	if err != nil || len(msg) > maxBridgeMessage {
		br.countDrop(event, "envelope too large or unencodable")
		return
	}
	br.remember(id)

	br.qMu.Lock()
	if br.closed {
		br.qMu.Unlock()
		br.countDrop(event, "bridge closed")
		return
	}
	full := len(br.queue) >= br.qCap
	if full {
		br.queue[0] = nil
		br.queue = br.queue[1:]
	}
	br.queue = append(br.queue, msg)
	br.qMu.Unlock()
	if full {
		br.countDrop(event, "queue full, oldest dropped")
	}
	select {
	case br.wake <- struct{}{}:
	default:
	}
}

func (br *Bridge) countDrop(event, why string) {
	n := br.dropped.Add(1)
	// A stuck peer drops in bursts; logging each one would add load exactly when there is too much.
	if n != 1 && n%1000 != 0 {
		return
	}
	br.log.Warn("hooks: cluster event dropped", "event", event, "reason", why, "dropped_total", n)
}

// send delivers queued envelopes one at a time, oldest first, until Close.
func (br *Bridge) send(base context.Context) {
	defer close(br.done)
	for {
		select {
		case <-base.Done():
			return
		case <-br.wake:
		}
		for {
			br.qMu.Lock()
			if len(br.queue) == 0 {
				br.qMu.Unlock()
				break
			}
			msg := br.queue[0]
			br.queue[0] = nil
			br.queue = br.queue[1:]
			br.qMu.Unlock()

			ctx, cancel := context.WithTimeout(base, br.timeout)
			err := br.transport.BroadcastClusterEvent(ctx, msg)
			cancel()
			if err != nil {
				n := br.failures.Add(1)
				if n == 1 || n%100 == 0 {
					br.log.Warn("hooks: cluster event not delivered to every node", "error", err, "failures_total", n)
				}
			}
			if base.Err() != nil {
				return
			}
		}
	}
}

// remember records id and reports whether it was new; the oldest id is forgotten past the bound.
func (br *Bridge) remember(id string) bool {
	br.seenMu.Lock()
	defer br.seenMu.Unlock()
	if _, ok := br.seen[id]; ok {
		return false
	}
	if len(br.seenOrder) >= br.seenCap {
		delete(br.seen, br.seenOrder[0])
		br.seenOrder = br.seenOrder[1:]
	}
	br.seen[id] = struct{}{}
	br.seenOrder = append(br.seenOrder, id)
	return true
}

// ReceiveClusterEvent delivers an envelope from, the node the transport authenticated, as
// the typed event it names. An id already seen is accepted and not delivered again.
func (br *Bridge) ReceiveClusterEvent(_ context.Context, from string, msg []byte) error {
	if br == nil {
		return ErrNoBridge
	}
	if len(msg) > maxBridgeMessage {
		return fmt.Errorf("%w: %d bytes exceeds %d", ErrBridgeRefused, len(msg), maxBridgeMessage)
	}
	var env bridgeEnvelope
	if err := json.Unmarshal(msg, &env); err != nil {
		return fmt.Errorf("%w: not an envelope: %w", ErrBridgeRefused, err)
	}
	switch {
	case env.V != bridgeEnvelopeVersion:
		return fmt.Errorf("%w: envelope version %d", ErrBridgeRefused, env.V)
	case env.ID == "" || len(env.ID) > 64:
		return fmt.Errorf("%w: missing or oversized id", ErrBridgeRefused)
	case strings.TrimSpace(from) == "" || env.Origin != from:
		return fmt.Errorf("%w: origin %q is not the sending node %q", ErrBridgeRefused, env.Origin, from)
	case env.Origin == br.node:
		return fmt.Errorf("%w: this node's own event came back", ErrBridgeRefused)
	}
	br.regMu.Lock()
	decode, ok := br.decoders[env.Event]
	br.regMu.Unlock()
	if !ok {
		return fmt.Errorf("%w: event %q is not shared on this node", ErrBridgeRefused, env.Event)
	}
	if !br.remember(env.ID) {
		br.duplicates.Add(1)
		return nil
	}
	return decode(env.Origin, env.Payload)
}

// Dropped counts outbound events lost to a full queue, a closed bridge or an encoding failure.
func (br *Bridge) Dropped() uint64 {
	if br == nil {
		return 0
	}
	return br.dropped.Load()
}

// Duplicates counts inbound envelopes whose id had already been delivered.
func (br *Bridge) Duplicates() uint64 {
	if br == nil {
		return 0
	}
	return br.duplicates.Load()
}

// Close unsubscribes, stops the sender and abandons what is still queued: a cluster event
// is best-effort, and a node shutting down owes its peers nothing further.
func (br *Bridge) Close(ctx context.Context) error {
	if br == nil {
		return nil
	}
	br.regMu.Lock()
	removes := br.removes
	br.removes = nil
	br.regMu.Unlock()
	for _, rm := range removes {
		rm()
	}
	br.qMu.Lock()
	br.closed = true
	br.queue = nil
	br.qMu.Unlock()
	br.cancel()
	select {
	case <-br.done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("hooks: cluster bridge stop: %w", ctx.Err())
	}
}
