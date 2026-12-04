// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package incidents

import (
	"sort"
	"sync"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incidentsource"
)

// sourceRegistry holds the loaded plugins that raise incidents, keyed by slug. It lives
// with the engine that reads it; the plugin runtime reaches it through PluginSources.
var (
	sourceMu        sync.RWMutex
	sourceProviders = map[string]incidentsource.Provider{}
)

// registerSource publishes a plugin's provider; a second call for the same slug replaces
// the first, which is what a plugin repair or update needs.
func registerSource(slug string, p incidentsource.Provider) {
	if slug == "" || p == nil {
		return
	}
	sourceMu.Lock()
	defer sourceMu.Unlock()
	sourceProviders[slug] = p
}

// unregisterSource drops a plugin's provider, so the engine stops asking a plugin that is
// no longer there.
func unregisterSource(slug string) {
	sourceMu.Lock()
	defer sourceMu.Unlock()
	delete(sourceProviders, slug)
}

// sourceFor returns the provider for slug, if that plugin is loaded and opted in.
func sourceFor(slug string) (incidentsource.Provider, bool) {
	sourceMu.RLock()
	defer sourceMu.RUnlock()
	p, ok := sourceProviders[slug]
	return p, ok
}

// sourceSlugs lists the plugins currently providing incidents, sorted for stable output.
func sourceSlugs() []string {
	sourceMu.RLock()
	defer sourceMu.RUnlock()
	out := make([]string, 0, len(sourceProviders))
	for slug := range sourceProviders {
		out = append(out, slug)
	}
	sort.Strings(out)
	return out
}

// PluginSources is the plugin runtime's listener for the incidentsource contract: main.go
// passes it in pluginruntime.HostServices.Listeners, so core never names this module.
type PluginSources struct{}

// PluginLoaded publishes a plugin that opted into the incidentsource contract and drops one
// that did not, so a reload that removed the contract takes effect.
func (PluginSources) PluginLoaded(slug string, instance any) {
	provider, ok := instance.(incidentsource.Provider)
	if !ok {
		unregisterSource(slug)
		return
	}
	registerSource(slug, provider)
}

// PluginUnloaded forgets a disabled or uninstalled plugin.
func (PluginSources) PluginUnloaded(slug string) { unregisterSource(slug) }
