// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package storage_locations

import "testing"

// TestStorageLocationsBuildConfigCarriesDomainAndPort pins that the typed columns a plugin form
// fills reach the adapter: Samba domain accounts need the domain, FTP and SFTP the port.
func TestStorageLocationsBuildConfigCarriesDomainAndPort(t *testing.T) {
	f := newLinkFixture(t)
	loc, _, err := f.svc.Create(f.ctx, "user1", CreateStorageLocationInput{
		Name: "nas", LocationType: "samba", Domain: "CORP", Port: 2222,
		Config: map[string]string{"server": "nas.local", "auth_method": "domain"},
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := (&HostBridge{service: f.svc}).buildConfig(f.ctx, loc)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"domain": "CORP", "port": "2222", "server": "nas.local", "auth_method": "domain",
	} {
		if cfg[key] != want {
			t.Errorf("cfg[%q] = %q, want %q", key, cfg[key], want)
		}
	}
}
