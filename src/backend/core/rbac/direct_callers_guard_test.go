// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// directPermissionCall matches a call of the role-only checks. HasPermission and
// HasStackPermission read roles, groups and elevations and never a per-user deny override,
// so a handler that decides on a user's request with them lets a denied user through.
var directPermissionCall = regexp.MustCompile(`\.(HasPermission|HasStackPermission|HasAnyStackPermission)\(`)

// directCallerAllowlist names every file outside core/rbac that may call them, and why that
// is safe. A new entry needs the same reason: the caller is wired to a deny-aware checker
// (rbac.DenyAware, HasPermissionUnlessDenied), sits behind a deny-aware gate, or acts for no
// user's request.
var directCallerAllowlist = map[string]string{
	"core/pluginruntime/loader.go":          "calls the host deps, which are deny-aware (plugin_boot.go)",
	"core/router/pluginpermiddleware.go":    "runs after RouteDenied in the same function",
	"core/secrets/access.go":                "Authorizer interface; wired with rbac.DenyAware",
	"core/secrets/links.go":                 "Authorizer interface; wired with rbac.DenyAware",
	"core/secrets/policy.go":                "Authorizer interface; wired with rbac.DenyAware",
	"core/secrets/service.go":               "Authorizer interface; wired with rbac.DenyAware",
	"modules/ai_assistant/tools/call.go":    "Authorizer interface; the assistant adapters are deny-aware",
	"modules/ai_assistant/tools/catalog.go": "Authorizer interface; the assistant adapters are deny-aware",
	"modules/availability/handler.go":       "PermissionChecker; wired with rbac.DenyAware",
	"modules/builds/buildx.go":              "unattended build, no user request",
	"modules/envmigrate/plan.go":            "Authorizer interface; wired with rbac.DenyAware",
	"modules/envmigrate/service.go":         "Authorizer interface; wired with rbac.DenyAware",
	"modules/gitops/allowed_secrets.go":     "permissionChecker; SetRBAC stores rbac.DenyAware",
	"modules/gitops/preview.go":             "permissionChecker; SetRBAC stores rbac.DenyAware",
	"modules/gitops/preview_route.go":       "permissionChecker; SetRBAC stores rbac.DenyAware",
	"modules/gitops/service.go":             "permissionChecker; SetRBAC stores rbac.DenyAware",
	"modules/importer/service.go":           "Authorizer interface; wired with rbac.DenyAware",
	"modules/leakscan/service.go":           "Authorizer interface; module.go wires rbac.DenyAware",
	"modules/logs/stored.go":                "permissionChecker; wired with rbac.DenyAware",
	"modules/push/deliver.go":               "unattended delivery to a subscriber, no user request",
	"modules/secrets/sources_fetch.go":      "Authorizer interface; wired with rbac.DenyAware",
	"modules/stacks/consumer_adapters.go":   "unattended redeploy by the definition's creator, already policy-checked",
	"modules/stacks/deploy_hooks.go":        "PermissionChecker; wired with rbac.DenyAware",
	"modules/stacks/handler.go":             "list filters that follow a deny-aware route gate",
}

// TestNoNewDirectPermissionCallers fails when a file outside core/rbac starts calling the
// role-only checks, so a new handler check cannot quietly skip per-user denies.
func TestNoNewDirectPermissionCallers(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, top := range []string{"core", "modules", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return relErr
			}
			rel = filepath.ToSlash(rel)
			if strings.HasPrefix(rel, "core/rbac/") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if !directPermissionCall.Match(src) {
				return nil
			}
			seen[rel] = true
			if _, ok := directCallerAllowlist[rel]; !ok {
				t.Errorf("%s calls HasPermission/HasStackPermission directly, which ignores per-user deny overrides; use HasPermissionUnlessDenied, rbac.DenyAware or AllowedOn, or allowlist it with a reason", rel)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for rel := range directCallerAllowlist {
		if !seen[rel] {
			t.Errorf("%s is on the allowlist but no longer calls the role-only checks; remove it", rel)
		}
	}
}
