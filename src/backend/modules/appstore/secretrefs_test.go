// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package appstore

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// TestInstallFailureNamesARefusedReference: the stacks create refuses a catalog default or typed
// value naming a vault secret the installer may not use, and the install's last line names both.
func TestInstallFailureNamesARefusedReference(t *testing.T) {
	err := fmt.Errorf("creating stack: %w", &secrets.ReferenceDeniedError{Field: "ADMIN_PASSWORD", Name: "TEAM_DB"})
	got := installFailureMessage(context.Background(), err)
	if !strings.Contains(got, "ADMIN_PASSWORD") || !strings.Contains(got, "TEAM_DB") || !strings.Contains(got, "secrets.use") {
		t.Fatalf("message = %q, want the variable, the secret and the permission", got)
	}
}

// TestCatalogDefaultReachesTheStackCreate pins that a catalog default carrying a reference is in
// the map the stacks create checks, so the installer's secrets.use is asked for it too.
func TestCatalogDefaultReachesTheStackCreate(t *testing.T) {
	app := AppTemplate{EnvVars: []EnvVarDef{{Key: "ADMIN_PASSWORD", Default: "${secret:TEAM_DB}"}}}
	_, _, env := mergeOverrides(app, InstallRequest{})
	if env["ADMIN_PASSWORD"] != "${secret:TEAM_DB}" {
		t.Fatalf("merged env = %v", env)
	}
}
