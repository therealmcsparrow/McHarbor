// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// TestMoveReviewRoutesAreGated pins the keys: reading the flag is a view, clearing it a manage.
func TestMoveReviewRoutesAreGated(t *testing.T) {
	app := &router.AppDeps{Config: &config.Config{}, Logger: slog.Default()}
	Mount(app, nil)
	mux := chi.NewRouter()
	mux.Route("/api", func(r chi.Router) { app.MountProtectedRoutes(r) })
	want := map[string]string{
		"GET /api/secrets/{id}/move-review":    "secrets.view",
		"DELETE /api/secrets/{id}/move-review": "secrets.manage",
	}
	seen := map[string]bool{}
	for _, op := range app.Spec.Operations() {
		key := op.Method + " " + op.Path
		perm, ok := want[key]
		if !ok {
			continue
		}
		seen[key] = true
		if keys := op.PermissionKeys(); !slices.Equal(keys, []string{perm}) {
			t.Errorf("%s requires %v, want [%s]", key, keys, perm)
		}
	}
	for key := range want {
		if !seen[key] {
			t.Errorf("%s is not mounted", key)
		}
	}
}

// TestMarkMoveReviewedOverHTTP: the flag is read, a stale movedAt is refused with its own code and
// clears nothing, the shown one clears it, and the clear is audited.
func TestMarkMoveReviewedOverHTTP(t *testing.T) {
	f := newVaultFixture(t)
	f.mux.Get("/{id}/move-review", f.h.HandleGetMoveReview)
	f.mux.Delete("/{id}/move-review", f.h.HandleMarkMoveReviewed)
	sec := f.inFolder(t, "DB_PASSWORD", "ops")
	f.ref(t, sec.ID, "shop")
	dst := "prod"
	if _, err := f.svc.Patch(t.Context(), "user1", "", sec.ID, coresecrets.PatchRequest{Group: &dst}); err != nil {
		t.Fatal(err)
	}

	rec, body := f.do(t, http.MethodGet, "/"+sec.ID+"/move-review", "")
	data, _ := body["data"].(map[string]any)
	if rec.Code != http.StatusOK || data["fromFolder"] != "ops" || data["toFolder"] != "prod" {
		t.Fatalf("GET move-review = %d %v, want ops -> prod", rec.Code, body)
	}
	movedAt, _ := data["movedAt"].(string)

	rec, body = f.do(t, http.MethodDelete, "/"+sec.ID+"/move-review?movedAt=2000-01-01T00:00:00Z", "")
	if rec.Code != http.StatusConflict || body["code"] != string(ErrSecretMoveReviewStale) {
		t.Fatalf("stale mark = %d %v, want 409 %s", rec.Code, body, ErrSecretMoveReviewStale)
	}
	rec, body = f.do(t, http.MethodDelete, "/"+sec.ID+"/move-review?movedAt="+movedAt, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("mark reviewed = %d %v", rec.Code, body)
	}
	audits := f.audits(t, "secret.move_reviewed")
	if len(audits) != 1 || !strings.Contains(audits[0]["details"], "from=ops to=prod") {
		t.Fatalf("audit rows = %v, want one naming the move", audits)
	}
	if rec, body := f.do(t, http.MethodDelete, "/"+sec.ID+"/move-review", ""); rec.Code != http.StatusConflict || body["code"] != string(ErrSecretMoveReviewNone) {
		t.Fatalf("second mark = %d %v, want 409 %s", rec.Code, body, ErrSecretMoveReviewNone)
	}
}
