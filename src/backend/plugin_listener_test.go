// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/pluginhooks"
)

// callOffsets returns where each named method call on the receiver starts inside fn's body.
func callOffsets(t *testing.T, file, fn string, names ...string) map[string]token.Pos {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]token.Pos{}
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Name.Name != fn || fd.Body == nil {
			continue
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			for _, name := range names {
				if sel.Sel.Name == name {
					if _, seen := out[name]; !seen {
						out[name] = call.Pos()
					}
				}
			}
			return true
		})
	}
	return out
}

// TestPluginListenerSeesHooksAlreadyAttached guards the order the data-root replay relies on: the
// loader attaches a plugin's hook subscriptions before it tells the listeners the plugin loaded,
// so an event a listener publishes from PluginLoaded reaches that very plugin.
func TestPluginListenerSeesHooksAlreadyAttached(t *testing.T) {
	pos := callOffsets(t, filepath.Join("core", "pluginruntime", "loader.go"), "loadOne", "attachHooks", "notifyLoaded")
	attach, okA := pos["attachHooks"]
	notify, okN := pos["notifyLoaded"]
	if !okA || !okN {
		t.Fatalf("loadOne must call both attachHooks and notifyLoaded, found %v", pos)
	}
	if attach > notify {
		t.Fatal("loadOne tells the plugin listeners before it attaches the plugin's hooks; a replay from PluginLoaded would miss the plugin")
	}

	// The same order, run: attach as the loader does, then publish from PluginLoaded.
	bus := hooks.NewBus(hooks.WithWorkers(1))
	t.Cleanup(func() {
		if err := bus.Close(context.Background()); err != nil {
			t.Errorf("closing the bus: %v", err)
		}
	})
	hub := pluginhooks.NewHub(bus, nil)
	got := make(chan map[string]any, 1)
	if err := hub.Attach("p", []string{dr.ChangedEvent.Name()}, func(subscribe func(string, func([]byte)) error) error {
		return subscribe(dr.ChangedEvent.Name(), func(payload []byte) {
			var v map[string]any
			if json.Unmarshal(payload, &v) == nil {
				got <- v
			}
		})
	}); err != nil {
		t.Fatal(err)
	}
	listener := publishOnLoad{bus: bus}
	listener.PluginLoaded("p", nil)
	select {
	case v := <-got:
		if v["reason"] != "replay" {
			t.Fatalf("payload = %v", v)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("an event published from PluginLoaded never reached the plugin that just loaded")
	}
}

// publishOnLoad stands in for the data-root replayer: it publishes one replay as a plugin loads.
type publishOnLoad struct{ bus *hooks.Bus }

func (l publishOnLoad) PluginLoaded(string, any) {
	hooks.Publish(l.bus, dr.ChangedEvent, dr.Changed{EnvironmentID: "env", DataRoot: "/srv/data", Reason: "replay"})
}

func (l publishOnLoad) PluginUnloaded(string) {}

// TestPluginListenerIncludesTheDataRootReplayer fails when the plugin host stops handing the
// data-root replayer to the runtime, which would leave a plugin installed after a root was set
// without the root until the next restart.
func TestPluginListenerIncludesTheDataRootReplayer(t *testing.T) {
	raw, err := os.ReadFile("plugin_boot.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	for _, want := range []string{"module.Optional(r, dataroot.ReplayerKey)", "module.Lookup(s, dataroot.ReplayerKey)"} {
		if !strings.Contains(src, want) {
			t.Fatalf("plugin_boot.go must contain %q", want)
		}
	}
}
