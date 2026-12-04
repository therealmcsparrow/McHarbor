// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package reconciler

import (
	"sort"
	"sync"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/desiredstate"
)

// sourceRegistry holds the loaded plugins whose kinds the reconciler manages, keyed by slug. It lives
// with the reconciler that reads it; the plugin runtime reaches it through PluginKindSources.
var (
	kindMu        sync.RWMutex
	kindProviders = map[string]desiredstate.Provider{}
)

// registerKindSource publishes a plugin's provider; a second call for the same slug replaces
// the first, which is what a plugin repair or update needs.
func registerKindSource(slug string, p desiredstate.Provider) {
	if slug == "" || p == nil {
		return
	}
	kindMu.Lock()
	defer kindMu.Unlock()
	kindProviders[slug] = p
}

// unregisterKindSource drops a plugin's provider, so the reconciler stops asking a plugin that is
// no longer there.
func unregisterKindSource(slug string) {
	kindMu.Lock()
	defer kindMu.Unlock()
	delete(kindProviders, slug)
}

// kindSourceFor returns the provider for slug, if that plugin is loaded and opted in.
func kindSourceFor(slug string) (desiredstate.Provider, bool) {
	kindMu.RLock()
	defer kindMu.RUnlock()
	p, ok := kindProviders[slug]
	return p, ok
}

// kindSourceSlugs lists the plugins currently providing desired-state kinds, sorted for stable output.
func kindSourceSlugs() []string {
	kindMu.RLock()
	defer kindMu.RUnlock()
	out := make([]string, 0, len(kindProviders))
	for slug := range kindProviders {
		out = append(out, slug)
	}
	sort.Strings(out)
	return out
}

// PluginKindSources is the plugin runtime's listener for the desiredstate contract: main.go
// passes it in pluginruntime.HostServices.Listeners, so core never names this module.
type PluginKindSources struct{}

// PluginLoaded publishes a plugin that opted into the desiredstate contract and drops one
// that did not, so a reload that removed the contract takes effect.
func (PluginKindSources) PluginLoaded(slug string, instance any) {
	provider, ok := instance.(desiredstate.Provider)
	if !ok {
		unregisterKindSource(slug)
		return
	}
	registerKindSource(slug, provider)
}

// PluginUnloaded forgets a disabled or uninstalled plugin.
func (PluginKindSources) PluginUnloaded(slug string) { unregisterKindSource(slug) }
