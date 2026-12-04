// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"sync"
	"time"
)

// maxTransferRoutes bounds the pool's route cache; one entry per agent pair that ever
// transferred, so the bound only matters for a fleet that churns environments.
const maxTransferRoutes = 4096

// routeKey is a (target, source) agent pair: reachability belongs to the pair.
type routeKey struct{ target, source string }

// TransferRoutes keeps proven direct-transfer routes per agent pair for the pool, so a route
// outlives the connection it was learned on: a relayed link is reopened per burst of
// sessions, and an agent reconnects, and neither should cost the next transfer a re-probe.
type TransferRoutes struct {
	mu     sync.Mutex
	routes map[routeKey]transferRoute
}

// NewTransferRoutes returns an empty route cache.
func NewTransferRoutes() *TransferRoutes {
	return &TransferRoutes{routes: make(map[routeKey]transferRoute)}
}

func (r *TransferRoutes) get(target, source string, now time.Time) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	route, ok := r.routes[routeKey{target, source}]
	if !ok || now.After(route.expiresAt) {
		return "", false
	}
	return route.base, true
}

func (r *TransferRoutes) put(target, source, base string, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := routeKey{target, source}
	if _, exists := r.routes[key]; !exists && len(r.routes) >= maxTransferRoutes {
		r.pruneLocked(now)
	}
	r.routes[key] = transferRoute{base: base, expiresAt: now.Add(transferRouteTTL)}
}

// pruneLocked drops expired routes and, when none had expired, the one closest to expiry.
func (r *TransferRoutes) pruneLocked(now time.Time) {
	var oldest routeKey
	var oldestAt time.Time
	for key, route := range r.routes {
		if now.After(route.expiresAt) {
			delete(r.routes, key)
			continue
		}
		if oldestAt.IsZero() || route.expiresAt.Before(oldestAt) {
			oldest, oldestAt = key, route.expiresAt
		}
	}
	if len(r.routes) >= maxTransferRoutes {
		delete(r.routes, oldest)
	}
}

func (r *TransferRoutes) forget(target, source string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.routes, routeKey{target, source})
}

func (r *TransferRoutes) len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.routes)
}

// advertises reports whether base is still one of the addresses this connection offers, so a
// cached route is not trusted for an agent that came back on a different network.
func (ac *AgentConnection) advertises(base string) bool {
	if len(ac.TransferCandidates) == 0 && ac.TransferURL == "" {
		return true
	}
	if TransferBaseOf(ac.TransferURL) == base {
		return true
	}
	for _, candidate := range ac.TransferCandidates {
		if TransferBaseOf(candidate) == base {
			return true
		}
	}
	return false
}
