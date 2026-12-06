// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"fmt"
	"sync"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

var _ plugin.HookSubscriber = (*PodmanPlugin)(nil)

// dataRootCache keeps the root the host announced per environment; the zero value is ready.
type dataRootCache struct {
	mu    sync.Mutex
	roots map[string]string
}

func (c *dataRootCache) get(envID string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.roots[envID]
}

func (c *dataRootCache) set(envID, root string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.roots == nil {
		c.roots = map[string]string{}
	}
	if root == "" {
		delete(c.roots, envID)
		return
	}
	c.roots[envID] = root
}

// dataRootChanged is the environment.data_root_changed payload, as far as this plugin reads it.
type dataRootChanged struct {
	EnvironmentID string `json:"environmentId"`
	DataRoot      string `json:"dataRoot"`
}

// SubscribeHooks follows each environment's data root, including the replay a fresh install
// gets, so the participant list has a root even when the caller names none.
func (p *PodmanPlugin) SubscribeHooks(subscribe func(event string, handler func(payload []byte)) error) error {
	if err := subscribe(eventDataRootChanged, p.handler.rememberDataRoot); err != nil {
		return fmt.Errorf("podman: subscribe %s: %w", eventDataRootChanged, err)
	}
	return nil
}

// rememberDataRoot stores an announced root; a cleared root, or one that is not an absolute
// path, is forgotten rather than guessed at.
func (h *Handler) rememberDataRoot(payload []byte) {
	var ev dataRootChanged
	if err := json.Unmarshal(payload, &ev); err != nil || ev.EnvironmentID == "" {
		if h.logger != nil {
			h.logger.Warn("podman: unreadable data-root event", "error", err)
		}
		return
	}
	h.roots.set(ev.EnvironmentID, cleanDataRootPrefix(ev.DataRoot))
}
