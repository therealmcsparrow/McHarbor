// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// genFile is a var so the stale-file self-test can point it at a temp copy.
var genFile = filepath.Join("..", "..", "..", "frontend", "core", "auth", "permissionKeys.gen.ts")

// TestGeneratedPermissionKeysAreFresh fails when a key was added, moved or removed in the
// backend and the frontend PERM was not regenerated, so a gate would name a key that is gone.
func TestGeneratedPermissionKeysAreFresh(t *testing.T) {
	if err := checkFresh(genFile); err != nil {
		t.Fatal(err)
	}
}

// TestFreshnessCheckCanFail proves the check above is not vacuous: a copy missing one line fails.
func TestFreshnessCheckCanFail(t *testing.T) {
	raw, err := os.ReadFile(genFile)
	if err != nil {
		t.Fatal(err)
	}
	stale := strings.Replace(strings.ReplaceAll(string(raw), "\r\n", "\n"), "  WEBHOOKS_VIEW: 'webhooks.view',\n", "", 1)
	if stale == string(raw) {
		t.Fatal("the generated file has no WEBHOOKS_VIEW line to drop")
	}
	path := filepath.Join(t.TempDir(), "stale.gen.ts")
	if err := os.WriteFile(path, []byte(stale), 0o600); err != nil {
		t.Fatal(err)
	}
	if checkFresh(path) == nil {
		t.Fatal("a generated file missing a key was reported fresh")
	}
}

// TestModuleKeysReachTheCatalog proves the blank import of internal/modules links module keys.
func TestModuleKeysReachTheCatalog(t *testing.T) {
	entries, err := catalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Key == "webhooks.view" {
			if e.Module != "webhooks" {
				t.Fatalf("webhooks.view is owned by %q, want the webhooks module", e.Module)
			}
			return
		}
	}
	t.Fatal("webhooks.view is missing: internal/modules no longer links the webhooks module")
}

func checkFresh(path string) error {
	entries, err := catalog()
	if err != nil {
		return err
	}
	got, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if strings.ReplaceAll(string(got), "\r\n", "\n") != string(renderTS(entries)) {
		return errStale
	}
	return nil
}

type staleError struct{}

func (staleError) Error() string {
	return "src/frontend/core/auth/permissionKeys.gen.ts is stale; run: node scripts/rbac/gen-permission-keys.mjs"
}

var errStale = staleError{}
