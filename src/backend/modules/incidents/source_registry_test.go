// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package incidents

import "testing"

func TestPluginSourcesFollowsLoadAndUnload(t *testing.T) {
	const slug = "t-listener"
	t.Cleanup(func() { unregisterSource(slug) })

	PluginSources{}.PluginLoaded(slug, &fakeSource{})
	if _, ok := sourceFor(slug); !ok {
		t.Fatal("a plugin implementing incidentsource.Provider must be registered on load")
	}
	PluginSources{}.PluginLoaded(slug, struct{}{})
	if _, ok := sourceFor(slug); ok {
		t.Fatal("a reload without the contract must drop the earlier provider")
	}
	PluginSources{}.PluginLoaded(slug, &fakeSource{})
	PluginSources{}.PluginUnloaded(slug)
	if _, ok := sourceFor(slug); ok {
		t.Fatal("an unloaded plugin must leave no provider behind")
	}
}
