// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package pluginruntime

import (
	"errors"
	"fmt"
)

// PluginListener hears every plugin the runtime loads or unloads, so a module that keeps its
// own registry of one spec's providers learns of them without core naming that module.
type PluginListener interface {
	// PluginLoaded receives the initialised plugin; the listener asserts the spec it serves and
	// forgets slug when the instance no longer implements it, since a reload can drop a spec.
	PluginLoaded(slug string, instance any)
	// PluginUnloaded tells the listener that slug was disabled or uninstalled.
	PluginUnloaded(slug string)
}

// ErrNilPluginListener refuses a nil entry in HostServices.Listeners at Boot, which would
// otherwise panic on the first plugin that finishes loading.
var ErrNilPluginListener = errors.New("pluginruntime: nil plugin listener")

// checkListeners names the first nil listener; an empty list is valid and hears nothing.
func checkListeners(listeners []PluginListener) error {
	for i, l := range listeners {
		if l == nil {
			return fmt.Errorf("%w at index %d", ErrNilPluginListener, i)
		}
	}
	return nil
}

// notifyLoaded tells every listener, in registration order, that slug finished loading.
func (r *Runtime) notifyLoaded(slug string, instance any) {
	for _, l := range r.host.Listeners {
		l.PluginLoaded(slug, instance)
	}
}

// notifyUnloaded tells every listener, in registration order, that slug is gone.
func (r *Runtime) notifyUnloaded(slug string) {
	for _, l := range r.host.Listeners {
		l.PluginUnloaded(slug)
	}
}
