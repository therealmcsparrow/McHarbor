// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

func referenceSecret(t *testing.T, database *sql.DB, secretID, refID string) {
	t.Helper()
	if _, err := database.Exec(`INSERT INTO secret_references (id, secret_id, resource_type, resource_id, resource_name, environment_id, field, ref_key)
		VALUES (?, ?, 'stack', 'stk1', 'shop', 'envAAA', 'DB_PASSWORD', ?)`, refID, secretID, "k-"+refID); err != nil {
		t.Fatal(err)
	}
}

func moveFixture(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	all := []rbac.Permission{rbac.PermSecretsView, permSecretsUse, rbac.PermSecretsManage, rbac.PermSecretsManageGlobal}
	return envFixture(t, envAuthz{perms: map[string]map[string][]rbac.Permission{
		"admin":  {"": all, "envAAA": all},
		"viewer": {"": {rbac.PermSecretsView}, "envAAA": {rbac.PermSecretsView}},
	}})
}

// TestMovingAUsedSecretFlagsItForReview: a secret moved while something references it keeps
// resolving but is flagged, by edit, bulk and folder rename alike; an unused one is not flagged,
// moving back clears the flag, and only someone who may manage it marks it reviewed.
func TestMovingAUsedSecretFlagsItForReview(t *testing.T) {
	svc, database := moveFixture(t)
	ctx := context.Background()
	placeSecret(t, database, "used", "DB_PASSWORD", "envAAA", "ops")
	placeSecret(t, database, "idle", "SPARE", "envAAA", "ops")
	referenceSecret(t, database, "used", "r1")

	dst := "prod"
	for _, id := range []string{"used", "idle"} {
		if _, err := svc.Patch(ctx, "admin", "envAAA", id, PatchRequest{Group: &dst}); err != nil {
			t.Fatal(err)
		}
	}
	review, err := svc.MoveReviewOf(ctx, "used")
	if err != nil || review == nil || review.FromFolder != "ops" || review.ToFolder != "prod" || review.ReferenceCount != 1 || review.MovedBy != "admin" {
		t.Fatalf("move review of the used secret = %+v %v, want ops -> prod by admin with 1 reference", review, err)
	}
	if idle, err := svc.MoveReviewOf(ctx, "idle"); err != nil || idle != nil {
		t.Fatalf("an unreferenced secret was flagged: %+v %v", idle, err)
	}
	sec, err := svc.ByID(ctx, "used")
	if err != nil {
		t.Fatal(err)
	}
	if withLC, err := svc.WithLifecycle(ctx, sec); err != nil || !withLC.MoveReview {
		t.Fatalf("detail does not carry the flag: %+v %v", withLC, err)
	}

	if _, err := svc.MarkMoveReviewed(ctx, "viewer", sec, review.MovedAt); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("a viewer marked the move reviewed: %v", err)
	}
	if _, err := svc.MarkMoveReviewed(ctx, "admin", sec, "2000-01-01T00:00:00Z"); !errors.Is(err, ErrMoveReviewStale) {
		t.Fatalf("marking a move other than the current one = %v, want ErrMoveReviewStale", err)
	}
	if cleared, err := svc.MarkMoveReviewed(ctx, "admin", sec, review.MovedAt); err != nil || cleared.FromFolder != "ops" {
		t.Fatalf("mark reviewed = %+v %v", cleared, err)
	}
	if _, err := svc.MarkMoveReviewed(ctx, "admin", sec, ""); !errors.Is(err, ErrNoMoveReview) {
		t.Fatalf("second mark reviewed = %v, want ErrNoMoveReview", err)
	}

	stage := "stage"
	if out, err := svc.Bulk(ctx, "admin", BulkRequest{IDs: []string{"used"}, Folder: &stage}); err != nil || len(out.Updated) != 1 {
		t.Fatalf("bulk move = %+v %v", out, err)
	}
	if r := reviewOf(t, svc, "used"); r == nil || r.FromFolder != "prod" || r.ToFolder != "stage" {
		t.Fatalf("bulk move flag = %+v, want prod -> stage", r)
	}
	if _, err := svc.RenameFolder(ctx, "admin", "envAAA", "stage", "staging"); err != nil {
		t.Fatal(err)
	}
	if r := reviewOf(t, svc, "used"); r == nil || r.FromFolder != "prod" || r.ToFolder != "staging" {
		t.Fatalf("rename keeps the first origin = %+v, want prod -> staging", r)
	}
	if _, err := svc.Patch(ctx, "admin", "envAAA", "used", PatchRequest{Group: &dst}); err != nil {
		t.Fatal(err)
	}
	if r := reviewOf(t, svc, "used"); r != nil {
		t.Fatalf("moving back to the origin kept the flag: %+v", r)
	}
}

func reviewOf(t *testing.T, svc *Service, id string) *MoveReview {
	t.Helper()
	r, err := svc.MoveReviewOf(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
