// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package reconciler

import "testing"

func TestPluginKindSourcesFollowsLoadAndUnload(t *testing.T) {
	const slug = "t-listener"
	t.Cleanup(func() { unregisterKindSource(slug) })

	PluginKindSources{}.PluginLoaded(slug, &fakeKinds{})
	if _, ok := kindSourceFor(slug); !ok {
		t.Fatal("a plugin implementing desiredstate.Provider must be registered on load")
	}
	PluginKindSources{}.PluginLoaded(slug, struct{}{})
	if _, ok := kindSourceFor(slug); ok {
		t.Fatal("a reload without the contract must drop the earlier provider")
	}
	PluginKindSources{}.PluginLoaded(slug, &fakeKinds{})
	PluginKindSources{}.PluginUnloaded(slug)
	if _, ok := kindSourceFor(slug); ok {
		t.Fatal("an unloaded plugin must leave no provider behind")
	}
}
