// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package fingerprints is the contract through which the modules that own token fingerprints (agent
// tokens, SCIM bearers) report how many are still on the pre-key-ring HMAC key, without any module
// importing another; the encryption status page reads them.
//
// Layer: platform.
package fingerprints

import (
	"context"
	"sync"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// Counter counts fingerprints not yet on the ring HMAC key, keyed by table.column.
type Counter func(ctx context.Context) (map[string]int, error)

// Mover moves every fingerprint not yet on the ring HMAC key onto it and returns how many it moved;
// the encryption module runs the movers after the switch and after each sweep, so the counters clear.
type Mover func(ctx context.Context) (int, error)

// Registry collects the Counters and Movers of the modules that mount; an empty one is valid (an
// edition without those modules), and every method is safe on a nil Registry.
type Registry struct {
	mu       sync.RWMutex
	counters []Counter
	movers   []Mover
}

// AddMover registers m; a nil m or a nil Registry is ignored.
func (r *Registry) AddMover(m Mover) {
	if r == nil || m == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.movers = append(r.movers, m)
}

// Movers returns a copy of the registered Movers in registration order.
func (r *Registry) Movers() []Mover {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]Mover(nil), r.movers...)
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry { return &Registry{} }

// Add registers c; a nil c or a nil Registry is ignored.
func (r *Registry) Add(c Counter) {
	if r == nil || c == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.counters = append(r.counters, c)
}

// Counters returns a copy of the registered Counters in registration order.
func (r *Registry) Counters() []Counter {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]Counter(nil), r.counters...)
}

// Key names the Registry in a module plan; the composition root supplies it.
var Key = module.NewKey[*Registry]("fingerprints.legacy_counters")
