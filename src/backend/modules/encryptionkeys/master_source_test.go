// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/keymaterial"
)

// TestMasterSourceOfFollowsTheResolvedOrigin: the status page reads "file" for the Docker secret
// and both _FILE variables, "env" for ENCRYPTION_KEY, and the data directory otherwise.
func TestMasterSourceOfFollowsTheResolvedOrigin(t *testing.T) {
	cases := map[string]struct {
		cfg  *config.Config
		want string
	}{
		"nil config":    {nil, MasterSourceDataDir},
		"secret file":   {&config.Config{EncryptionKey: "k", EncryptionKeyOrigin: keymaterial.Origin{Kind: keymaterial.KindSecretFile, Path: "/run/secrets/mcharbor_master_key"}}, MasterSourceFile},
		"master file":   {&config.Config{EncryptionKey: "k", EncryptionKeyOrigin: keymaterial.Origin{Kind: keymaterial.KindFile, Var: "MCHARBOR_MASTER_KEY_FILE"}}, MasterSourceFile},
		"variable":      {&config.Config{EncryptionKey: "k", EncryptionKeyOrigin: keymaterial.Origin{Kind: keymaterial.KindEnv, Var: "ENCRYPTION_KEY"}}, MasterSourceEnv},
		"legacy fields": {&config.Config{EncryptionKey: "k", EncryptionKeyFile: "/run/secrets/x"}, MasterSourceFile},
		"generated key": {&config.Config{}, MasterSourceDataDir},
	}
	for name, tc := range cases {
		if got := MasterSourceOf(tc.cfg); got != tc.want {
			t.Errorf("%s: MasterSourceOf = %q, want %q", name, got, tc.want)
		}
	}
}
