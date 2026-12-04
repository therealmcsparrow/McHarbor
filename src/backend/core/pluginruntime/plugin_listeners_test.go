// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package pluginruntime

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

type recordingListener struct {
	name string
	log  *[]string
}

func (l recordingListener) PluginLoaded(slug string, _ any) {
	*l.log = append(*l.log, l.name+":loaded:"+slug)
}

func (l recordingListener) PluginUnloaded(slug string) {
	*l.log = append(*l.log, l.name+":unloaded:"+slug)
}

func TestPluginListenersAbsentIsANoOp(t *testing.T) {
	r := &Runtime{}
	r.notifyLoaded("demo", struct{}{})
	r.notifyUnloaded("demo")
	if err := checkListeners(nil); err != nil {
		t.Fatalf("an empty listener list is valid, got %v", err)
	}
}

func TestPluginListenersHearLoadAndUnloadInOrder(t *testing.T) {
	var log []string
	r := &Runtime{
		logger:        slog.New(slog.NewTextHandler(io.Discard, nil)),
		adapters:      newAdapterRegistry(),
		loaded:        map[string]*Loaded{},
		manifests:     map[string]plugin.Manifest{},
		nodeExecutors: map[string]plugin.NodeExecFunc{},
		deps:          noopRouterDeps{},
		host: HostServices{Listeners: []PluginListener{
			recordingListener{name: "a", log: &log},
			recordingListener{name: "b", log: &log},
		}},
	}
	r.notifyLoaded("demo", struct{}{})
	if err := r.UnloadOne(context.Background(), "demo"); err != nil {
		t.Fatal(err)
	}
	want := []string{"a:loaded:demo", "b:loaded:demo", "a:unloaded:demo", "b:unloaded:demo"}
	if !slices.Equal(log, want) {
		t.Fatalf("listener calls = %v, want %v", log, want)
	}
}

func TestBootRefusesANilListenerByName(t *testing.T) {
	var log []string
	_, err := Boot(context.Background(), t.TempDir(), nil, HostServices{Listeners: []PluginListener{
		recordingListener{name: "a", log: &log}, nil,
	}}, nil)
	if !errors.Is(err, ErrNilPluginListener) {
		t.Fatalf("Boot with a nil listener = %v, want ErrNilPluginListener", err)
	}
}
