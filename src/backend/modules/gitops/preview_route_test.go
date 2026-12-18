// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	hostnamesc "github.com/therealmcsparrow/mcharbor/core/contracts/hostnames"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

type routeRequest struct {
	user, provider, env, host string
	up                        hostnamesc.Upstream
}

type routeRelease struct {
	user  string
	lease hostnamesc.Lease
}

// fakeHostnames stands in for the plugin-backed port: it records every call and fails on demand.
type fakeHostnames struct {
	mu          sync.Mutex
	providers   []string
	requests    []routeRequest
	releases    []routeRelease
	requestErr  error
	releaseErr  error
	url         string
	statusReply string
}

func (f *fakeHostnames) Providers() []hostnamesc.Provider {
	out := []hostnamesc.Provider{}
	for _, p := range f.providers {
		out = append(out, hostnamesc.Provider{Plugin: p})
	}
	return out
}

func (f *fakeHostnames) Request(_ context.Context, user, provider, env, host string, up hostnamesc.Upstream) (hostnamesc.Lease, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, routeRequest{user, provider, env, host, up})
	if f.requestErr != nil {
		return hostnamesc.Lease{}, f.requestErr
	}
	url := f.url
	if url == "" {
		url = "https://" + host
	}
	return hostnamesc.Lease{Plugin: provider, EnvironmentID: env, Hostname: host, URL: url, Status: hostnamesc.StatusActive}, nil
}

func (f *fakeHostnames) Status(_ context.Context, _ string, l hostnamesc.Lease) (hostnamesc.Lease, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.statusReply != "" {
		l.Status = f.statusReply
	}
	return l, nil
}

func (f *fakeHostnames) Release(_ context.Context, user string, l hostnamesc.Lease) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.releases = append(f.releases, routeRelease{user, l})
	return f.releaseErr
}

func (f *fakeHostnames) released() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.releases)
}

func (f *fakeHostnames) setReleaseErr(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.releaseErr = err
}

// routedService is a preview service whose pipeline publishes through the fake provider.
func routedService(t *testing.T, provider string) (*Service, *sql.DB, *fakeHostnames) {
	t.Helper()
	database := newTestDB(t)
	seedPipeline(t, database, "repo-1", "pipe-1", 5, 72)
	svc, _ := newPreviewService(t, database, allowAll{})
	fh := &fakeHostnames{providers: []string{"proxy-a", "proxy-b"}, url: "https://tunnel.example.net/pr"}
	svc.SetHostnames(fh)
	if provider != "" {
		if _, err := database.Exec(
			`UPDATE gitops_pipelines SET preview_route_provider = ?, preview_route_environment_id = 'env-ingress',
			        preview_route_target = '{stack}-web-1', preview_route_port = 8080 WHERE id = 'pipe-1'`, provider); err != nil {
			t.Fatal(err)
		}
	}
	return svc, database, fh
}

func routeOf(t *testing.T, database *sql.DB, previewID string) (host, status, warning, url string) {
	t.Helper()
	if err := database.QueryRow(
		`SELECT route_hostname, route_status, route_warning, COALESCE(url, '') FROM gitops_pr_previews WHERE id = ?`, previewID,
	).Scan(&host, &status, &warning, &url); err != nil {
		t.Fatal(err)
	}
	return host, status, warning, url
}

func TestPipelineSavesOnlyADeclaredProvider(t *testing.T) {
	svc, _, _ := routedService(t, "")
	ctx := context.Background()
	set := func(provider string) error {
		_, err := svc.UpdatePipeline(ctx, "owner-1", "pipe-1", UpdatePipelineInput{Preview: &PreviewPolicyInput{
			RouteProvider: &provider, RouteEnvironmentID: ptr("env-ingress"), RouteTarget: ptr("{stack}-web"), RoutePort: ptrInt(8080),
		}})
		return err
	}
	var cfg *ErrRouteConfig
	if err := set("not-installed"); !errors.As(err, &cfg) || cfg.Reason != "provider" {
		t.Fatalf("an undeclared provider was saved: %v", err)
	}
	if err := set("proxy-b"); err != nil {
		t.Fatalf("a declared provider was refused: %v", err)
	}
	p, err := svc.PipelineByIDCtx(ctx, "pipe-1")
	if err != nil || p.PreviewRouteProvider != "proxy-b" || p.PreviewRoutePort != 8080 {
		t.Fatalf("pipeline = %+v, %v", p, err)
	}
	// Routing off is always allowed.
	if err := set(""); err != nil {
		t.Fatalf("turning routing off: %v", err)
	}
}

func TestRoutingNeedsAnEnvironmentTargetPortAndHostname(t *testing.T) {
	svc, database, _ := routedService(t, "")
	ctx := context.Background()
	base := func() PreviewPolicyInput {
		return PreviewPolicyInput{RouteProvider: ptr("proxy-a"), RouteEnvironmentID: ptr("e"), RouteTarget: ptr("{stack}-web"), RoutePort: ptrInt(80)}
	}
	cases := []struct {
		reason string
		mutate func(*PreviewPolicyInput)
		prep   string
	}{
		{"environment", func(in *PreviewPolicyInput) { in.RouteEnvironmentID = ptr("") }, ""},
		{"target", func(in *PreviewPolicyInput) { in.RouteTarget = ptr("") }, ""},
		{"port", func(in *PreviewPolicyInput) { in.RoutePort = ptrInt(0) }, ""},
		{"hostname", func(in *PreviewPolicyInput) {}, `UPDATE gitops_pipelines SET preview_base_domain = ''`},
	}
	for _, c := range cases {
		if _, err := database.Exec(`UPDATE gitops_pipelines SET preview_owner_user_id = 'owner-1', preview_base_domain = 'preview.example.com'`); err != nil {
			t.Fatal(err)
		}
		if c.prep != "" {
			if _, err := database.Exec(c.prep); err != nil {
				t.Fatal(err)
			}
		}
		in := base()
		c.mutate(&in)
		var cfg *ErrRouteConfig
		if _, err := svc.UpdatePipeline(ctx, "owner-1", "pipe-1", UpdatePipelineInput{Preview: &in}); !errors.As(err, &cfg) || cfg.Reason != c.reason {
			t.Errorf("%s: err = %v", c.reason, err)
		}
	}
}

func TestProvisionRequestsTheRouteAndStoresTheProvidersURL(t *testing.T) {
	svc, database, fh := routedService(t, "proxy-a")
	preview := openPreview(t, svc, "repo-1", "7", "feature/x")

	if len(fh.requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(fh.requests))
	}
	got := fh.requests[0]
	if got.user != "owner-1" || got.provider != "proxy-a" || got.env != "env-ingress" || got.host != "pr-7.preview.example.com" {
		t.Fatalf("request = %+v", got)
	}
	if got.up.Port != 8080 || got.up.Target != "preview-pipe-1-pr-7-web-1" {
		t.Fatalf("upstream = %+v", got.up)
	}
	if preview.URL != "https://tunnel.example.net/pr" {
		t.Fatalf("returned URL = %q, want the provider's", preview.URL)
	}
	host, status, warning, url := routeOf(t, database, preview.ID)
	if host != "pr-7.preview.example.com" || status != hostnamesc.StatusActive || warning != "" || url != "https://tunnel.example.net/pr" {
		t.Fatalf("stored route = %q %q %q %q", host, status, warning, url)
	}
}

func TestNoProviderChosenKeepsTheInformationalURLAndCallsNothing(t *testing.T) {
	svc, database, fh := routedService(t, "")
	preview := openPreview(t, svc, "repo-1", "7", "feature/x")
	if len(fh.requests) != 0 {
		t.Fatalf("a provider was called with none chosen: %+v", fh.requests)
	}
	host, _, warning, url := routeOf(t, database, preview.ID)
	if host != "" || warning != "" || url != "https://pr-7.preview.example.com" {
		t.Fatalf("route = %q %q %q", host, warning, url)
	}
}

func TestEveryEndOfAPreviewReleasesTheRoute(t *testing.T) {
	ends := []struct {
		name string
		end  func(t *testing.T, svc *Service, database *sql.DB, p *PRPreview)
	}{
		{"pull request closed", func(t *testing.T, svc *Service, _ *sql.DB, p *PRPreview) {
			if _, err := svc.closePreview(context.Background(), PullRequestInput{RepoID: "repo-1", PRNumber: p.PRNumber}, "pr-closed"); err != nil {
				t.Fatal(err)
			}
		}},
		{"manual destroy", func(t *testing.T, svc *Service, _ *sql.DB, p *PRPreview) {
			if err := svc.TeardownPreview(context.Background(), p.ID, "manual", "user-9", ""); err != nil {
				t.Fatal(err)
			}
		}},
		{"reaped on expiry", func(t *testing.T, svc *Service, database *sql.DB, p *PRPreview) {
			backdateExpiry(t, database, p.ID)
			if err := svc.ReapPreviews(context.Background()); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, e := range ends {
		t.Run(e.name, func(t *testing.T) {
			svc, database, fh := routedService(t, "proxy-a")
			p := openPreview(t, svc, "repo-1", "7", "feature/x")
			e.end(t, svc, database, p)
			if fh.released() != 1 {
				t.Fatalf("releases = %d, want 1", fh.released())
			}
			rel := fh.releases[0]
			if rel.user != "owner-1" || rel.lease.Plugin != "proxy-a" || rel.lease.Hostname != "pr-7.preview.example.com" || rel.lease.EnvironmentID != "env-ingress" {
				t.Fatalf("release = %+v", rel)
			}
			if host, status, _, _ := routeOf(t, database, p.ID); host != "" || status != "" {
				t.Fatalf("lease still on the row: %q %q", host, status)
			}
		})
	}
}

func TestAFailedReleaseIsRetriedByTheReaperAndNeverLeaked(t *testing.T) {
	svc, database, fh := routedService(t, "proxy-a")
	p := openPreview(t, svc, "repo-1", "7", "feature/x")
	fh.setReleaseErr(&hostnamesc.RefusalError{Message: "proxy is down"})

	if _, err := svc.closePreview(context.Background(), PullRequestInput{RepoID: "repo-1", PRNumber: "7"}, "pr-closed"); err != nil {
		t.Fatalf("a refused release blocked the teardown: %v", err)
	}
	status, _, _ := previewStatus(t, database, p.ID)
	host, routeStatus, warning, _ := routeOf(t, database, p.ID)
	if status != previewDemolished || host == "" || routeStatus != routeReleasing || !strings.Contains(warning, "proxy is down") {
		t.Fatalf("after a failed release: status=%s host=%q route=%q warning=%q", status, host, routeStatus, warning)
	}

	// Still failing on the next tick: still owed, still on the row.
	if err := svc.ReapPreviews(context.Background()); err == nil {
		t.Fatal("a release that keeps failing was reported as clean")
	}
	if host, _, _, _ := routeOf(t, database, p.ID); host == "" {
		t.Fatal("the lease was dropped while the provider still refused")
	}

	fh.setReleaseErr(nil)
	before := fh.released()
	if err := svc.ReapPreviews(context.Background()); err != nil {
		t.Fatal(err)
	}
	if fh.released() != before+1 {
		t.Fatalf("the reaper did not retry the release (calls %d -> %d)", before, fh.released())
	}
	if host, _, warning, _ := routeOf(t, database, p.ID); host != "" || warning != "" {
		t.Fatalf("lease not cleared after the retry: %q %q", host, warning)
	}
	// And it is not released twice.
	if err := svc.ReapPreviews(context.Background()); err != nil {
		t.Fatal(err)
	}
	if fh.released() != before+1 {
		t.Fatal("a released route was released again")
	}
}

func TestAnUnavailableProviderStillCreatesThePreviewWithAWarning(t *testing.T) {
	for name, setup := range map[string]func(*Service, *fakeHostnames){
		"provider uninstalled": func(_ *Service, fh *fakeHostnames) { fh.requestErr = hostnamesc.ErrUnavailable },
		"provider refuses":     func(_ *Service, fh *fakeHostnames) { fh.requestErr = &hostnamesc.RefusalError{Message: "route exists"} },
		"no port wired":        func(svc *Service, _ *fakeHostnames) { svc.SetHostnames(nil) },
	} {
		t.Run(name, func(t *testing.T) {
			svc, database, fh := routedService(t, "proxy-a")
			setup(svc, fh)
			p := openPreview(t, svc, "repo-1", "7", "feature/x")
			status, lastError, _ := previewStatus(t, database, p.ID)
			if status != previewActive || lastError != "" || p.PreviewEnvironmentID == "" {
				t.Fatalf("the preview did not survive: status=%s err=%q env=%q", status, lastError, p.PreviewEnvironmentID)
			}
			host, _, warning, url := routeOf(t, database, p.ID)
			if host != "" || url != "https://pr-7.preview.example.com" || warning == "" {
				t.Fatalf("route=%q url=%q warning=%q, want the informational URL and a warning", host, url, warning)
			}
		})
	}
}

func TestARefusalWarningCarriesTheProvidersMessage(t *testing.T) {
	svc, database, fh := routedService(t, "proxy-a")
	fh.requestErr = &hostnamesc.RefusalError{Message: "hostname already routed elsewhere"}
	p := openPreview(t, svc, "repo-1", "7", "feature/x")
	if _, _, warning, _ := routeOf(t, database, p.ID); !strings.Contains(warning, "hostname already routed elsewhere") {
		t.Fatalf("warning = %q", warning)
	}
}

func TestAReleaseWithNoProviderLeftIsRetriedThenDropped(t *testing.T) {
	svc, database, fh := routedService(t, "proxy-a")
	p := openPreview(t, svc, "repo-1", "7", "feature/x")
	fh.setReleaseErr(hostnamesc.ErrUnavailable)
	if err := svc.TeardownPreview(context.Background(), p.ID, "manual", "u", ""); err != nil {
		t.Fatal(err)
	}
	if host, _, _, _ := routeOf(t, database, p.ID); host == "" {
		t.Fatal("the lease was dropped the moment the provider was missing")
	}
	// Just closed: a repair may bring the plugin back, so the reaper keeps the lease.
	if err := svc.ReapPreviews(context.Background()); err != nil {
		t.Logf("the reaper reported the retry: %v", err)
	}
	if host, _, _, _ := routeOf(t, database, p.ID); host == "" {
		t.Fatal("the lease was dropped inside the grace window")
	}
	old := time.Now().UTC().Add(-routeReleaseGrace - time.Hour).Format(time.RFC3339)
	if _, err := database.Exec(`UPDATE gitops_pr_previews SET closed_at = ? WHERE id = ?`, old, p.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.ReapPreviews(context.Background()); err != nil {
		t.Logf("the reaper reported the retry: %v", err)
	}
	host, _, warning, _ := routeOf(t, database, p.ID)
	if host != "" || !strings.Contains(warning, "uninstalled") {
		t.Fatalf("after the grace window: host=%q warning=%q", host, warning)
	}
}

func TestDeletingAPipelineReleasesItsRoutesFirst(t *testing.T) {
	svc, database, fh := routedService(t, "proxy-a")
	openPreview(t, svc, "repo-1", "7", "feature/x")

	fh.setReleaseErr(&hostnamesc.RefusalError{Message: "proxy is down"})
	if err := svc.DeletePipeline(context.Background(), "pipe-1"); err == nil {
		t.Fatal("the pipeline was deleted while its hostname could not be released")
	}
	if n := countRows(t, database, `SELECT COUNT(*) FROM gitops_pr_previews`); n != 1 {
		t.Fatalf("preview rows = %d, the record of the held hostname was lost", n)
	}

	fh.setReleaseErr(nil)
	if err := svc.DeletePipeline(context.Background(), "pipe-1"); err != nil {
		t.Fatal(err)
	}
	if fh.released() < 2 {
		t.Fatalf("releases = %d, want the retry to have released it", fh.released())
	}
}

func TestAReopenedPreviewRoutesAgain(t *testing.T) {
	svc, _, fh := routedService(t, "proxy-a")
	p := openPreview(t, svc, "repo-1", "7", "feature/x")
	if _, err := svc.closePreview(context.Background(), PullRequestInput{RepoID: "repo-1", PRNumber: "7"}, "pr-closed"); err != nil {
		t.Fatal(err)
	}
	reopened := openPreview(t, svc, "repo-1", "7", "feature/x")
	if reopened.ID != p.ID || len(fh.requests) != 2 || reopened.URL != "https://tunnel.example.net/pr" {
		t.Fatalf("reopened=%+v requests=%d", reopened, len(fh.requests))
	}
}

func ptr(s string) *string { return &s }

func ptrInt(n int) *int { return &n }

// routeHandler serves the pipeline-update and provider-list handlers over a routed test service.
func routeHandler(t *testing.T) (*chi.Mux, *Handler) {
	t.Helper()
	svc, database, _ := routedService(t, "")
	h := &Handler{app: testAppDeps(database), service: svc}
	r := chi.NewRouter()
	r.Put("/pipelines/{id}", h.HandleUpdatePipeline)
	r.Get("/hostname-providers", h.HandleListHostnameProviders)
	return r, h
}

func asUser(req *http.Request) *http.Request {
	ctx := response.WithDetail(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "owner-1", Username: "owner"}))
	return req.WithContext(ctx)
}

func TestHandlerRefusesAnUndeclaredProviderWithItsReason(t *testing.T) {
	r, _ := routeHandler(t)
	req := asUser(httptest.NewRequest(http.MethodPut, "/pipelines/pipe-1",
		strings.NewReader(`{"preview":{"routeProvider":"not-installed","routeEnvironmentId":"e","routeTarget":"web","routePort":80}}`)))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("HTTP %d %s", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); !strings.Contains(body, string(ErrGitOpsRouteInvalid)) || !strings.Contains(body, "not installed") {
		t.Fatalf("body = %s", body)
	}
}

func TestHandlerListsTheDeclaredProviders(t *testing.T) {
	r, _ := routeHandler(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, asUser(httptest.NewRequest(http.MethodGet, "/hostname-providers", nil)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"plugin":"proxy-a"`) || !strings.Contains(rec.Body.String(), `"plugin":"proxy-b"`) {
		t.Fatalf("HTTP %d %s", rec.Code, rec.Body.String())
	}
	anon := httptest.NewRecorder()
	r.ServeHTTP(anon, httptest.NewRequest(http.MethodGet, "/hostname-providers", nil))
	if anon.Code != http.StatusUnauthorized {
		t.Fatalf("an anonymous caller got HTTP %d", anon.Code)
	}
}

// scriptedChecker answers permission checks from a function, so a test can make one user an
// administrator, another not, and take an environment away from either.
type scriptedChecker struct {
	deny func(user, env string, perm rbac.Permission) bool
}

func (c scriptedChecker) HasPermission(_ context.Context, user, env string, perm rbac.Permission) (bool, error) {
	return !c.deny(user, env, perm), nil
}

func saveRoute(svc *Service, saver string, in PreviewPolicyInput) error {
	_, err := svc.UpdatePipeline(context.Background(), saver, "pipe-1", UpdatePipelineInput{Preview: &in})
	return err
}

func routeInput(env string) PreviewPolicyInput {
	return PreviewPolicyInput{RouteProvider: ptr("proxy-a"), RouteEnvironmentID: ptr(env), RouteTarget: ptr("{stack}-web"), RoutePort: ptrInt(80)}
}

func TestANonAdminCannotNameAnotherOwnerButBecomesTheOwner(t *testing.T) {
	svc, database, _ := routedService(t, "")
	svc.SetPermissionChecker(scriptedChecker{deny: func(user, _ string, perm rbac.Permission) bool {
		return user == "dev-1" && perm == rbac.PermRolesManage
	}})
	in := routeInput("env-ingress")
	in.OwnerUserID = ptr("admin-1")
	var cfg *ErrRouteConfig
	if err := saveRoute(svc, "dev-1", in); !errors.As(err, &cfg) || cfg.Reason != "owner" {
		t.Fatalf("a non-admin named an admin owner: %v", err)
	}
	if err := saveRoute(svc, "dev-1", routeInput("env-ingress")); err != nil {
		t.Fatalf("saving as oneself: %v", err)
	}
	var owner string
	if err := database.QueryRow(`SELECT preview_owner_user_id FROM gitops_pipelines WHERE id = 'pipe-1'`).Scan(&owner); err != nil || owner != "dev-1" {
		t.Fatalf("owner = %q, %v; the saver must own the routes they publish", owner, err)
	}
	// An administrator may name another user, who must hold the access as well.
	in = routeInput("env-ingress")
	in.OwnerUserID = ptr("dev-2")
	if err := saveRoute(svc, "admin-1", in); err != nil {
		t.Fatalf("an administrator naming an owner: %v", err)
	}
}

func TestASaverCannotRouteIntoAnEnvironmentTheyCannotManage(t *testing.T) {
	svc, _, _ := routedService(t, "")
	svc.SetPermissionChecker(scriptedChecker{deny: func(user, env string, perm rbac.Permission) bool {
		return user == "dev-1" && env == "env-secret" && perm == rbac.PermEnvironmentsManage
	}})
	var cfg *ErrRouteConfig
	if err := saveRoute(svc, "dev-1", routeInput("env-secret")); !errors.As(err, &cfg) || cfg.Reason != "access" {
		t.Fatalf("saved a route in an environment the saver cannot manage: %v", err)
	}
	if err := saveRoute(svc, "dev-1", routeInput("env-ingress")); err != nil {
		t.Fatalf("an environment the saver can manage was refused: %v", err)
	}
}

func TestATargetOutsideThePreviewsOwnStackIsRefused(t *testing.T) {
	svc, _, _ := routedService(t, "")
	in := routeInput("env-ingress")
	in.RouteTarget = ptr("internal-db-1")
	var cfg *ErrRouteConfig
	if err := saveRoute(svc, "owner-1", in); !errors.As(err, &cfg) || cfg.Reason != "target" {
		t.Fatalf("a literal container name was accepted: %v", err)
	}
}

func TestBaseDomainAndTemplateMustBeHostnames(t *testing.T) {
	svc, database, _ := routedService(t, "")
	for _, bad := range []string{"10.0.0.1", "bad domain", "a_b.example.com"} {
		if _, err := database.Exec(`UPDATE gitops_pipelines SET preview_base_domain = ?`, bad); err != nil {
			t.Fatal(err)
		}
		var cfg *ErrRouteConfig
		if err := saveRoute(svc, "owner-1", routeInput("env-ingress")); !errors.As(err, &cfg) || cfg.Reason != "hostname" {
			t.Errorf("base domain %q: %v", bad, err)
		}
	}
}

func TestTheOwnersAccessIsCheckedAgainWhenTheRouteIsRequested(t *testing.T) {
	svc, database, fh := routedService(t, "proxy-a")
	svc.SetPermissionChecker(scriptedChecker{deny: func(user, env string, perm rbac.Permission) bool {
		return user == "owner-1" && env == "env-ingress" && perm == rbac.PermEnvironmentsManage
	}})
	p := openPreview(t, svc, "repo-1", "7", "feature/x")
	if len(fh.requests) != 0 {
		t.Fatalf("a hostname was requested for an owner who lost access: %+v", fh.requests)
	}
	if host, _, warning, url := routeOf(t, database, p.ID); host != "" || warning == "" || url != "https://pr-7.preview.example.com" {
		t.Fatalf("route=%q warning=%q url=%q", host, warning, url)
	}
}

func TestAReopenedPreviewReleasesItsOldLeaseBeforeRequestingANewOne(t *testing.T) {
	svc, database, fh := routedService(t, "proxy-a")
	openPreview(t, svc, "repo-1", "7", "feature/x")
	if _, err := svc.closePreview(context.Background(), PullRequestInput{RepoID: "repo-1", PRNumber: "7"}, "pr-closed"); err != nil {
		t.Fatal(err)
	}
	// The release failed once, so the old lease is still on the row when the PR reopens.
	if _, err := database.Exec(`UPDATE gitops_pr_previews SET route_provider = 'proxy-b', route_hostname = 'old.example.com', route_status = 'release_pending' WHERE pr_number = '7'`); err != nil {
		t.Fatal(err)
	}
	fh.setReleaseErr(&hostnamesc.RefusalError{Message: "down"})
	before := len(fh.requests)
	p := openPreview(t, svc, "repo-1", "7", "feature/x")
	if len(fh.requests) != before {
		t.Fatal("a new hostname was requested while the old one could not be released")
	}
	fh.setReleaseErr(nil)
	if err := svc.TeardownPreview(context.Background(), p.ID, "manual", "u", ""); err != nil {
		t.Fatal(err)
	}
	if err := svc.ReapPreviews(context.Background()); err != nil {
		t.Fatal(err)
	}
	if host, _, _, _ := routeOf(t, database, p.ID); host != "" {
		t.Fatalf("lease still held: %q", host)
	}
	last := fh.releases[len(fh.releases)-1]
	if last.lease.Plugin != "proxy-b" && fh.released() < 2 {
		t.Fatalf("the old provider's lease was not the one released: %+v", fh.releases)
	}
}

func TestAReleaseNobodyCanMakeBecomesOrphaned(t *testing.T) {
	svc, database, fh := routedService(t, "proxy-a")
	p := openPreview(t, svc, "repo-1", "7", "feature/x")
	fh.setReleaseErr(&hostnamesc.RefusalError{Message: "forbidden"})
	svc.SetPermissionChecker(scriptedChecker{deny: func(user, _ string, perm rbac.Permission) bool {
		return user == "owner-1" && perm == rbac.PermEnvironmentsManage && fh.released() > 0
	}})
	if err := svc.TeardownPreview(context.Background(), p.ID, "manual", "u", ""); err != nil {
		t.Fatal(err)
	}
	if err := svc.ReapPreviews(context.Background()); err != nil {
		t.Logf("reaper: %v", err)
	}
	host, status, warning, _ := routeOf(t, database, p.ID)
	if host == "" || status != routeOrphaned || !strings.Contains(warning, "by hand") {
		t.Fatalf("host=%q status=%q warning=%q, want an orphaned lease the operator is told to remove", host, status, warning)
	}
	calls := fh.released()
	if err := svc.ReapPreviews(context.Background()); err != nil {
		t.Fatal(err)
	}
	if fh.released() != calls {
		t.Fatal("an orphaned lease kept being retried")
	}
}

// seedRoutedPreviews inserts n previews of pipe-1 that each hold a lease.
func seedRoutedPreviews(t *testing.T, database *sql.DB, n int) {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339)
	for i := 0; i < n; i++ {
		pr := strconv.Itoa(100 + i)
		if _, err := database.Exec(
			`INSERT INTO gitops_pr_previews (id, pipeline_id, repo_id, pr_number, source_branch, target_branch, commit_sha, status,
			        route_provider, route_environment_id, route_hostname, route_owner_user_id, route_status, opened_at, created_at, updated_at)
			 VALUES (?, 'pipe-1', 'repo-1', ?, 'b', 'main', 'sha', 'demolished', 'proxy-a', 'env-ingress', ?, 'owner-1', 'active', ?, ?, ?)`,
			"seed-"+pr, pr, "pr-"+pr+".preview.example.com", now, now, now); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDeletingAPipelineReleasesEveryRoutedPreviewNotJustTheFirstBatch(t *testing.T) {
	svc, database, fh := routedService(t, "proxy-a")
	seedRoutedPreviews(t, database, reapBatch+25)
	if err := svc.DeletePipeline(context.Background(), "pipe-1"); err != nil {
		t.Fatal(err)
	}
	if fh.released() != reapBatch+25 {
		t.Fatalf("released %d of %d routed previews", fh.released(), reapBatch+25)
	}
}

func TestAPipelineDeleteListsTheHostnamesItCouldNotRelease(t *testing.T) {
	svc, database, fh := routedService(t, "proxy-a")
	seedRoutedPreviews(t, database, 3)
	fh.setReleaseErr(&hostnamesc.RefusalError{Message: "proxy is down"})
	err := svc.DeletePipeline(context.Background(), "pipe-1")
	var held *ErrRoutesHeld
	if !errors.As(err, &held) || len(held.Hosts) != 3 || !strings.Contains(err.Error(), "pr-100.preview.example.com") {
		t.Fatalf("err = %v", err)
	}
	if n := countRows(t, database, `SELECT COUNT(*) FROM gitops_pr_previews`); n != 3 {
		t.Fatalf("rows = %d: the only record of the published hostnames was cascaded away", n)
	}
	// And over HTTP it is a conflict, not a generic failure.
	h := &Handler{app: testAppDeps(database), service: svc}
	r := chi.NewRouter()
	r.Delete("/pipelines/{id}", h.HandleDeletePipeline)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, asUser(httptest.NewRequest(http.MethodDelete, "/pipelines/pipe-1", nil)))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), string(ErrGitOpsRoutesHeld)) || !strings.Contains(rec.Body.String(), "pr-100.preview.example.com") {
		t.Fatalf("HTTP %d %s", rec.Code, rec.Body.String())
	}
}

func TestThePendingRouteStateIsRefreshedOnTheReaperTick(t *testing.T) {
	svc, database, fh := routedService(t, "proxy-a")
	p := openPreview(t, svc, "repo-1", "7", "feature/x")
	if _, err := database.Exec(`UPDATE gitops_pr_previews SET route_status = 'pending' WHERE id = ?`, p.ID); err != nil {
		t.Fatal(err)
	}
	fh.mu.Lock()
	fh.statusReply = hostnamesc.StatusActive
	fh.mu.Unlock()
	if err := svc.ReapPreviews(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, status, _, _ := routeOf(t, database, p.ID); status != hostnamesc.StatusActive {
		t.Fatalf("route status = %q, want it refreshed to active", status)
	}
}

func TestATargetThatCouldNameAnotherHostIsRefused(t *testing.T) {
	svc, _, _ := routedService(t, "")
	for _, bad := range []string{"{stack}.other.example", "{stack}/x", "{stack}:80", "web-{stack}", "{stack} x"} {
		in := routeInput("env-ingress")
		in.RouteTarget = ptr(bad)
		var cfg *ErrRouteConfig
		if err := saveRoute(svc, "owner-1", in); !errors.As(err, &cfg) || cfg.Reason != "target" {
			t.Errorf("target %q: %v", bad, err)
		}
	}
}

func TestAnAdminEditingAPortKeepsTheExistingOwner(t *testing.T) {
	svc, database, _ := routedService(t, "")
	svc.SetPermissionChecker(scriptedChecker{deny: func(user, _ string, perm rbac.Permission) bool {
		return user == "dev-1" && perm == rbac.PermRolesManage
	}})
	in := routeInput("env-ingress")
	in.OwnerUserID = ptr("dev-1")
	if err := saveRoute(svc, "admin-1", in); err != nil {
		t.Fatal(err)
	}
	edit := routeInput("env-ingress")
	edit.RoutePort = ptrInt(9090)
	edit.OwnerUserID = ptr("dev-1")
	if err := saveRoute(svc, "admin-1", edit); err != nil {
		t.Fatal(err)
	}
	var owner string
	if err := database.QueryRow(`SELECT preview_owner_user_id FROM gitops_pipelines WHERE id = 'pipe-1'`).Scan(&owner); err != nil || owner != "dev-1" {
		t.Fatalf("owner = %q, %v; an admin editing the port must not take the pipeline over", owner, err)
	}
}

func TestAMissingProviderBlocksAPipelineDeleteUntilTheWaitIsOver(t *testing.T) {
	svc, database, fh := routedService(t, "proxy-a")
	seedRoutedPreviews(t, database, 2)
	fh.setReleaseErr(hostnamesc.ErrUnavailable)
	err := svc.DeletePipeline(context.Background(), "pipe-1")
	var held *ErrRoutesHeld
	if !errors.As(err, &held) || len(held.Hosts) != 2 {
		t.Fatalf("a briefly missing provider let the delete through: %v", err)
	}
	if n := countRows(t, database, `SELECT COUNT(*) FROM gitops_pr_previews`); n != 2 {
		t.Fatalf("rows = %d", n)
	}
	old := time.Now().UTC().Add(-routeReleaseGrace - time.Hour).Format(time.RFC3339)
	if _, err := database.Exec(`UPDATE gitops_pr_previews SET closed_at = ?`, old); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeletePipeline(context.Background(), "pipe-1"); err != nil {
		t.Fatalf("past the wait the delete was still refused: %v", err)
	}
}
