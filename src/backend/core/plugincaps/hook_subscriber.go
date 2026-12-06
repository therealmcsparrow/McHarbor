// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugincaps

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// HookEvents is the closed list of host bus events a plugin may subscribe to, by name. The
// pluginhooks package owns the payload of each and a test holds the two lists equal.
var HookEvents = []string{
	"environment.deleted",
	"environment.merged",
	"container.state_changed",
	"image.pulled",
	"alert.state_changed",
	"itsm.status_changed",
	"environment.data_root_changed",
}

// validateHookSubscriber holds a subscription to events that exist on the bus, each named
// once, so a typo is a refusal at install instead of a handler that never runs.
func validateHookSubscriber(c Capability) error {
	for i, ev := range c.Events {
		if !slices.Contains(HookEvents, ev) {
			return fmt.Errorf("events: unknown event %q (known: %v)", ev, HookEvents)
		}
		if slices.Contains(c.Events[:i], ev) {
			return fmt.Errorf("events: %q is listed twice", ev)
		}
	}
	return nil
}

// HookSubscriberEvents reads the events a plugin's installed manifest lets it subscribe to.
// It is nil when the plugin declares none and also when any capability is invalid, because the
// loader drops a bad set whole and a subscription must never outlive its declaration.
func HookSubscriberEvents(slug, dir string) []string {
	raw, err := os.ReadFile(filepath.Join(dir, "plugin.yaml"))
	if err != nil {
		return nil
	}
	caps, err := Parse(slug, raw)
	if err != nil {
		return nil
	}
	for _, c := range caps {
		if c.Kind == KindHookSubscriber {
			return slices.Clone(c.Events)
		}
	}
	return nil
}
