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

// TestUnlinkReferenceIsGatedAndAudited: the route needs secrets.manage, a credential link unlinks and is
// audited with what it unlinked, and a stack reference or an unknown id is refused without a change.
func TestUnlinkReferenceIsGatedAndAudited(t *testing.T) {
	app := &router.AppDeps{Config: &config.Config{}, Logger: slog.Default()}
	Mount(app, nil)
	chi.NewRouter().Route("/api", func(r chi.Router) { app.MountProtectedRoutes(r) })
	found := false
	for _, op := range app.Spec.Operations() {
		if op.Method+" "+op.Path == "DELETE /api/secrets/{id}/references/{refId}" {
			found = true
			if keys := op.PermissionKeys(); !slices.Equal(keys, []string{"secrets.manage"}) {
				t.Errorf("unlink requires %v, want [secrets.manage]", keys)
			}
		}
	}
	if !found {
		t.Fatal("DELETE /api/secrets/{id}/references/{refId} is not mounted")
	}

	f := newVaultFixture(t)
	f.mux.Delete("/{id}/references/{refId}", f.h.HandleUnlinkReference)
	sec := f.inFolder(t, "REGISTRY_PW", "ops")
	if _, err := f.db.Exec("INSERT INTO registries (id, name, url, password) VALUES ('reg1', 'ghcr', 'https://reg.test', '')"); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Link(t.Context(), "user1", coresecrets.LinkTarget{Table: "registries", RowID: "reg1", Field: "password", RowName: "ghcr"}, sec.ID); err != nil {
		t.Fatal(err)
	}
	f.ref(t, sec.ID, "shop")
	refs, err := f.svc.References(t.Context(), sec.ID)
	if err != nil || len(refs) != 2 {
		t.Fatalf("references = %v (%v)", refs, err)
	}
	var link, stack string
	for _, r := range refs {
		if r.ResourceType == "stack" {
			stack = r.ID
		} else {
			link = r.ID
		}
	}

	if rec, body := f.do(t, http.MethodDelete, "/"+sec.ID+"/references/"+stack, ""); rec.Code != http.StatusBadRequest || body["code"] != string(ErrSecretReferenceNotLink) {
		t.Fatalf("unlinking a stack reference = %d %v, want 400 %s", rec.Code, body, ErrSecretReferenceNotLink)
	}
	if rec, body := f.do(t, http.MethodDelete, "/"+sec.ID+"/references/nope", ""); rec.Code != http.StatusNotFound || body["code"] != string(ErrSecretReferenceNotFound) {
		t.Fatalf("unlinking an unknown reference = %d %v, want 404 %s", rec.Code, body, ErrSecretReferenceNotFound)
	}
	if got := f.audits(t, "unlink_secret_reference"); len(got) != 0 {
		t.Fatalf("a refused unlink was audited: %v", got)
	}

	if rec, body := f.do(t, http.MethodDelete, "/"+sec.ID+"/references/"+link, ""); rec.Code != http.StatusOK {
		t.Fatalf("unlinking the credential link = %d %v", rec.Code, body)
	}
	audits := f.audits(t, "unlink_secret_reference")
	if len(audits) != 1 || !strings.Contains(audits[0]["details"], "link:registries/reg1 field=password") {
		t.Fatalf("audit rows = %v, want one naming the unlinked field", audits)
	}
	if info, err := f.svc.LinkOf(t.Context(), coresecrets.LinkTarget{Table: "registries", RowID: "reg1", Field: "password"}); err != nil || info != nil {
		t.Fatalf("the registry still links the secret: %+v (%v)", info, err)
	}
}
