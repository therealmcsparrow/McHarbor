// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package pluginhooks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
)

// TestBindersManifestListAndContractAgree holds the three lists of plugin-subscribable events
// equal in one place: the hub's binders, plugincaps.HookEvents and hook_events.yaml, which the
// CLI's own test reads. An event added to one and not the others fails here.
func TestBindersManifestListAndContractAgree(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "contracts", "plugincaps", "hook_events.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Events []string `yaml:"events"`
	}
	if err := yaml.Unmarshal(raw, &contract); err != nil {
		t.Fatal(err)
	}
	hub, manifest, yamlList := Events(), slices.Clone(plugincaps.HookEvents), slices.Clone(contract.Events)
	slices.Sort(hub)
	slices.Sort(manifest)
	slices.Sort(yamlList)
	if len(hub) == 0 || !slices.Equal(hub, manifest) || !slices.Equal(manifest, yamlList) {
		t.Fatalf("binders %v, HookEvents %v, hook_events.yaml %v must be the same set", hub, manifest, yamlList)
	}
	if !slices.Contains(hub, dataroot.ChangedEvent.Name()) {
		t.Fatalf("%s must be subscribable by plugins", dataroot.ChangedEvent.Name())
	}
}

// TestDataRootChangedArrivesAsBuiltinPayload covers the payload a plugin reads: every key
// present, and delegated an array even when no plugin is delegated, so a plugin never sees null.
func TestDataRootChangedArrivesAsBuiltinPayload(t *testing.T) {
	h, bus := newHub(t)
	s := newSink()
	err := h.Attach("addon-x", []string{"environment.data_root_changed"}, func(sub func(string, func([]byte)) error) error {
		return sub("environment.data_root_changed", s.handle)
	})
	if err != nil {
		t.Fatal(err)
	}
	hooks.Publish(bus, dataroot.ChangedEvent, dataroot.Changed{
		EnvironmentID: "env-1", DataRoot: "/mnt/new", PreviousRoot: "/mnt/old", MoveID: "mv-1",
		Reason: "moved", Delegated: []string{"addon-x"},
	})
	s.wait(t)
	hooks.Publish(bus, dataroot.ChangedEvent, dataroot.Changed{EnvironmentID: "env-2", DataRoot: "/srv", Reason: "replay"})
	s.wait(t)

	s.mu.Lock()
	defer s.mu.Unlock()
	var a, b map[string]any
	if err := json.Unmarshal([]byte(s.got[0]), &a); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"environmentId": "env-1", "dataRoot": "/mnt/new", "previousRoot": "/mnt/old", "moveId": "mv-1",
		"reason": "moved", "delegated": []any{"addon-x"},
	}
	if len(a) != len(want) {
		t.Fatalf("payload keys = %v, want exactly %v", a, want)
	}
	for k, v := range want {
		got, gerr := json.Marshal(a[k])
		exp, eerr := json.Marshal(v)
		if gerr != nil || eerr != nil {
			t.Fatalf("payload[%s] does not re-encode: %v, %v", k, gerr, eerr)
		}
		if string(got) != string(exp) {
			t.Fatalf("payload[%s] = %s, want %s (payload %s)", k, got, exp, s.got[0])
		}
	}
	if err := json.Unmarshal([]byte(s.got[1]), &b); err != nil {
		t.Fatal(err)
	}
	if d, ok := b["delegated"].([]any); !ok || len(d) != 0 || b["previousRoot"] != "" || b["reason"] != "replay" {
		t.Fatalf("replay payload = %s; delegated must be an empty array", s.got[1])
	}
}
