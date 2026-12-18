// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"testing"
)

func snapshotConfigFromMap(driver string, cfg map[string]string) SnapshotConfig {
	return SnapshotConfig{Driver: driver, Config: cfg}
}

// TestPastedCiphertextNeverReachesTheDriverDecrypted: the driver map decrypts every sealed value, so a
// sealed-looking value submitted in a plain field (or a new one in a secret field) is sealed as the
// literal text; the driver gets back exactly what was typed, never what another value seals. A stored
// secret carried forward unchanged keeps its ciphertext.
func TestPastedCiphertextNeverReachesTheDriverDecrypted(t *testing.T) {
	svc, _, enc, _ := newSnapshotSecretFixture(t)
	foreign, err := enc.Encrypt("another-rows-password")
	if err != nil {
		t.Fatal(err)
	}
	storedKey, err := enc.Encrypt("nas-api-key")
	if err != nil {
		t.Fatal(err)
	}
	out, err := svc.sealSnapshotConfig("nas",
		map[string]string{"host": foreign, "api_key": storedKey},
		map[string]string{"api_key": storedKey})
	if err != nil {
		t.Fatal(err)
	}
	if out["api_key"] != storedKey {
		t.Fatalf("a carried secret was re-sealed: %q", out["api_key"])
	}
	cfg := snapshotConfigFromMap("nas", out)
	driver, err := svc.driverConfigMap(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if driver["host"] != foreign {
		t.Fatalf("host reached the driver as %q; want the pasted text itself", driver["host"])
	}
	if driver["api_key"] != "nas-api-key" {
		t.Fatalf("api_key = %q", driver["api_key"])
	}

	again, err := svc.sealSnapshotConfig("nas", map[string]string{"api_key": foreign}, map[string]string{"api_key": storedKey})
	if err != nil {
		t.Fatal(err)
	}
	driver, err = svc.driverConfigMap(snapshotConfigFromMap("nas", again))
	if err != nil {
		t.Fatal(err)
	}
	if driver["api_key"] != foreign {
		t.Fatalf("a pasted secret reached the driver as %q; want the pasted text itself", driver["api_key"])
	}
}
