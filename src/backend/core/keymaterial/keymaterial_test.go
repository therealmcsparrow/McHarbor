// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package keymaterial

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func keyBytes() []byte {
	k := make([]byte, KeyLength)
	for i := range k {
		k[i] = byte(i + 1)
	}
	return k
}

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestParseAcceptsTheThreeEncodings is the one parsing rule the master key and the backup key share.
func TestParseAcceptsTheThreeEncodings(t *testing.T) {
	want := keyBytes()
	for name, in := range map[string]string{
		"base64": base64.StdEncoding.EncodeToString(want) + "\n",
		"hex":    "  " + hex.EncodeToString(want) + "  ",
		"raw":    string(want),
	} {
		got, err := Parse([]byte(in))
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s: Parse = %x, %v; want %x", name, got, err, want)
		}
	}
	if _, err := Parse([]byte("too short")); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("a short value must be ErrInvalidKey, got %v", err)
	}
}

// TestSameKeyComparesBytesNotText lets one key given base64 in one place and hex in another
// agree, while two different keys never do.
func TestSameKeyComparesBytesNotText(t *testing.T) {
	k := keyBytes()
	if !SameKey(base64.StdEncoding.EncodeToString(k), hex.EncodeToString(k)) {
		t.Error("the same key in two encodings must be the same key")
	}
	other := keyBytes()
	other[0] ^= 0xff
	if SameKey(base64.StdEncoding.EncodeToString(k), base64.StdEncoding.EncodeToString(other)) {
		t.Error("two different keys must not compare equal")
	}
}

func masterSpec(defaultFile, masterFile, legacyFile, env string) Spec {
	return Spec{
		Name: "ENCRYPTION_KEY", Value: env, DefaultFile: defaultFile,
		Files: []FileSource{{Var: "MCHARBOR_MASTER_KEY_FILE", Path: masterFile}, {Var: "ENCRYPTION_KEY_FILE", Path: legacyFile}},
		Equal: SameKey,
	}
}

// TestResolveOrder is the CEO's 2026-12-20 order: the Docker secret, MCHARBOR_MASTER_KEY_FILE,
// ENCRYPTION_KEY_FILE, then ENCRYPTION_KEY; each source wins only when everything above it is unset.
func TestResolveOrder(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(keyBytes())
	missing := filepath.Join(t.TempDir(), "absent")
	secret := writeFile(t, "mcharbor_master_key", key)
	master := writeFile(t, "master", key)
	cases := []struct {
		name                      string
		def, masterF, legacyF, ev string
		want                      Origin
	}{
		{"secret file first", secret, master, "", key, Origin{Kind: KindSecretFile, Path: secret}},
		{"master key file next", missing, master, "", key, Origin{Kind: KindFile, Var: "MCHARBOR_MASTER_KEY_FILE", Path: filepath.Clean(master)}},
		{"legacy file next", missing, "", master, "", Origin{Kind: KindFile, Var: "ENCRYPTION_KEY_FILE", Path: filepath.Clean(master)}},
		{"variable last", missing, "", "", key, Origin{Kind: KindEnv, Var: "ENCRYPTION_KEY"}},
		{"nothing set", missing, "", "", "", Origin{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := Resolve(masterSpec(tc.def, tc.masterF, tc.legacyF, tc.ev))
			if err != nil {
				t.Fatal(err)
			}
			if res.Origin != tc.want {
				t.Fatalf("origin = %+v, want %+v", res.Origin, tc.want)
			}
		})
	}
}

// TestResolveReportsTheVariableAsDeprecated covers the deprecation warning: a key given through
// ENCRYPTION_KEY warns whether it won or a secret file shadowed it, and a file-only key never does.
func TestResolveReportsTheVariableAsDeprecated(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(keyBytes())
	secret := writeFile(t, "mcharbor_master_key", hex.EncodeToString(keyBytes()))
	missing := filepath.Join(t.TempDir(), "absent")

	for name, spec := range map[string]Spec{
		"variable wins":    masterSpec(missing, "", "", key),
		"variable shadows": masterSpec(secret, "", "", key),
	} {
		res, err := Resolve(spec)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		d, ok := res.Deprecation(spec)
		if !ok || d.Var != "ENCRYPTION_KEY" || d.Use != spec.DefaultFile {
			t.Errorf("%s: deprecation = %+v, %v; want ENCRYPTION_KEY -> %s", name, d, ok, spec.DefaultFile)
		}
	}
	spec := masterSpec(secret, "", "", "")
	res, err := Resolve(spec)
	if err != nil {
		t.Fatal(err)
	}
	if d, ok := res.Deprecation(spec); ok {
		t.Errorf("a key from a secret file must not warn, got %+v", d)
	}
}

// TestResolveRefusals keeps a node from starting on an ambiguous or broken source.
func TestResolveRefusals(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(keyBytes())
	other := keyBytes()
	other[5] ^= 0x55
	otherKey := base64.StdEncoding.EncodeToString(other)
	missing := filepath.Join(t.TempDir(), "absent")
	cases := map[string]struct {
		spec Spec
		want error
	}{
		"secret file disagrees with variable": {masterSpec(writeFile(t, "a", key), "", "", otherKey), ErrSourceConflict},
		"two files disagree":                  {masterSpec(missing, writeFile(t, "b", key), writeFile(t, "c", otherKey), ""), ErrSourceConflict},
		"variable and its _FILE":              {masterSpec(missing, "", writeFile(t, "d", key), key), ErrSourceConflict},
		"empty secret file":                   {masterSpec(writeFile(t, "e", " \n"), "", "", ""), ErrEmptyFile},
		"empty _FILE":                         {masterSpec(missing, writeFile(t, "f", ""), "", ""), ErrEmptyFile},
		"missing _FILE":                       {masterSpec(missing, missing, "", ""), os.ErrNotExist},
	}
	for name, tc := range cases {
		_, err := Resolve(tc.spec)
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
		if err != nil && strings.Contains(err.Error(), key) {
			t.Errorf("%s: the error carries the key: %v", name, err)
		}
	}
}

// TestResolveSkipsOnlyAMissingDefaultFile: no mount is the normal case, but a mounted file that
// cannot be read was put there on purpose and must stop the start.
func TestResolveSkipsOnlyAMissingDefaultFile(t *testing.T) {
	orig := readFile
	t.Cleanup(func() { readFile = orig })
	readFile = func(string) ([]byte, error) { return nil, os.ErrPermission }
	if _, err := Resolve(masterSpec("/run/secrets/mcharbor_master_key", "", "", "")); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("an unreadable secret file must stop the start, got %v", err)
	}
}
