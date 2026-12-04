// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package pluginruntime

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/contracts/containers"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/core/pluginhooks"
)

// hookPlugin is a plugin that implements only the optional HookSubscriber half, the way a
// built .so would: builtin types only.
type hookPlugin struct {
	events chan string
	err    error
}

func (p *hookPlugin) SubscribeHooks(subscribe func(event string, handler func(payload []byte)) error) error {
	if err := subscribe("image.pulled", func(payload []byte) { p.events <- string(payload) }); err != nil {
		p.err = err
	}
	return nil
}

var _ plugin.HookSubscriber = (*hookPlugin)(nil)

func hookRuntime(t *testing.T) (*Runtime, *hooks.Bus, *pluginhooks.Hub) {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	bus := hooks.NewBus(hooks.WithLogger(logger))
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := bus.Close(ctx); err != nil {
			t.Error(err)
		}
	})
	hub := pluginhooks.NewHub(bus, logger)
	return &Runtime{
		logger:        logger,
		host:          HostServices{Hooks: hub},
		adapters:      newAdapterRegistry(),
		loaded:        map[string]*Loaded{},
		manifests:     map[string]plugin.Manifest{},
		nodeExecutors: map[string]plugin.NodeExecFunc{},
		deps:          noopRouterDeps{},
	}, bus, hub
}

func manifestDir(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "plugin.yaml"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

const hookManifest = "slug: addon-x\ncontributes:\n  capabilities:\n    - kind: hook-subscriber\n      events: [image.pulled]\n"

// TestHookSubscriberIsAttachedOnLoadAndDetachedOnUnload covers the loader seam end to end:
// the declared event reaches the plugin as plain JSON, and unloading stops it.
func TestHookSubscriberIsAttachedOnLoadAndDetachedOnUnload(t *testing.T) {
	r, bus, _ := hookRuntime(t)
	p := &hookPlugin{events: make(chan string, 4)}
	r.attachHooks("addon-x", manifestDir(t, hookManifest), p)
	if p.err != nil {
		t.Fatalf("a declared event was refused: %v", p.err)
	}
	hooks.Publish(bus, containers.ImagePulledEvent, containers.ImagePulled{EnvironmentID: "e1", Ref: "nginx:1", Action: "pull"})
	select {
	case got := <-p.events:
		if got != `{"action":"pull","environmentId":"e1","ref":"nginx:1"}` {
			t.Fatalf("payload = %s", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the plugin received nothing")
	}

	if err := r.UnloadOne(context.Background(), "addon-x"); err != nil {
		t.Fatalf("unload: %v", err)
	}
	hooks.Publish(bus, containers.ImagePulledEvent, containers.ImagePulled{Ref: "after"})
	select {
	case got := <-p.events:
		t.Fatalf("an unloaded plugin received %s", got)
	case <-time.After(150 * time.Millisecond):
	}
}

// TestPluginWithoutADeclarationSubscribesToNothing is the opt-in rule: implementing the
// interface grants nothing; the manifest does.
func TestPluginWithoutADeclarationSubscribesToNothing(t *testing.T) {
	r, bus, hub := hookRuntime(t)
	p := &hookPlugin{events: make(chan string, 4)}
	r.attachHooks("addon-x", manifestDir(t, "slug: addon-x\n"), p)
	if hub.Attached("addon-x") {
		t.Fatal("a plugin with no hook-subscriber declaration was attached")
	}
	hooks.Publish(bus, containers.ImagePulledEvent, containers.ImagePulled{Ref: "x"})
	select {
	case got := <-p.events:
		t.Fatalf("received %s without declaring", got)
	case <-time.After(100 * time.Millisecond):
	}
}

// TestPluginWithoutTheInterfaceOrHubIsLeftAlone covers absence on both sides: a plugin that
// does not implement HookSubscriber, and a host with no hub.
func TestPluginWithoutTheInterfaceOrHubIsLeftAlone(t *testing.T) {
	r, _, hub := hookRuntime(t)
	r.attachHooks("addon-x", manifestDir(t, hookManifest), struct{}{})
	if hub.Attached("addon-x") {
		t.Fatal("a plugin without SubscribeHooks was attached")
	}
	bare := &Runtime{logger: r.logger}
	bare.attachHooks("addon-x", manifestDir(t, hookManifest), &hookPlugin{events: make(chan string, 1)})
}
