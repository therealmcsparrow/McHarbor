// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package tlsreload is the contract for the server's certificate hot-reloader,
// which main.go builds only after every module is mounted.
//
// Layer: platform.
package tlsreload

import (
	"sync"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// Reloader swaps the serving certificate in memory and names the file it reads.
type Reloader interface {
	Reload() (string, error)
	CertPath() string
}

// Holder carries the Reloader from where main.go builds it, after the mounts, to
// the modules that took the Holder at mount time. Empty means plain HTTP.
type Holder struct {
	mu sync.RWMutex
	r  Reloader
}

// NewHolder returns an empty Holder.
func NewHolder() *Holder { return &Holder{} }

// Store publishes r; a nil r leaves the Holder empty.
func (h *Holder) Store(r Reloader) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.r = r
}

// Current returns the published Reloader, or nil when none is (or h is nil).
func (h *Holder) Current() Reloader {
	if h == nil {
		return nil
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.r
}

// Key names the reloader Holder in a module plan; main.go supplies it.
var Key = module.NewKey[*Holder]("tlsreload")
