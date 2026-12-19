// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// TestRotationDueProperty: due exactly when now is at or past rotated_at plus the interval.
func TestRotationDueProperty(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for range 5000 {
		rotated := base.Add(time.Duration(r.Int64N(int64(400 * 24 * time.Hour))))
		days := r.IntN(maxRotateEveryDays) + 1
		now := rotated.Add(time.Duration(r.Int64N(int64(4000*24*time.Hour))) - 50*24*time.Hour)
		want := !now.Before(rotated.AddDate(0, 0, days))
		if got := RotationDue(rotated, days, now); got != want {
			t.Fatalf("rotated=%s days=%d now=%s: got %v want %v", rotated, days, now, got, want)
		}
	}
	if RotationDue(base, 0, base.AddDate(10, 0, 0)) {
		t.Error("no interval must never be due")
	}
	if !RotationDue(base, 30, base.AddDate(0, 0, 30)) {
		t.Error("due on the exact day")
	}
}

func TestTagsAndExpiryValidation(t *testing.T) {
	tags, err := NormalizeTags([]string{" Prod ", "db", "prod", ""})
	if err != nil || !slices.Equal(tags, []string{"db", "prod"}) {
		t.Fatalf("normalize: %v %v", tags, err)
	}
	for _, bad := range [][]string{{"has space"}, {"-lead"}, {"x%"}, {"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k"}} {
		if _, err := NormalizeTags(bad); !errors.Is(err, ErrTagInvalid) {
			t.Errorf("%v accepted", bad)
		}
	}
	got, err := ParseExpiry("2027-03-31")
	if err != nil || *got != "2027-03-31T23:59:59Z" {
		t.Fatalf("date expiry: %v %v", got, err)
	}
	if got, err := ParseExpiry(""); err != nil || got != nil {
		t.Fatalf("empty clears: %v %v", got, err)
	}
	if _, err := ParseExpiry("31/03/2027"); !errors.Is(err, ErrExpiryInvalid) {
		t.Fatalf("bad date accepted: %v", err)
	}
	for _, d := range []int{-1, 3651} {
		if err := ValidateRotateEvery(d); !errors.Is(err, ErrRotationInvalid) {
			t.Errorf("%d accepted", d)
		}
	}
}

// TestSearchMatrix: the vault search reaches every metadata column and the used-by name, never the
// value, and a LIKE wildcard in the query is a literal.
func TestSearchMatrix(t *testing.T) {
	svc, database := folderFixture(t, roleAuthz{perms: map[string][]rbac.Permission{"admin": everything}})
	ctx := context.Background()
	desc := insertSecret(t, svc, database, "BY_DESC", "")
	if _, err := database.Exec("UPDATE secrets SET description = 'Billing gateway key' WHERE id = ?", desc.ID); err != nil {
		t.Fatal(err)
	}
	folder := insertSecret(t, svc, database, "BY_FOLDER", "open/payments")
	tagged := insertSecret(t, svc, database, "BY_TAG", "")
	tags := []string{"pci"}
	if _, err := svc.Patch(ctx, "admin", "", tagged.ID, PatchRequest{Tags: &tags}); err != nil {
		t.Fatal(err)
	}
	used := insertSecret(t, svc, database, "BY_USE", "")
	name := "checkout-api"
	if err := svc.TouchReference(ctx, SecretReference{SecretID: used.ID, ResourceType: "stack", ResourceID: "s1", ResourceName: &name}); err != nil {
		t.Fatal(err)
	}
	envSec, _, err := svc.Create(ctx, "admin", "envAAA", CreateRequest{Name: "BY_ENV", Scope: ScopeEnvironment, EnvironmentID: strPtr("envAAA"), Value: "x"})
	if err != nil {
		t.Fatal(err)
	}
	percent := insertSecret(t, svc, database, "PCT_LITERAL", "")
	if _, err := database.Exec("UPDATE secrets SET description = '100% done' WHERE id = ?", percent.ID); err != nil {
		t.Fatal(err)
	}

	cases := map[string][]string{
		"billing":      {desc.ID},
		"PAYMENTS":     {folder.ID},
		"pci":          {tagged.ID},
		"checkout":     {used.ID},
		"test env":     {envSec.ID},
		"100%":         {percent.ID},
		"value-BY_TAG": nil, // the stored value is never searched
		"_":            {desc.ID, folder.ID, tagged.ID, used.ID, envSec.ID, percent.ID},
		"B__DESC":      nil, // '_' is a literal; as LIKE's any-character it would match BY_DESC
	}
	for q, want := range cases {
		got, _, err := svc.List(ctx, ListFilter{Query: q, ViewerID: "admin"}, 1, 100)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, s := range got {
			ids = append(ids, s.ID)
		}
		slices.Sort(ids)
		w := slices.Clone(want)
		slices.Sort(w)
		if !slices.Equal(ids, w) {
			t.Errorf("search %q = %v, want %v", q, ids, w)
		}
	}
}

// TestDueFiltersAndRotation: an interval makes a secret due once it has aged past it, rotating
// clears that, and the expiry filters split expiring from expired.
func TestDueFiltersAndRotation(t *testing.T) {
	svc, database := folderFixture(t, roleAuthz{perms: map[string][]rbac.Permission{"admin": everything}})
	ctx := context.Background()
	old := insertSecret(t, svc, database, "OLD_ONE", "")
	days := 30
	if _, err := svc.Patch(ctx, "admin", "", old.ID, PatchRequest{RotateEveryDays: &days}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec("UPDATE secrets SET created_at = ? WHERE id = ?", time.Now().AddDate(0, 0, -40).UTC().Format(time.RFC3339), old.ID); err != nil {
		t.Fatal(err)
	}
	soon := insertSecret(t, svc, database, "SOON_ONE", "")
	soonDate := time.Now().AddDate(0, 0, 5).UTC().Format("2006-01-02")
	if _, err := svc.Patch(ctx, "admin", "", soon.ID, PatchRequest{ExpiresAt: &soonDate}); err != nil {
		t.Fatal(err)
	}
	gone := insertSecret(t, svc, database, "GONE_ONE", "")
	goneDate := time.Now().AddDate(0, 0, -2).UTC().Format("2006-01-02")
	if _, err := svc.Patch(ctx, "admin", "", gone.ID, PatchRequest{ExpiresAt: &goneDate}); err != nil {
		t.Fatal(err)
	}

	only := func(due string) []string {
		t.Helper()
		got, _, err := svc.List(ctx, ListFilter{Due: due, ViewerID: "admin", Lifecycle: true}, 1, 100)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, s := range got {
			names = append(names, s.Name)
		}
		return names
	}
	if got := only(DueRotation); !slices.Equal(got, []string{"OLD_ONE"}) {
		t.Errorf("rotation due = %v", got)
	}
	if got := only(DueExpiring); !slices.Equal(got, []string{"SOON_ONE"}) {
		t.Errorf("expiring = %v", got)
	}
	if got := only(DueExpired); !slices.Equal(got, []string{"GONE_ONE"}) {
		t.Errorf("expired = %v", got)
	}

	if _, _, err := svc.Rotate(ctx, "admin", "", old.ID, RotateRequest{Value: "new-value"}); err != nil {
		t.Fatal(err)
	}
	if got := only(DueRotation); len(got) != 0 {
		t.Errorf("rotation did not clear the due state: %v", got)
	}
	full, err := svc.WithLifecycle(ctx, old)
	if err != nil || full.RotationDueAt == nil || full.RotatedAt == nil || *full.RotateEveryDays != 30 {
		t.Fatalf("lifecycle fields: %+v %v", full, err)
	}
	due, err := svc.LifecycleDue(ctx, time.Now(), 14*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]string{}
	for _, d := range due {
		kinds[d.Name] = d.Kind
	}
	if kinds["SOON_ONE"] != DueExpiring || kinds["GONE_ONE"] != DueExpired || kinds["OLD_ONE"] != "" {
		t.Errorf("LifecycleDue = %v", kinds)
	}
}

// TestBulkPerRowAuthority: a global row needs manage_global, a row in a folder without the manage
// grant is skipped, and a skipped row is untouched.
func TestBulkPerRowAuthority(t *testing.T) {
	noGlobal := []rbac.Permission{rbac.PermSecretsView, permSecretsUse, rbac.PermSecretsManage}
	svc, database := folderFixture(t, roleAuthz{
		perms: map[string][]rbac.Permission{"user1": noGlobal, "admin": everything},
		roles: map[string][]string{"user1": {"r-ops"}},
	})
	ctx := context.Background()
	global := insertSecret(t, svc, database, "GLOBAL_ONE", "")
	envSec, _, err := svc.Create(ctx, "admin", "envAAA", CreateRequest{Name: "ENV_ONE", Scope: ScopeEnvironment, EnvironmentID: strPtr("envAAA"), Value: "x"})
	if err != nil {
		t.Fatal(err)
	}
	// From an unrestricted folder into ops/db, where user1 holds every grant and manage on ops.
	// (Moving out of a restricted folder is TestMoveOutOfARestrictedFolderCannotWidenAccess.)
	if _, err := database.Exec("UPDATE secrets SET group_name = 'open' WHERE id = ?", envSec.ID); err != nil {
		t.Fatal(err)
	}
	dest := "ops/db"
	out, err := svc.Bulk(ctx, "user1", BulkRequest{IDs: []string{global.ID, envSec.ID, "missing"}, Folder: &dest, AddTags: []string{"moved"}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(out.Updated, []string{envSec.ID}) {
		t.Fatalf("updated = %v, skipped = %+v", out.Updated, out.Skipped)
	}
	reasons := map[string]string{}
	for _, s := range out.Skipped {
		reasons[s.ID] = s.Reason
	}
	if reasons[global.ID] != SkipDenied || reasons["missing"] != SkipNotFound {
		t.Fatalf("skips = %v", reasons)
	}
	after, err := svc.WithLifecycle(ctx, global)
	if err != nil || len(after.Tags) != 0 || after.Group != nil {
		t.Fatalf("a skipped row was written: %+v %v", after, err)
	}
	moved, err := svc.ByID(ctx, envSec.ID)
	if err != nil || moved.Group == nil || *moved.Group != dest {
		t.Fatalf("not moved: %+v %v", moved, err)
	}
}
