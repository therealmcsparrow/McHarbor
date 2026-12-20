// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// The plugin slugs below are test fixtures: the importer under test never names one, it reads
// whichever plugin the registry lists for the stack type.
const (
	testSwarmPlugin = "addon-fixture-swarm"
	testKubePlugin  = "addon-fixture-kube"
	testSwarmKey    = "fixture.stacks.manage"
	testKubeKey     = "fixture.kube.manage"
)

// pluginCall is one request the fake plugin router served.
type pluginCall struct {
	Path      string
	RoutePath string
	Env       string
	User      string
	Body      pluginImportRequest
}

// fakePluginRouter serves the import routes of the fixture plugins and records every call.
type fakePluginRouter struct {
	origins map[string]string
	status  int
	reply   string
	calls   []pluginCall
}

func (f *fakePluginRouter) OriginOf(method, path string) (string, bool) {
	o, ok := f.origins[method+" "+path]
	return o, ok
}

func (f *fakePluginRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c := pluginCall{Path: r.URL.Path, Env: r.URL.Query().Get("env")}
	if rc := chi.RouteContext(r.Context()); rc != nil {
		c.RoutePath = rc.RoutePath
	}
	if u := auth.UserFromContext(r.Context()); u != nil {
		c.User = u.ID
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "unreadable body", http.StatusBadRequest)
		return
	}
	if err := json.Unmarshal(raw, &c.Body); err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	f.calls = append(f.calls, c)
	status := f.status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	reply := f.reply
	if reply == "" {
		reply = `{"success":true,"data":{"ref":"draft-1","name":"` + c.Body.Name + `"}}`
	}
	if _, err := w.Write([]byte(reply)); err != nil {
		return
	}
}

func fixtureRegistry() *plugincaps.Registry {
	reg := plugincaps.NewRegistry()
	reg.Set(testSwarmPlugin, []plugincaps.Capability{{Kind: plugincaps.KindStackImport, SubjectType: plugincaps.StackImportSwarm,
		LabelKey: "stackImport.label", LabelNS: "fixture", Routes: map[string]string{"import": "/api/fixture/stacks/import"},
		RoutePermissions: map[string]string{"import": testSwarmKey}}})
	reg.Set(testKubePlugin, []plugincaps.Capability{{Kind: plugincaps.KindStackImport, SubjectType: plugincaps.StackImportKubernetes,
		LabelKey: "stackImport.label", LabelNS: "fixturek",
		Routes:           map[string]string{"import": "/api/fixturek/stacks/import", "targets": "/api/fixturek/clusters"},
		RoutePermissions: map[string]string{"import": testKubeKey, "targets": "fixture.kube.view"}}})
	return reg
}

func fixtureRouter() *fakePluginRouter {
	return &fakePluginRouter{origins: map[string]string{
		"POST /fixture/stacks/import":  testSwarmPlugin,
		"POST /fixturek/stacks/import": testKubePlugin,
	}}
}

func orchestratedStaged() *Staged {
	return &Staged{Kind: SourcePortainerBackup, Label: "backup", Version: "2.21", SourceEnvironmentID: "env1", Items: []StagedItem{
		{Kind: KindStack, Name: "swarmy", StackType: StackSwarm, PortainerEndpoint: "1",
			Compose: "services:\n  web:\n    image: nginx\n", Env: "DB_PASSWORD=hunter2\nTZ=UTC\n"},
		{Kind: KindStack, Name: "kube", StackType: StackKubernetes, PortainerEndpoint: "2", Namespace: "shop",
			Compose: "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: c\n", Env: "MODE=prod\n"},
	}}
}

// pluginHarness is the importer harness with the fixture registry and router wired; reg may be nil.
func pluginHarness(t *testing.T, reg *plugincaps.Registry) (*harness, *fakePluginRouter) {
	t.Helper()
	h := newHarness(t, orchestratedStaged())
	router := fixtureRouter()
	if reg != nil {
		h.svc.d.StackImports = reg.StackImporters
	}
	h.svc.d.Plugins = router
	h.auth[rbac.Permission(testSwarmKey)] = true
	h.auth[rbac.Permission(testKubeKey)] = true
	return h, router
}

func asOperator(id string) context.Context {
	return context.WithValue(context.Background(), auth.UserContextKey, &auth.User{ID: id, Username: id})
}

func itemNamed(t *testing.T, d *SessionDetail, name string) Item {
	t.Helper()
	for _, it := range d.Items {
		if it.Name == name {
			return it
		}
	}
	t.Fatalf("no item %q", name)
	return Item{}
}

func hasFinding(it Item, code string) bool {
	for _, f := range it.Findings {
		if f.Code == code {
			return true
		}
	}
	return false
}

// TestPluginStackFindsProviderWithoutSlug: a Swarm stack's provider comes from the registry by stack
// type, is preselected when it is the only one, and the review lists it with its own key.
func TestPluginStackFindsProviderWithoutSlug(t *testing.T) {
	h, _ := pluginHarness(t, fixtureRegistry())
	d := h.scan(t, SourcePortainerBackup)
	sw := itemNamed(t, d, "swarmy")
	if sw.Decision != DecisionApproved || sw.Choices.Provider != testSwarmPlugin {
		t.Fatalf("the only swarm provider must be preselected: %+v", sw.Choices)
	}
	if len(sw.Providers) != 1 || sw.Providers[0].Permission != testSwarmKey || !sw.Providers[0].Allowed || sw.Providers[0].NeedsTarget {
		t.Fatalf("swarm providers: %+v", sw.Providers)
	}
	if sw.VaultAllowed || sw.GitOpsAvailable || len(sw.Choices.Vault) != 0 {
		t.Fatalf("a plugin stack offers neither the vault nor GitOps: %+v", sw)
	}
	if sw.State != StateReady {
		t.Fatalf("swarm state %s: %+v", sw.State, sw.Findings)
	}
	k := itemNamed(t, d, "kube")
	if len(k.Providers) != 1 || !k.Providers[0].NeedsTarget || k.Providers[0].TargetsPath != "/api/fixturek/clusters" {
		t.Fatalf("kubernetes providers: %+v", k.Providers)
	}
	if k.Choices.Namespace != "shop" || !hasFinding(k, "no_target_cluster") || !hasFinding(k, "env_not_carried") {
		t.Fatalf("kubernetes defaults and findings: %+v %+v", k.Choices, k.Findings)
	}
}

// TestPluginStackStoredStoppedThroughTheProvider: apply calls the provider's import route as the
// operator, at the target environment, with the file and env, and creates no host stack.
func TestPluginStackStoredStoppedThroughTheProvider(t *testing.T) {
	h, router := pluginHarness(t, fixtureRegistry())
	d := h.scan(t, SourcePortainerBackup)
	k := itemNamed(t, d, "kube")
	cluster, ns := "c1", "shop-new"
	if err := h.svc.UpdateItem(context.Background(), "u1", d.ID, k.ID, ItemUpdate{Cluster: &cluster, Namespace: &ns}); err != nil {
		t.Fatal(err)
	}
	res, err := h.svc.Apply(asOperator("u1"), "u1", d.ID, ApplyRequest{}, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res.Results {
		if !r.OK || r.Stack != "draft-1" || r.Provider == "" {
			t.Fatalf("result: %+v", r)
		}
	}
	if len(h.dep.created) != 0 || h.dep.ups != 0 || len(h.env.calls) != 0 {
		t.Fatal("a plugin stack must not create, start or env-import a host stack")
	}
	if len(router.calls) != 2 {
		t.Fatalf("want one import call per stack, got %+v", router.calls)
	}
	byName := map[string]pluginCall{}
	for _, c := range router.calls {
		byName[c.Body.Name] = c
	}
	sw, kc := byName["swarmy"], byName["kube"]
	if sw.Path != "/api/fixture/stacks/import" || sw.RoutePath != "/fixture/stacks/import" || sw.Env != "env1" || sw.User != "u1" {
		t.Fatalf("swarm call: %+v", sw)
	}
	if sw.Body.Name != "swarmy" || sw.Body.Env != "DB_PASSWORD=hunter2\nTZ=UTC\n" || sw.Body.Content == "" || sw.Body.Target != "" {
		t.Fatalf("swarm body: %+v", sw.Body)
	}
	if kc.Body.Target != "c1" || kc.Body.Namespace != "shop-new" || kc.Body.Env != "" {
		t.Fatalf("kubernetes body: %+v", kc.Body)
	}
}

// TestPluginStackRefusedWithoutProvider: with no plugin declaring the type the stack starts skipped,
// carries the reason, and an approved apply is blocked without any call.
func TestPluginStackRefusedWithoutProvider(t *testing.T) {
	h, router := pluginHarness(t, nil)
	d := h.scan(t, SourcePortainerBackup)
	sw := itemNamed(t, d, "swarmy")
	if sw.Decision != DecisionSkipped || !hasFinding(sw, "stack_import_unavailable") || len(sw.Providers) != 0 {
		t.Fatalf("without a provider: %+v", sw)
	}
	approve := DecisionApproved
	if err := h.svc.UpdateItem(context.Background(), "u1", d.ID, sw.ID, ItemUpdate{Decision: &approve}); err != nil {
		t.Fatal(err)
	}
	res, err := h.svc.Apply(asOperator("u1"), "u1", d.ID, ApplyRequest{Items: []string{sw.ID}}, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Results) != 1 || res.Results[0].OK || res.Results[0].Code != string(ErrImporterItemBlocked) {
		t.Fatalf("result: %+v", res.Results)
	}
	if len(router.calls) != 0 {
		t.Fatal("no plugin may be called without a provider")
	}
}

// TestPluginStackNeedsThePluginsOwnKey: without the provider's import key the review shows it as
// not allowed and apply refuses before calling the plugin; a plugin 403 maps to the same code.
func TestPluginStackNeedsThePluginsOwnKey(t *testing.T) {
	h, router := pluginHarness(t, fixtureRegistry())
	h.auth[rbac.Permission(testSwarmKey)] = false
	d := h.scan(t, SourcePortainerBackup)
	sw := itemNamed(t, d, "swarmy")
	if sw.Providers[0].Allowed {
		t.Fatal("the review must show the provider as not allowed")
	}
	res, err := h.svc.Apply(asOperator("u1"), "u1", d.ID, ApplyRequest{Items: []string{sw.ID}}, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	if res.Results[0].OK || res.Results[0].Code != string(ErrImporterItemForbidden) || len(router.calls) != 0 {
		t.Fatalf("without the key: %+v calls=%d", res.Results[0], len(router.calls))
	}
	h.auth[rbac.Permission(testSwarmKey)] = true
	router.status, router.reply = http.StatusForbidden, `{"success":false,"code":"err.forbidden","error":"no"}`
	res, err = h.svc.Apply(asOperator("u1"), "u1", d.ID, ApplyRequest{Items: []string{sw.ID}}, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	if res.Results[0].OK || res.Results[0].Code != string(ErrImporterItemForbidden) {
		t.Fatalf("a plugin refusal: %+v", res.Results[0])
	}
}

// TestPluginStackRouteServedByAnotherPluginIsRefused: a declared route another plugin answers is
// never called under this declaration.
func TestPluginStackRouteServedByAnotherPluginIsRefused(t *testing.T) {
	h, router := pluginHarness(t, fixtureRegistry())
	router.origins["POST /fixture/stacks/import"] = "addon-someone-else"
	d := h.scan(t, SourcePortainerBackup)
	sw := itemNamed(t, d, "swarmy")
	res, err := h.svc.Apply(asOperator("u1"), "u1", d.ID, ApplyRequest{Items: []string{sw.ID}}, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	if res.Results[0].OK || res.Results[0].Code != string(ErrImporterStackImportFailed) || len(router.calls) != 0 {
		t.Fatalf("result: %+v calls=%d", res.Results[0], len(router.calls))
	}
	err = h.svc.callImport(asOperator("u1"), h.svc.importers(StackSwarm)[0], "env1", pluginImportRequest{}, &pluginImportReply{})
	if !errors.Is(err, errPluginRouteNotOwned) {
		t.Fatalf("want errPluginRouteNotOwned, got %v", err)
	}
}

// TestPluginChoicesAreValidated: a provider the registry does not list, a cluster on a Swarm stack,
// vault rows and the GitOps choice on a plugin stack are refused.
func TestPluginChoicesAreValidated(t *testing.T) {
	h, _ := pluginHarness(t, fixtureRegistry())
	d := h.scan(t, SourcePortainerBackup)
	sw := itemNamed(t, d, "swarmy")
	bogus, cluster, gitops := "addon-not-loaded", "c1", GitGitOps
	vault := []VaultRow{{Key: "DB_PASSWORD", Name: "SWARMY_DB_PASSWORD"}}
	for name, upd := range map[string]ItemUpdate{
		"unknown provider":  {Provider: &bogus},
		"cluster on swarm":  {Cluster: &cluster},
		"gitops on swarm":   {GitMode: &gitops},
		"vault on a plugin": {Vault: &vault},
	} {
		if err := h.svc.UpdateItem(context.Background(), "u1", d.ID, sw.ID, upd); !errors.Is(err, ErrInvalidChoice) {
			t.Errorf("%s: want ErrInvalidChoice, got %v", name, err)
		}
	}
}
