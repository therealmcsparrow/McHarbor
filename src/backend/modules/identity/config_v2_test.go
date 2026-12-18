// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package identity

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/core/plugin/types"
)

func loadIdentityRing(t *testing.T, enc *encryption.Service) {
	t.Helper()
	var keys []encryption.WrappedKey
	for _, kind := range []encryption.KeyKind{encryption.KindData, encryption.KindHMAC} {
		kid, wrapped, _, err := enc.WrapNewKey(kind)
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, encryption.WrappedKey{Kid: kid, Kind: kind, Wrapped: wrapped, State: encryption.StateActive})
	}
	if err := enc.LoadRing(keys); err != nil {
		t.Fatal(err)
	}
}

func secretConfigService(t *testing.T) *Service {
	t.Helper()
	svc, _ := openIdentityTestDB(t)
	svc.lookupAdapter = func(string) (plugin.IdentityAdapterClient, plugin.IdentityAdapterSpec, bool) {
		return nil, plugin.IdentityAdapterSpec{
			ProviderType: "ldap",
			ConfigSchema: []types.ConfigFieldDecl{{Key: "bind_password", Type: "secret"}, {Key: "host", Type: "string"}},
		}, true
	}
	return svc
}

func storedMap(t *testing.T, svc *Service, cfg map[string]string) map[string]string {
	t.Helper()
	encoded, err := svc.encodeConfig("ldap", cfg)
	if err != nil {
		t.Fatal(err)
	}
	return decodeConfig(sql.NullString{String: encoded, Valid: true})
}

// TestIdentityConfigV2Values: a ring-sealed bind password is recognised as ciphertext (redacted,
// never re-encrypted, decrypted for the plugin), stored without the v1 wrapper so a sweep sees its
// kid, and a v1 value written before the ring still reads.
func TestIdentityConfigV2Values(t *testing.T) {
	svc := secretConfigService(t)
	legacy := storedMap(t, svc, map[string]string{"bind_password": "old-pass", "host": "h"})
	if !strings.HasPrefix(legacy["bind_password"], encPrefix) {
		t.Fatalf("v1 value lost its wrapper: %q", legacy["bind_password"])
	}

	loadIdentityRing(t, svc.encryption)
	stored := storedMap(t, svc, map[string]string{"bind_password": "new-pass", "host": "h"})
	got := stored["bind_password"]
	if kid, format := encryption.KidOf(got); kid == "" || format != "v2" {
		t.Fatalf("stored value %q: KidOf = %q, %q; want a bare v2 value", got, kid, format)
	}

	carried := storedMap(t, svc, stored)
	if carried["bind_password"] != got {
		t.Fatalf("a carried v2 value was re-encrypted: %q -> %q", got, carried["bind_password"])
	}
	if _, shown := redactConfigValues(stored)["bind_password"]; shown {
		t.Fatal("a v2 value reached the API view")
	}
	plain, err := svc.decryptConfigValues(stored)
	if err != nil || plain["bind_password"] != "new-pass" {
		t.Fatalf("decrypt v2 = %v, %v", plain, err)
	}
	old, err := svc.decryptConfigValues(legacy)
	if err != nil || old["bind_password"] != "old-pass" {
		t.Fatalf("decrypt legacy v1 after the ring loaded = %v, %v", old, err)
	}
}
