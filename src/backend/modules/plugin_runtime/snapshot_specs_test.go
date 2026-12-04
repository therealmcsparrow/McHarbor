// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugin_runtime

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

type snapshotSpecsEnvelope struct {
	Data map[string]plugin.SnapshotAdapterSpec `json:"data"`
}

type snapshotAdapterSource struct {
	adapterSource
	specs map[string]plugin.SnapshotAdapterSpec
}

func (snapshotAdapterSource) LoadCounts() (loaded, failed int) { return 0, 0 }

func (snapshotAdapterSource) Rescan(context.Context) error { return nil }

func (s snapshotAdapterSource) SnapshotAdapterSpecs() map[string]plugin.SnapshotAdapterSpec {
	return s.specs
}

func snapshotSpecs(t *testing.T, h *Handler) map[string]plugin.SnapshotAdapterSpec {
	t.Helper()
	rec := httptest.NewRecorder()
	h.handleSnapshotAdapters(rec, httptest.NewRequest(http.MethodGet, "/plugins/loader/snapshot-adapters", nil))
	var env snapshotSpecsEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body.String(), err)
	}
	return env.Data
}

func TestSnapshotAdaptersWithoutBuiltinListerListsNothingBuiltin(t *testing.T) {
	if got := snapshotSpecs(t, &Handler{}); len(got) != 0 {
		t.Fatalf("no lister and no runtime must list nothing, got %v", got)
	}
}

func TestSnapshotAdaptersMergeBuiltinsUnderPluginDrivers(t *testing.T) {
	plugins := snapshotAdapterSource{specs: map[string]plugin.SnapshotAdapterSpec{"zfs": {Driver: "zfs", Slug: "snapshot-zfs"}}}
	h := &Handler{app: &router.AppDeps{PluginAdapters: plugins}, builtinSnapshots: func() map[string]plugin.SnapshotAdapterSpec {
		return map[string]plugin.SnapshotAdapterSpec{
			"zfs":   {Driver: "zfs", Slug: "mcharbor"},
			"btrfs": {Driver: "btrfs", Slug: "mcharbor"},
		}
	}}
	got := snapshotSpecs(t, h)
	if got["btrfs"].Slug != "mcharbor" {
		t.Fatalf("a builtin driver no plugin replaces must be listed, got %v", got)
	}
	if got["zfs"].Slug != "snapshot-zfs" {
		t.Fatalf("an installed plugin must win over the builtin of the same driver, got %v", got)
	}
}
