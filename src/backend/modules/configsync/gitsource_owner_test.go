// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"context"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// TestOwnerAuthorizerAsksAsAnUnattendedCaller guards the unattended apply's RBAC question:
// it is marked Unattended and carries no request, so a policy reading request.* fails
// closed for the owner instead of silently not matching (rbac.AuthzRequest.Unattended).
func TestOwnerAuthorizerAsksAsAnUnattendedCaller(t *testing.T) {
	var seen []rbac.AuthzRequest
	can := ownerAuthorizerFor(func(_ context.Context, req rbac.AuthzRequest) (bool, error) {
		seen = append(seen, req)
		return true, nil
	})("u-owner")
	if ok, err := can(context.Background(), "env-1", rbac.PermConfigSyncManage); !ok || err != nil {
		t.Fatalf("can = %v, %v", ok, err)
	}
	if len(seen) != 1 {
		t.Fatalf("asked %d times, want 1", len(seen))
	}
	got := seen[0]
	if !got.Unattended || got.Request != nil || got.UserID != "u-owner" || got.EnvironmentID != "env-1" || got.Permission != rbac.PermConfigSyncManage {
		t.Fatalf("request = %+v, want an unattended request-less ask as the owner", got)
	}
	if ok, err := ownerAuthorizerFor(nil)("")(context.Background(), "", rbac.PermConfigSyncManage); ok || err != nil {
		t.Fatal("an empty owner must hold nothing")
	}
}
