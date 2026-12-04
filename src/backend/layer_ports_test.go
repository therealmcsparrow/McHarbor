// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/db"
	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/pluginruntime"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// TestDemoBootDatabasePinsDemoDB keeps the demo marker ahead of every database source now
// that dbconfig takes it as an override instead of importing core/demo.
func TestDemoBootDatabasePinsDemoDB(t *testing.T) {
	dir := t.TempDir()
	if _, ok, err := demoBootDatabase(dir); ok || err != nil {
		t.Fatalf("no marker: ok=%v err=%v, want neither", ok, err)
	}
	m, err := coredemo.NewMarker("u1")
	if err != nil {
		t.Fatal(err)
	}
	if err := coredemo.WriteMarker(dir, m); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := coredemo.Load(t.TempDir()); err != nil {
			t.Error(err)
		}
	})
	got, ok, err := demoBootDatabase(dir)
	if err != nil || !ok || got.Driver != db.DriverSQLite || got.Path != coredemo.DatabasePath(dir) {
		t.Fatalf("marker: got (%+v, %v, %v), want demo.db", got, ok, err)
	}
}

// TestPluginRouteAuthClassesMatchTheRouter fails when the loader's auth class strings drift
// from the ones the router switches on; an unknown class is served as protected.
func TestPluginRouteAuthClassesMatchTheRouter(t *testing.T) {
	for _, c := range [][2]string{
		{pluginruntime.AuthPublic, router.PluginAuthPublic},
		{pluginruntime.AuthAuth, router.PluginAuthAuth},
		{pluginruntime.AuthProtected, router.PluginAuthProtected},
	} {
		if c[0] != c[1] {
			t.Errorf("pluginruntime auth class %q != router %q", c[0], c[1])
		}
	}
}
