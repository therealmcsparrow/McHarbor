// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

func (f *sourceFixture) addSourceIn(t *testing.T, name, envID string) *SecretSource {
	t.Helper()
	src, err := f.store.Create(t.Context(), "admin", SourceRequest{Name: name, ProviderType: "demo_vault", EnvironmentID: envID,
		Config: map[string]string{"address": "https://bao.test"}, CredentialsSecretID: f.credsID, Mode: SourceModeLive})
	if err != nil {
		t.Fatalf("creating source %s: %v", name, err)
	}
	return src
}

// TestApprovalIsBoundToItsEnvironment: the same resource type and id in another environment is
// another resource, so an approval made in env-a does not resolve there.
func TestApprovalIsBoundToItsEnvironment(t *testing.T) {
	f := newSourceFixture(t)
	f.addSourceIn(t, "bao", "")
	db := coresecrets.ExternalResource{Type: "container", ID: "c1", EnvironmentID: "env-a"}
	f.approve(t, "ext://bao/app#pw", db)
	if got, err := f.fetch(t, "ext://bao/app#pw", db); err != nil || got != "db-password" {
		t.Fatalf("the approved resource: %q, %v", got, err)
	}
	elsewhere := db
	elsewhere.EnvironmentID = "env-b"
	if _, err := f.fetch(t, "ext://bao/app#pw", elsewhere); reasonOf(err) != coresecrets.ReasonNotApproved {
		t.Fatalf("the same id in another environment must not inherit the approval: %v", err)
	}
	if err := f.fetcher.ApproveExternal(as(t.Context(), "mallory"), parse(t, "ext://bao/app#pw"), elsewhere); reasonOf(err) != coresecrets.ReasonDenied {
		t.Fatalf("re-saving in another environment is a new approval and needs secrets.use: %v", err)
	}
}

// TestNoEnvironmentReachesGlobalSourcesOnly: a resource with no environment cannot approve or
// resolve an environment source; an installation-wide one still works.
func TestNoEnvironmentReachesGlobalSourcesOnly(t *testing.T) {
	f := newSourceFixture(t)
	f.addSourceIn(t, "bao-a", "env-a")
	f.addSourceIn(t, "shared", "")
	bare := coresecrets.ExternalResource{Type: "module", ID: "m1"}
	if err := f.fetcher.ApproveExternal(as(t.Context(), "alice"), parse(t, "ext://bao-a/x"), bare); reasonOf(err) != coresecrets.ReasonDenied {
		t.Fatalf("approving an env-a source for a resource with no environment: %v", err)
	}
	if _, err := f.fetch(t, "ext://bao-a/x", bare); reasonOf(err) != coresecrets.ReasonDenied {
		t.Fatalf("resolving an env-a source with no environment: %v", err)
	}
	f.approve(t, "ext://shared/x", bare)
	if _, err := f.fetch(t, "ext://shared/x", bare); err != nil {
		t.Fatalf("an installation-wide source with no environment: %v", err)
	}
}

// TestApprovalsFollowRebindAndDieWithTheResource: a container's approval moves from its one-off id
// onto its Docker id, and is gone once the resource is forgotten, so a new resource needs a new one.
func TestApprovalsFollowRebindAndDieWithTheResource(t *testing.T) {
	f := newSourceFixture(t)
	f.addSourceIn(t, "bao", "")
	pending := coresecrets.ExternalResource{Type: "container", ID: "pending:x", EnvironmentID: "env-a"}
	f.approve(t, "ext://bao/app#pw", pending)
	if err := f.fetcher.RebindExternal(t.Context(), "container", "pending:x", "c1"); err != nil {
		t.Fatal(err)
	}
	scope := coresecrets.ResolveScope{EnvironmentID: "env-a", ResourceType: "container", ResourceID: "db", ApprovalID: "c1"}
	if _, err := f.fetcher.FetchExternal(t.Context(), parse(t, "ext://bao/app#pw"), scope); err != nil {
		t.Fatalf("the approval must follow the container onto its id: %v", err)
	}
	if _, err := f.fetch(t, "ext://bao/app#pw", pending); reasonOf(err) != coresecrets.ReasonNotApproved {
		t.Fatalf("the one-off id must hold nothing after the rebind: %v", err)
	}
	byName := coresecrets.ResolveScope{EnvironmentID: "env-a", ResourceType: "container", ResourceID: "db"}
	if _, err := f.fetcher.FetchExternal(t.Context(), parse(t, "ext://bao/app#pw"), byName); reasonOf(err) != coresecrets.ReasonNotApproved {
		t.Fatalf("the container name must never carry an approval: %v", err)
	}
	if err := f.fetcher.ForgetExternal(t.Context(), "container", "c1"); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM secret_source_approvals`); n != 0 {
		t.Fatalf("%d approvals survived the resource", n)
	}
	if _, err := f.fetcher.FetchExternal(t.Context(), parse(t, "ext://bao/app#pw"), scope); reasonOf(err) != coresecrets.ReasonNotApproved {
		t.Fatalf("a forgotten approval must not resolve: %v", err)
	}
}

// TestRevokeWithdrawsOneApproval: revoking drops exactly one reference's approval for one resource
// in one environment, so it stops resolving, and leaves every other approval alone.
func TestRevokeWithdrawsOneApproval(t *testing.T) {
	f := newSourceFixture(t)
	f.addSourceIn(t, "bao", "")
	stack := coresecrets.ExternalResource{Type: "stack", ID: "s1", EnvironmentID: "env-a"}
	other := coresecrets.ExternalResource{Type: "stack", ID: "s2", EnvironmentID: "env-a"}
	f.approve(t, "ext://bao/a", stack)
	f.approve(t, "ext://bao/b", stack)
	f.approve(t, "ext://bao/a", other)
	if ok, err := f.fetcher.ExternalApproved(t.Context(), parse(t, "ext://bao/a"), stack); err != nil || !ok {
		t.Fatalf("ExternalApproved before the revoke = %v, %v", ok, err)
	}
	if err := f.fetcher.RevokeExternal(t.Context(), parse(t, "ext://bao/a"), stack); err != nil {
		t.Fatal(err)
	}
	if _, err := f.fetch(t, "ext://bao/a", stack); reasonOf(err) != coresecrets.ReasonNotApproved {
		t.Fatalf("a revoked reference still resolved: %v", err)
	}
	for _, c := range []struct {
		ref string
		res coresecrets.ExternalResource
	}{{"ext://bao/b", stack}, {"ext://bao/a", other}} {
		if ok, err := f.fetcher.ExternalApproved(t.Context(), parse(t, c.ref), c.res); err != nil || !ok {
			t.Fatalf("revoking one approval dropped %s on %s: %v, %v", c.ref, c.res.ID, ok, err)
		}
	}
	if err := f.fetcher.RevokeExternal(t.Context(), parse(t, "ext://gone/a"), stack); err != nil {
		t.Fatalf("revoking for a missing source: %v", err)
	}
	if f.audit.count("secret_source.revoke") != 1 {
		t.Fatal("the revoke was not audited")
	}
}

func (f *sourceFixture) handler() *sourcesHandler {
	return &sourcesHandler{h: &Handler{app: &router.AppDeps{Logger: slog.Default()}}, store: f.store, fetcher: f.fetcher}
}

// TestSourceTestChecksTheSourcesOwnScope: carol holds secrets.use in env-a only. Naming env-a in
// ?env= does not let her test an installation-wide source; she may test the env-a one.
func TestSourceTestChecksTheSourcesOwnScope(t *testing.T) {
	f := newSourceFixture(t)
	global := f.addSourceIn(t, "shared", "")
	local := f.addSourceIn(t, "bao-a", "env-a")
	r := chi.NewRouter()
	r.Post("/sources/{id}/test", f.handler().HandleSourceTest)
	post := func(id string) int {
		req := httptest.NewRequest(http.MethodPost, "/sources/"+id+"/test?env=env-a", nil)
		req = req.WithContext(as(req.Context(), "carol"))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := post(global.ID); code != http.StatusForbidden {
		t.Fatalf("testing a global source with env-a rights: HTTP %d, want 403", code)
	}
	if got := f.plugin.getCount(); got != 0 {
		t.Fatalf("a refused test reached the plugin %d times", got)
	}
	if code := post(local.ID); code != http.StatusOK {
		t.Fatalf("testing the env-a source with env-a rights: HTTP %d, want 200", code)
	}
}

// TestSourceListShowsOnlyViewableSources: the list holds the sources the caller may view where each
// one lives: carol (env-a) sees the env-a source only, alice sees all.
func TestSourceListShowsOnlyViewableSources(t *testing.T) {
	f := newSourceFixture(t)
	f.addSourceIn(t, "shared", "")
	f.addSourceIn(t, "bao-a", "env-a")
	f.addSourceIn(t, "bao-b", "env-b")
	list := func(user string) []string {
		req := httptest.NewRequest(http.MethodGet, "/sources?env=env-a", nil)
		req = req.WithContext(as(req.Context(), user))
		rec := httptest.NewRecorder()
		f.handler().HandleSourceList(rec, req)
		var body struct {
			Data []SecretSource `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decoding the list: %v", err)
		}
		names := []string{}
		for _, s := range body.Data {
			names = append(names, s.Name)
		}
		return names
	}
	if got := list("carol"); len(got) != 1 || got[0] != "bao-a" {
		t.Fatalf("carol sees %v, want [bao-a]", got)
	}
	if got := list("alice"); len(got) != 2 {
		t.Fatalf("alice (installation-wide and env-a) sees %v, want shared and bao-a", got)
	}
}
