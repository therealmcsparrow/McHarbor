// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// sweepHazard names the operations whose handler acts on the host or the instance itself
// (restart, reset, reboot, service control, key rotation, restore, plugin installs). Their
// checks are decided on the service, the same call the route gate makes, so a regression
// never runs the handler on the machine that runs the tests.
var sweepHazard = regexp.MustCompile(`^(POST|PUT|DELETE|PATCH) /api/(` +
	`system/(restart|reset|self/os-reboot|os-reboot|os-updates|self/os-updates)|` +
	`host-services|lifecycle|encryption|database|instance-backups|license|` +
	`agents/[^/]+/(deploy|redeploy)|agents/install-prereqs|` +
	`appstore/plugins|app-store|plugins/loader/reload|settings/backup-key|` +
	`updates/(agents|\{id\}/(run|history)|webhooks)|updates$|catalogs|gitops/stack-backups|` +
	`imports|scim)`)

// sweepControlSkip lists the reads that call out to the network or never return, so their
// allowed leg is not run; the deny leg and the service decision still are.
var sweepControlSkip = regexp.MustCompile(`^GET /api/(updates/check|scans/sbom|support/bundles|system/(self/)?os-updates/stream)`)

const sweepEnvSuffix = "env=" + denyEnv

// denyDenied reports whether a response is the permission layer's own refusal rather than
// some other 403, so a route that fails for another reason cannot pass a deny row.
func denyDenied(code int, body string) bool {
	return code == http.StatusForbidden && strings.Contains(body, "err.rbac.permission_denied")
}

// sweepOpsOf returns every protected, permission-gated operation the booted host registered.
func sweepOpsOf(f *denyFixture) []apispec.Operation {
	var out []apispec.Operation
	for _, op := range f.p.app.Spec.Operations() {
		if op.Group == apispec.GroupProtected && op.Gated() {
			out = append(out, op)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Path+out[i].Method < out[j].Path+out[j].Method
	})
	return out
}

// as points the fixture at t for the length of a phase and returns the restore, so a failure
// lands on the phase that caused it; the host boots once per process, so every phase shares it.
func (f *denyFixture) as(t *testing.T) func() {
	prev := f.t
	f.t = t
	f.clearDenies()
	f.closeBreakGlass()
	return func() {
		f.clearDenies()
		f.closeBreakGlass()
		f.t = prev
	}
}

// runDenySweeps runs every phase of the route-level deny behaviour test on one booted host.
func runDenySweeps(t *testing.T, f *denyFixture) {
	t.Run("every gated route refuses a per-user deny", func(t *testing.T) { sweepEveryGatedRoute(t, f) })
	t.Run("no protected route lost its gate", func(t *testing.T) { sweepUngatedRoutes(t, f) })
	t.Run("break-glass opens every denied read", func(t *testing.T) { sweepBreakGlassOnReads(t, f) })
	t.Run("a stack deny closes only that stack", func(t *testing.T) { sweepStackScope(t, f) })
	t.Run("streams and terminals refuse a deny at the handshake", func(t *testing.T) { runDenyStreams(t, f) })
	t.Run("a plugin route refuses a deny", func(t *testing.T) { runDenyPluginRoutes(t, f) })
	t.Run("a resource deny closes only that resource", func(t *testing.T) { sweepResourceScope(t, f) })
}

// sweepUngated pins every protected route that has no permission gate and no declared
// exemption. A per-user deny cannot reach such a route, so a gate that is lost from a route
// shows up here as a new entry rather than going unnoticed (the sweep only sees gates that
// exist). Most are session, profile and plugin-menu reads for the caller alone, and the
// terminal socket, which decides in its handler and is covered by the stream phase.
var sweepUngated = map[string]bool{
	"GET /api/approvals/{id}":                       true,
	"GET /api/approvals/mine":                       true,
	"GET /api/auth/me/permissions":                  true,
	"GET /api/auth/mfa/status":                      true,
	"GET /api/auth/session":                         true,
	"GET /api/auth/session/policy":                  true,
	"GET /api/auth/sessions":                        true,
	"GET /api/break-glass/status":                   true,
	"GET /api/cli/download/{os}/{arch}":             true,
	"GET /api/cli/downloads":                        true,
	"GET /api/communication-channels/capabilities":  true,
	"GET /api/demo/status":                          true,
	"GET /api/docs":                                 true,
	"GET /api/elevations/{id}":                      true,
	"GET /api/elevations/elevatable":                true,
	"GET /api/elevations/mine":                      true,
	"GET /api/license/status":                       true,
	"GET /api/lifecycle":                            true,
	"GET /api/lifecycle/recent":                     true,
	"GET /api/plugins/loader/ai-adapters":           true,
	"GET /api/plugins/loader/asset":                 true,
	"GET /api/plugins/loader/bundle":                true,
	"GET /api/plugins/loader/capabilities":          true,
	"GET /api/plugins/loader/cli":                   true,
	"GET /api/plugins/loader/context-menus":         true,
	"GET /api/plugins/loader/forms":                 true,
	"GET /api/plugins/loader/i18n":                  true,
	"GET /api/plugins/loader/icon":                  true,
	"GET /api/plugins/loader/identity-adapters":     true,
	"GET /api/plugins/loader/menu":                  true,
	"GET /api/plugins/loader/nodes":                 true,
	"GET /api/plugins/loader/notification-adapters": true,
	"GET /api/plugins/loader/routes":                true,
	"GET /api/plugins/loader/snapshot-adapters":     true,
	"GET /api/plugins/loader/status":                true,
	"GET /api/plugins/loader/storage-adapters":      true,
	"GET /api/plugins/loader/tabs":                  true,
	"GET /api/plugins/loader/themes":                true,
	"GET /api/plugins/loader/topbar":                true,
	"GET /api/plugins/loader/widgets":               true,
	"GET /api/push/subscriptions":                   true,
	"GET /api/push/vapid-public-key":                true,
	"GET /api/settings/appearance":                  true,
	"GET /api/settings/toast":                       true,
	"GET /api/table-views/{tableId}":                true,
	"GET /api/terminal/ws":                          true,
	"GET /api/versions":                             true,
}

// sweepUngatedRoutes fails on a protected route that lost its gate or is new and carries
// neither a gate nor an exemption reason, and on a pinned route that has since been gated.
func sweepUngatedRoutes(t *testing.T, f *denyFixture) {
	seen := map[string]bool{}
	for _, op := range f.p.app.Spec.Operations() {
		label := op.Method + " " + op.Path
		if op.Group != apispec.GroupProtected || op.Gated() || op.Exempt != "" {
			continue
		}
		seen[label] = true
		if !sweepUngated[label] {
			t.Errorf("%s has no permission gate and no exemption reason: a per-user deny cannot reach it", label)
		}
	}
	for label := range sweepUngated {
		if !seen[label] {
			t.Errorf("%s is pinned as ungated but is now gated, exempted or gone: drop it from sweepUngated", label)
		}
	}
}

var sweepParam = regexp.MustCompile(`\{[^/}]+\}`)

// sweepPath fills a route pattern: the stack name where the pattern names a stack, one
// placeholder everywhere else, and the environment the rows act in.
func sweepPath(op apispec.Operation, stack string) string {
	p := sweepParam.ReplaceAllStringFunc(op.Path, func(m string) string {
		if m == "{name}" && strings.Contains(op.Path, "/stacks/{name}") {
			return stack
		}
		return "deny-x"
	})
	sep := "?"
	if strings.Contains(p, "?") {
		sep = "&"
	}
	return p + sep + sweepEnvSuffix
}

// sweepKeys returns the distinct permission keys an operation's gates name, leaving out the
// self-service gates: a session always passes those, by design, and only an API key is held
// to account.self.manage (self_service_or_test.go covers the key side).
func sweepKeys(op apispec.Operation) []string {
	seen := map[string]bool{}
	var keys []string
	for _, req := range op.Perms {
		if req.Scope == rbac.ScopeAccount {
			continue
		}
		for _, k := range req.Keys {
			if !seen[string(k)] {
				seen[string(k)] = true
				keys = append(keys, string(k))
			}
		}
	}
	return keys
}

// sweepOffline reports the kill-switch answer of a feature whose provider is not loaded: it
// sits in front of the permission gate, so the route cannot be reached to be denied.
func sweepOffline(code int, body string) bool {
	return code == http.StatusServiceUnavailable && strings.Contains(body, "err.ai.disabled")
}

func sweepIsStream(op apispec.Operation) bool {
	return op.Stream == apispec.StreamSSE || op.Stream == apispec.StreamWebSocket
}

// callBounded is call with a deadline, for streams that hold the connection open.
func (f *denyFixture) callBounded(method, path string, d time.Duration) (int, string) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	req := httptest.NewRequestWithContext(ctx, method, path, nil)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: f.session})
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	rec := httptest.NewRecorder()
	f.root.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// callOp calls an operation with no body; a stream is given a short deadline.
func (f *denyFixture) callOp(op apispec.Operation, path string) (int, string) {
	f.t.Helper()
	if sweepIsStream(op) {
		return f.callBounded(op.Method, path, 400*time.Millisecond)
	}
	return f.callBounded(op.Method, path, 5*time.Second)
}

func (f *denyFixture) denyKey(id, key, stack, resType, resID string) {
	f.t.Helper()
	var env, st, rt, ri any
	if stack != "" {
		env, st = denyEnv, stack
	}
	if resType != "" {
		rt, ri = resType, resID
	}
	if _, err := f.p.app.DB.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect, environment_id, stack_name, resource_type, resource_id, granted_by)
		VALUES (?, 'deny-op', ?, 'deny', ?, ?, ?, ?, 'admin')`, id, key, env, st, rt, ri); err != nil {
		f.t.Fatalf("denying %s: %v", key, err)
	}
}

func (f *denyFixture) clearDenies() {
	f.t.Helper()
	f.exec(`DELETE FROM user_permissions WHERE user_id = 'deny-op'`)
}

func (f *denyFixture) openBreakGlass() {
	f.t.Helper()
	now := time.Now().UTC()
	f.exec(fmt.Sprintf(`INSERT INTO break_glass_sessions (id, user_id, reason, started_at, expires_at) VALUES ('deny-bg', 'deny-op', 'deny sweep', '%s', '%s')`,
		now.Format(time.RFC3339), now.Add(time.Hour).Format(time.RFC3339)))
}

func (f *denyFixture) closeBreakGlass() {
	f.t.Helper()
	f.exec(`DELETE FROM break_glass_sessions WHERE user_id = 'deny-op'`)
}

// sweepDecision is the answer the route gate's own service call gives for one key.
func (f *denyFixture) sweepDecision(key, stack string) bool {
	f.t.Helper()
	ctx := context.Background()
	var ok bool
	var err error
	if stack != "" {
		ok, err = f.p.app.RBACService.HasStackPermissionUnlessDenied(ctx, "deny-op", denyEnv, stack, rbac.Permission(key))
	} else {
		ok, err = f.p.app.RBACService.HasPermissionUnlessDenied(ctx, "deny-op", denyEnv, rbac.Permission(key))
	}
	if err != nil {
		f.t.Fatalf("deciding %s: %v", key, err)
	}
	return ok
}

// sweepEveryGatedRoute walks the operation registry of the fully booted
// host. For each permission-gated operation: the caller holds every key through a wildcard
// role; a per-user deny on any one key the route names (so, for an any-of gate, on any
// listed key) must turn the route into the permission layer's own 403; and a reading route
// that is not denied must not be refused by the permission layer, so a 403 can only mean
// the deny. Host-level operations take the same decision through the service instead of a
// request. The ordering inside each subtest keeps the denied call first.
func sweepEveryGatedRoute(t *testing.T, f *denyFixture) {
	defer f.as(t)()
	ops := sweepOpsOf(f)
	if len(ops) < 500 {
		t.Fatalf("only %d gated operations registered; the registry did not fill", len(ops))
	}
	byModule := map[string][]apispec.Operation{}
	for _, op := range ops {
		byModule[op.Module] = append(byModule[op.Module], op)
	}
	modules := make([]string, 0, len(byModule))
	for m := range byModule {
		modules = append(modules, m)
	}
	sort.Strings(modules)

	var anyOf, stackScoped, http_, decided, offline, selfService int
	for _, m := range modules {
		t.Run(m, func(t *testing.T) {
			f.t = t
			for _, op := range byModule[m] {
				label := op.Method + " " + op.Path
				keys := sweepKeys(op)
				if len(keys) == 0 {
					selfService++
					continue
				}
				hazard := sweepHazard.MatchString(label)
				path := sweepPath(op, "denyweb")
				for _, req := range op.Perms {
					if req.Any && len(req.Keys) > 1 {
						anyOf++
					}
					if req.Scope == rbac.ScopeStack {
						stackScoped++
					}
				}
				for _, k := range keys {
					if !f.sweepDecision(k, "") {
						t.Errorf("%s: the sweep user does not hold %s, so a deny row would prove nothing", label, k)
					}
				}
				if !hazard && op.Method == http.MethodGet && !sweepControlSkip.MatchString(label) {
					if code, body := f.callOp(op, path); denyDenied(code, body) {
						t.Errorf("%s was refused by the permission layer with no deny in place: %d %s", label, code, body)
					}
				}
				for i, k := range keys {
					f.clearDenies()
					f.denyKey(fmt.Sprintf("sweep-%d", i), k, "", "", "")
					if hazard {
						decided++
						if f.sweepDecision(k, "") {
							t.Errorf("%s: a deny on %s did not close the decision the gate makes", label, k)
						}
						continue
					}
					http_++
					code, body := f.callOp(op, path)
					if sweepOffline(code, body) {
						offline++
						if f.sweepDecision(k, "") {
							t.Errorf("%s: a deny on %s did not close the decision the gate makes", label, k)
						}
						continue
					}
					if !denyDenied(code, body) {
						t.Errorf("%s with a deny on %s (gate keys %v) was not refused by the permission layer: %d %s", label, k, keys, code, body)
					}
				}
				f.clearDenies()
			}
		})
	}
	f.t = t
	t.Logf("swept %d gated operations in %d modules: %d request checks, %d service decisions, %d any-of gates, %d stack-scoped gates; %d offline-feature decisions, %d self-service gates left to the key tests",
		len(ops), len(modules), http_, decided, anyOf, stackScoped, offline, selfService)
}

// sweepBreakGlassOnReads is the CEO decision (F16) at the route
// level: with every key the route names denied, an open break-glass session lets a reading
// route through the permission layer; closing the session refuses it again.
func sweepBreakGlassOnReads(t *testing.T, f *denyFixture) {
	defer f.as(t)()
	n := 0
	for _, op := range sweepOpsOf(f) {
		label := op.Method + " " + op.Path
		if op.Method != http.MethodGet || sweepHazard.MatchString(label) || sweepControlSkip.MatchString(label) {
			continue
		}
		if len(sweepKeys(op)) == 0 {
			continue
		}
		path := sweepPath(op, "denyweb")
		f.clearDenies()
		f.closeBreakGlass()
		for i, k := range sweepKeys(op) {
			f.denyKey(fmt.Sprintf("bg-%d", i), k, "", "", "")
		}
		if code, body := f.callOp(op, path); sweepOffline(code, body) {
			continue
		} else if !denyDenied(code, body) {
			t.Errorf("%s with every key denied and no session was not refused: %d %s", label, code, body)
		}
		n++
		f.openBreakGlass()
		if code, body := f.callOp(op, path); denyDenied(code, body) {
			t.Errorf("%s: break-glass did not set the deny aside: %d %s", label, code, body)
		}
		f.closeBreakGlass()
		if code, body := f.callOp(op, path); !denyDenied(code, body) {
			t.Errorf("%s: the deny did not return once the session ended: %d %s", label, code, body)
		}
	}
	f.clearDenies()
	t.Logf("break-glass checked on %d reading routes", n)
}

// sweepStackScope: a deny scoped to one stack refuses every stack
// route for that stack and leaves another stack, and the environment's own routes, alone.
func sweepStackScope(t *testing.T, f *denyFixture) {
	defer f.as(t)()
	n := 0
	for _, op := range sweepOpsOf(f) {
		label := op.Method + " " + op.Path
		var stackKeys []string
		for _, req := range op.Perms {
			if req.Scope == rbac.ScopeStack && len(sweepKeys(op)) > 0 {
				for _, k := range req.Keys {
					stackKeys = append(stackKeys, string(k))
				}
			}
		}
		if len(stackKeys) == 0 || !strings.Contains(op.Path, "/stacks/{name}") || sweepHazard.MatchString(label) {
			continue
		}
		n++
		for i, k := range stackKeys {
			f.clearDenies()
			f.denyKey(fmt.Sprintf("stk-%d", i), k, "denyweb", "", "")
			if code, body := f.callOp(op, sweepPath(op, "denyweb")); !denyDenied(code, body) {
				t.Errorf("%s with %s denied on stack denyweb was not refused: %d %s", label, k, code, body)
			}
			if f.sweepDecision(k, "otherweb") != true {
				t.Errorf("%s: a deny on stack denyweb leaked to stack otherweb for %s", label, k)
			}
			if op.Method == http.MethodGet && !sweepControlSkip.MatchString(label) {
				if code, body := f.callOp(op, sweepPath(op, "otherweb")); denyDenied(code, body) {
					t.Errorf("%s on stack otherweb was refused by a deny scoped to denyweb: %d %s", label, code, body)
				}
			}
		}
	}
	f.clearDenies()
	if n == 0 {
		t.Fatal("no stack-scoped gated operation found")
	}
	t.Logf("stack scope checked on %d operations", n)
}

// sweepResource finds the resource type a route pattern belongs to and the path parameter
// that carries its id, the way the permission layer reads a resource off a request.
func sweepResource(pattern string) (typ, param string) {
	best := 0
	for _, info := range rbac.ResourceTypes() {
		for _, rt := range info.Routes {
			if len(rt.Prefix) > best && (pattern == rt.Prefix || strings.HasPrefix(pattern, rt.Prefix+"/")) {
				best, typ, param = len(rt.Prefix), info.Type, rt.IDParam
			}
		}
	}
	return typ, param
}

// sweepResourceScope: a deny scoped to one resource id refuses
// every gated route addressed to that resource and does not touch a sibling id.
func sweepResourceScope(t *testing.T, f *denyFixture) {
	defer f.as(t)()
	n := 0
	for _, op := range sweepOpsOf(f) {
		label := op.Method + " " + op.Path
		typ, param := sweepResource(op.Path)
		if typ == "" || sweepHazard.MatchString(label) || len(sweepKeys(op)) == 0 {
			continue
		}
		withID := func(id string) string {
			p := sweepParam.ReplaceAllStringFunc(op.Path, func(m string) string {
				if m == "{"+param+"}" {
					return id
				}
				if m == "{name}" && strings.Contains(op.Path, "/stacks/{name}") {
					return "denyweb"
				}
				return "deny-x"
			})
			if strings.Contains(p, "?") {
				return p + "&" + sweepEnvSuffix
			}
			return p + "?" + sweepEnvSuffix
		}
		n++
		for i, k := range sweepKeys(op) {
			f.clearDenies()
			f.denyKey(fmt.Sprintf("res-%d", i), k, "", typ, "deny-res-a")
			if code, body := f.callOp(op, withID("deny-res-a")); !denyDenied(code, body) {
				t.Errorf("%s with %s denied on %s deny-res-a was not refused: %d %s", label, k, typ, code, body)
			}
			if op.Method == http.MethodGet && !sweepControlSkip.MatchString(label) {
				if code, body := f.callOp(op, withID("deny-res-b")); denyDenied(code, body) {
					t.Errorf("%s on sibling %s deny-res-b was refused by a deny scoped to deny-res-a: %d %s", label, typ, code, body)
				}
			}
		}
	}
	f.clearDenies()
	if n == 0 {
		t.Fatal("no resource-scoped gated operation found")
	}
	t.Logf("resource scope checked on %d operations", n)
}
