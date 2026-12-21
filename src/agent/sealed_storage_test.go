// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestEmbeddedSetupScriptMatchesTheRepoCopy keeps the agent's embedded script byte-equal (bar line
// endings) to scripts/sealed-storage/setup-tpm.sh, so the agent and the manual path run one script.
func TestEmbeddedSetupScriptMatchesTheRepoCopy(t *testing.T) {
	repo, err := os.ReadFile(filepath.Join("..", "..", "scripts", "sealed-storage", "setup-tpm.sh"))
	if err != nil {
		t.Skipf("the repo script is not in this checkout: %v", err)
	}
	lf := func(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }
	if !bytes.Equal(lf(repo), lf(sealedSetupScript)) {
		t.Fatal("src/agent/sealed_storage_setup.sh differs from scripts/sealed-storage/setup-tpm.sh; copy the script over")
	}
	if len(sealedSetupScript) == 0 {
		t.Fatal("the embedded setup script is empty")
	}
}

func TestValidSealedRoot(t *testing.T) {
	cases := map[string]bool{
		"/var/lib/mcharbor-sealed":              true,
		"/var/lib/mcharbor/sealed_1.d":          true,
		"/var/lib/":                             false,
		"/var/lib":                              false,
		"/var/lib/../etc":                       false,
		"/var/lib/a/../b":                       false,
		"/var/lib/a/":                           false,
		"var/lib/a":                             false,
		"/etc/mcharbor":                         false,
		"/var/lib/a b":                          false,
		"/var/lib/-rf":                          false,
		"/var/lib/a;rm":                         false,
		"/var/library/x":                        false,
		"":                                      false,
		"/var/lib/" + string(make([]byte, 300)): false,
	}
	for root, want := range cases {
		if got := validSealedRoot(root) == nil; got != want {
			t.Errorf("validSealedRoot(%q) ok=%v, want %v", root, got, want)
		}
	}
}

func TestValidSealedSize(t *testing.T) {
	cases := map[int64]bool{
		0:                 false,
		-1:                false,
		sealedSizeMin - 1: false,
		sealedSizeMin:     true,
		1 << 30:           true,
		sealedSizeMax:     true,
		sealedSizeMax + 1: false,
	}
	for size, want := range cases {
		if got := validSealedSize(size) == nil; got != want {
			t.Errorf("validSealedSize(%d) ok=%v, want %v", size, got, want)
		}
	}
}
