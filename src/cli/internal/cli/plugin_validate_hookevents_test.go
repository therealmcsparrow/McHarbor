// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestHookEventsMirrorTheContract holds the CLI's list of subscribable bus events to the
// contract the host's own test reads, so `plugin dev validate` accepts exactly the events the
// loader does and a new host event cannot ship without it.
func TestHookEventsMirrorTheContract(t *testing.T) {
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
	got, want := slices.Clone(pluginHookEvents), slices.Clone(contract.Events)
	slices.Sort(got)
	slices.Sort(want)
	if len(want) == 0 || !slices.Equal(got, want) {
		t.Fatalf("pluginHookEvents = %v, contract = %v", got, want)
	}
}
