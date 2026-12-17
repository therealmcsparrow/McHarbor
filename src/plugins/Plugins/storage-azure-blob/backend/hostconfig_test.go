// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"io"
	"strings"
	"testing"
)

// hostLocation mirrors the fields of the host's storage location row that its
// config builders read.
type hostLocation struct {
	locationType, name, basePath, host                    string
	endpoint                                              string // the typed endpoint column
	clientID, clientSecret, refreshToken, token, tenantID string
	driveID, shareName                                    string
	config                                                map[string]string
}

// hostUploadConfig reproduces buildLocationConfigForUpload in
// modules/container_backups/storage_plugin_dispatch.go: the plugin's own config
// map first, then location_type, name and a fixed list of typed columns. The
// typed endpoint column is NOT among them, which is why a backup upload never
// saw an endpoint stored there.
func hostUploadConfig(loc hostLocation) map[string]string {
	cfg := make(map[string]string, len(loc.config)+10)
	for k, v := range loc.config {
		if v != "" {
			cfg[k] = v
		}
	}
	cfg["location_type"] = loc.locationType
	cfg["name"] = loc.name
	set := func(k, v string) {
		if v != "" {
			cfg[k] = v
		}
	}
	set("base_path", loc.basePath)
	set("host", loc.host)
	set("client_id", loc.clientID)
	set("client_secret", loc.clientSecret)
	set("refresh_token", loc.refreshToken)
	set("token", loc.token)
	set("tenant_id", loc.tenantID)
	set("drive_id", loc.driveID)
	set("share_name", loc.shareName)
	return cfg
}

// hostTestConfig reproduces the config builder behind the host's Test button
// (modules/storage_locations/plugin_test_dispatch.go), which does copy the typed
// endpoint column.
func hostTestConfig(loc hostLocation) map[string]string {
	cfg := hostUploadConfig(loc)
	if loc.endpoint != "" {
		cfg["endpoint"] = loc.endpoint
	}
	return cfg
}

func TestEndpointOverrideReachesUploadDownloadDelete(t *testing.T) {
	f, base := fixture(t, nil)
	srvURL := base[cfgEndpoint]
	// What the form stores: the plugin-only key lives in the config map, and nothing
	// is stored in the typed endpoint column.
	loc := hostLocation{locationType: azureLocationType, name: "azure", config: map[string]string{
		cfgAccountName: "myaccount", cfgContainer: "backups", cfgAuthMethod: authAccountKey,
		cfgAccountKey: testKey, cfgEndpoint: srvURL,
	}}
	cfg := hostUploadConfig(loc)
	c, ctx := testClient(), ctxT(t)

	if err := c.Upload(ctx, cfg, "run/a.tar", strings.NewReader("data")); err != nil {
		t.Fatalf("upload with the override: %v", err)
	}
	if string(f.blobs["run/a.tar"]) != "data" {
		t.Fatalf("upload did not reach the override endpoint: %v", f.blobs)
	}
	rc, err := c.Download(ctx, cfg, "run/a.tar")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(b) != "data" {
		t.Fatalf("download = %q", b)
	}
	if err := c.Delete(ctx, cfg, "run/a.tar"); err != nil {
		t.Fatal(err)
	}
	if len(f.blobs) != 0 {
		t.Fatalf("delete did not reach the override endpoint: %v", f.blobs)
	}
}

func TestTypedEndpointColumnIsNotTheOverride(t *testing.T) {
	// A destination whose override was saved in the host's typed endpoint column
	// would pass Test (that builder copies it) but upload to the public endpoint.
	// The plugin therefore ignores the typed `endpoint` key entirely, so the two
	// paths can never disagree.
	f, base := fixture(t, nil)
	loc := hostLocation{locationType: azureLocationType, endpoint: base[cfgEndpoint], config: map[string]string{
		cfgAccountName: "myaccount", cfgContainer: "backups", cfgAuthMethod: authAccountKey, cfgAccountKey: testKey,
	}}
	if _, ok := hostUploadConfig(loc)["endpoint"]; ok {
		t.Fatal("the upload builder is expected to drop the typed endpoint column")
	}
	if got := hostTestConfig(loc)["endpoint"]; got == "" {
		t.Fatal("the test builder is expected to pass the typed endpoint column")
	}
	cfg := hostTestConfig(loc)
	c, err := parseConfig(cfg, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if c.endpoint.Host != "myaccount.blob.core.windows.net" {
		t.Fatalf("typed endpoint was honoured: %s", c.endpoint.Host)
	}
	if len(f.reqs) != 0 {
		t.Fatalf("unexpected requests: %v", f.reqs)
	}
}
