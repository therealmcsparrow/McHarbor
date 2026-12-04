// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// TestBackupOwnerCheckAsksTheFullAuthorizerUnattended: a scheduled run of a scoped plan
// re-checks its owner through the whole authorizer, marked Unattended, so a deny policy binds
// it and one reading request.* fails closed rather than being skipped by a role-only lookup.
func TestBackupOwnerCheckAsksTheFullAuthorizerUnattended(t *testing.T) {
	var seen []rbac.AuthzRequest
	can := backupOwnerCheckFor(func(_ context.Context, req rbac.AuthzRequest) (bool, error) {
		seen = append(seen, req)
		return true, nil
	})
	if ok, err := can(context.Background(), "u-owner", "env-1", "backups.manage"); !ok || err != nil {
		t.Fatalf("can = %v, %v", ok, err)
	}
	if len(seen) != 1 {
		t.Fatalf("asked %d times, want 1", len(seen))
	}
	got := seen[0]
	if !got.Unattended || got.Request != nil || got.UserID != "u-owner" || got.EnvironmentID != "env-1" || got.Permission != "backups.manage" {
		t.Fatalf("asked %+v, want an unattended request-less question as the owner", got)
	}
	if ok, err := backupOwnerCheckFor(nil)(context.Background(), "u-owner", "env-1", "backups.manage"); ok || err != nil {
		t.Fatal("no authorizer must hold nothing")
	}
	if ok, err := can(context.Background(), "", "env-1", "backups.manage"); ok || err != nil {
		t.Fatal("an empty owner must hold nothing")
	}
}
