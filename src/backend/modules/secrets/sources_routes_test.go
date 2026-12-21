// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"log/slog"
	"slices"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// TestSourceRoutesAreGated pins the key each external-source route requires: changing a source and
// refreshing its installation-wide copy need secrets.manage_global, testing one uses its login
// (secrets.use).
func TestSourceRoutesAreGated(t *testing.T) {
	app := &router.AppDeps{Config: &config.Config{}, Logger: slog.Default()}
	Mount(app, nil)
	mux := chi.NewRouter()
	mux.Route("/api", func(r chi.Router) { app.MountProtectedRoutes(r) })

	want := map[string]string{
		"GET /api/secrets/sources":            "secrets.view",
		"GET /api/secrets/sources/inventory":  "secrets.view",
		"GET /api/secrets/sources/dangling":   "secrets.view",
		"POST /api/secrets/sources":           "secrets.manage_global",
		"PUT /api/secrets/sources/{id}":       "secrets.manage_global",
		"DELETE /api/secrets/sources/{id}":    "secrets.manage_global",
		"POST /api/secrets/sources/{id}/test": "secrets.use",
		"POST /api/secrets/sources/sync":      "secrets.manage_global",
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
