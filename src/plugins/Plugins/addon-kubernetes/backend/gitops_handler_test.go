// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/core/requestid"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// permRBAC grants exactly the keys it holds.
type permRBAC struct {
	plugin.RBACHandle
	grants map[string]bool
}

func (f permRBAC) HasPermission(_, _, perm string) (bool, error) { return f.grants[perm], nil }

// actorAudit records both audit paths.
type actorAudit struct{ events []plugin.AuditEvent }

func (a *actorAudit) Emit(event string, fields map[string]any) error {
	a.events = append(a.events, plugin.AuditEvent{Action: event, Fields: fields})
	return nil
}

func (a *actorAudit) EmitEvent(ev plugin.AuditEvent) error {
	a.events = append(a.events, ev)
	return nil
}

// captureLogger keeps every log line and argument as text.
type captureLogger struct{ lines []string }

func (c *captureLogger) add(msg string, args ...any) {
	c.lines = append(c.lines, msg+" "+fmt.Sprint(args...))
}
func (c *captureLogger) Info(msg string, args ...any)  { c.add(msg, args...) }
func (c *captureLogger) Warn(msg string, args ...any)  { c.add(msg, args...) }
func (c *captureLogger) Error(msg string, args ...any) { c.add(msg, args...) }
func (c *captureLogger) Debug(msg string, args ...any) { c.add(msg, args...) }

// fakeArgoAPI records what the Argo CD path was asked to do.
type fakeArgoAPI struct {
	synced []string
	items  []argoManagedResource
	err    error
}

func (f *fakeArgoAPI) managedResources(context.Context, string, string) ([]argoManagedResource, error) {
	return f.items, f.err
}

func (f *fakeArgoAPI) sync(_ context.Context, namespace, name, revision string, revisions []string, prune bool) error {
	if len(revisions) > 0 {
		revision = strings.Join(revisions, ",")
	}
	f.synced = append(f.synced, fmt.Sprintf("%s/%s@%s prune=%v", namespace, name, revision, prune))
	return f.err
}

type gitopsHarness struct {
	h        http.Handler
	dyn      *dynamicfake.FakeDynamicClient
	audit    *actorAudit
	log      *captureLogger
	settings *argoSettingsStore
	argo     *fakeArgoAPI
	cluster  string
}

// newGitOpsHarness serves the real GitOps handlers as an authenticated caller holding grants.
func newGitOpsHarness(t *testing.T, grants []string, objects ...runtime.Object) *gitopsHarness {
	t.Helper()
	store := guardStore(t)
	ctx := context.Background()
	cluster, err := store.create(ctx, ClusterInput{Name: strp("prod"), ServerURL: strp("https://k8s.example"), BearerToken: strp("t")})
	if err != nil {
		t.Fatal(err)
	}
	settings := &argoSettingsStore{db: store.db, enc: fakeEncryption{}}
	if err := settings.ensureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	resources := append(append([]*metav1.APIResourceList{}, argoDiscovery...), fluxDiscovery...)
	svc, dyn, disc := fakeGitOps(t, resources, objects...)
	svc.clients = func(context.Context, string) (gitopsClient, string, error) {
		return gitopsClient{dyn: dyn, disc: disc}, cluster.ID, nil
	}
	granted := map[string]bool{}
	for _, g := range grants {
		granted[g] = true
	}
	audit, log, argo := &actorAudit{}, &captureLogger{}, &fakeArgoAPI{}
	p := &KubernetesPlugin{store: store}
	p.host.RBAC = permRBAC{grants: granted}
	p.host.Audit = audit
	p.host.Logger = log
	p.gitops = &gitopsRuntime{
		svc:      svc,
		settings: settings,
		resolve:  func(context.Context, string) (string, error) { return cluster.ID, nil },
		exists: func(ctx context.Context, id string) error {
			_, err := store.get(ctx, id)
			return err
		},
		newArgo: func(argoConnection) (argoAPIClient, error) { return argo, nil },
	}

	r := chi.NewRouter()
	r.Use(requestid.Middleware)
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "alice"})
			next.ServeHTTP(w, req.WithContext(response.WithDetail(ctx)))
		})
	})
	r.Get("/argo", p.handleArgoApplications)
	r.Get("/argo/{namespace}/{name}/diff", p.handleArgoDiff)
	r.Post("/argo/{namespace}/{name}/diff/reveal", p.handleArgoDiffReveal)
	r.Post("/argo/{namespace}/{name}/sync", p.handleArgoSync)
	r.Post("/argo/{namespace}/{name}/refresh", p.handleArgoRefresh)
	r.Get("/settings", p.handleArgoSettings)
	r.Put("/settings", p.handlePutArgoSettings)
	r.Delete("/settings", p.handleDeleteArgoSettings)
	r.Post("/flux/{kind}/{namespace}/{name}/{action}", func(w http.ResponseWriter, req *http.Request) {
		switch chi.URLParam(req, "action") {
		case "reconcile":
			p.handleFluxReconcile(w, req)
		case "suspend":
			p.handleFluxSuspend(w, req)
		default:
			p.handleFluxResume(w, req)
		}
	})
	return &gitopsHarness{h: r, dyn: dyn, audit: audit, log: log, settings: settings, argo: argo, cluster: cluster.ID}
}

func (g *gitopsHarness) call(t *testing.T, method, path string, body any) (*httptest.ResponseRecorder, apiEnvelope) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	rec := httptest.NewRecorder()
	g.h.ServeHTTP(rec, httptest.NewRequest(method, path, &buf))
	var env apiEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("%s %s: not an envelope: %v\n%s", method, path, err, rec.Body.String())
	}
	return rec, env
}

func (g *gitopsHarness) patches() int {
	n := 0
	for _, a := range g.dyn.Actions() {
		if a.GetVerb() == "patch" {
			n++
		}
	}
	return n
}

// TestArgoSyncPruneNeedsDelete: prune without kubernetes.delete is refused before anything
// reaches the cluster; with it, the sync is written and audited at warning.
func TestArgoSyncPruneNeedsDelete(t *testing.T) {
	denied := newGitOpsHarness(t, []string{permGitOpsManage}, argoApp("shop", nil))
	rec, env := denied.call(t, http.MethodPost, "/argo/argocd/shop/sync", map[string]any{"via": "kubernetes", "prune": true})
	if rec.Code != http.StatusForbidden || env.Code != codeGitOpsPruneForbidden {
		t.Fatalf("prune without delete = %d %q, want 403 %q", rec.Code, env.Code, codeGitOpsPruneForbidden)
	}
	if denied.patches() != 0 || len(denied.audit.events) != 0 {
		t.Errorf("a refused prune patched %d times and audited %d events", denied.patches(), len(denied.audit.events))
	}

	allowed := newGitOpsHarness(t, []string{permGitOpsManage, permDelete}, argoApp("shop", nil))
	rec, env = allowed.call(t, http.MethodPost, "/argo/argocd/shop/sync", map[string]any{"via": "kubernetes", "prune": true})
	if rec.Code != http.StatusOK || env.Code != msgArgoSynced {
		t.Fatalf("prune with delete = %d %q", rec.Code, env.Code)
	}
	if allowed.patches() != 1 {
		t.Errorf("patches = %d, want 1", allowed.patches())
	}
	if len(allowed.audit.events) != 1 {
		t.Fatalf("audit events = %d, want 1", len(allowed.audit.events))
	}
	ev := allowed.audit.events[0]
	if ev.Action != auditArgoSynced || ev.Severity != "warning" || ev.UserID != "u1" || ev.Fields["prune"] != true || ev.Fields["via"] != syncViaKubernetes {
		t.Errorf("audit = %+v", ev)
	}

	plain := newGitOpsHarness(t, []string{permGitOpsManage}, argoApp("shop", nil))
	if rec, _ := plain.call(t, http.MethodPost, "/argo/argocd/shop/sync", nil); rec.Code != http.StatusOK {
		t.Fatalf("a sync without prune = %d", rec.Code)
	}
	if plain.audit.events[0].Severity != "" {
		t.Errorf("a sync without prune is audited at %q", plain.audit.events[0].Severity)
	}
}

// TestArgoSyncPathChoice: without a token only the Kubernetes path exists; with one, the
// cluster default (or the operator's choice) sends the sync to Argo CD's API instead.
func TestArgoSyncPathChoice(t *testing.T) {
	g := newGitOpsHarness(t, []string{permGitOpsManage}, argoApp("shop", nil))
	rec, env := g.call(t, http.MethodPost, "/argo/argocd/shop/sync", map[string]any{"via": "argocd"})
	if rec.Code != http.StatusBadRequest || env.Code != codeArgoNotConfigured {
		t.Fatalf("argocd path without a token = %d %q", rec.Code, env.Code)
	}
	if g.patches() != 0 || len(g.argo.synced) != 0 {
		t.Error("a refused sync reached a cluster")
	}

	if _, err := g.settings.put(context.Background(), g.cluster, ArgoSettingsInput{
		ServerURL: strp("https://argocd.example"), APIToken: strp("tok"), DefaultSyncVia: strp(syncViaArgoCD),
	}); err != nil {
		t.Fatal(err)
	}
	if rec, _ := g.call(t, http.MethodPost, "/argo/argocd/shop/sync", map[string]any{"revision": "v2"}); rec.Code != http.StatusOK {
		t.Fatalf("default-path sync = %d", rec.Code)
	}
	if len(g.argo.synced) != 1 || g.argo.synced[0] != "argocd/shop@v2 prune=false" || g.patches() != 0 {
		t.Errorf("the default argocd path was not taken: api=%v patches=%d", g.argo.synced, g.patches())
	}
	if rec, _ := g.call(t, http.MethodPost, "/argo/argocd/shop/sync", map[string]any{"via": "kubernetes"}); rec.Code != http.StatusOK {
		t.Fatalf("explicit kubernetes sync = %d", rec.Code)
	}
	if g.patches() != 1 || len(g.argo.synced) != 1 {
		t.Errorf("the operator's kubernetes choice was not honoured: api=%v patches=%d", g.argo.synced, g.patches())
	}
	if rec, env := g.call(t, http.MethodPost, "/argo/argocd/shop/sync", map[string]any{"via": "ssh"}); rec.Code != http.StatusBadRequest || env.Code != codeGitOpsInvalidVia {
		t.Errorf("unknown via = %d %q", rec.Code, env.Code)
	}
}

// TestArgoSettingsTokenSealedAndWriteOnly: the token is stored sealed, never returned,
// never audited, and the URL must be https.
func TestArgoSettingsTokenSealedAndWriteOnly(t *testing.T) {
	g := newGitOpsHarness(t, nil)
	const token = "argo-token-SECRET-123"
	rec, env := g.call(t, http.MethodPut, "/settings", map[string]any{"serverUrl": "https://argocd.example/", "apiToken": token})
	if rec.Code != http.StatusOK {
		t.Fatalf("put = %d %q", rec.Code, env.Code)
	}
	if strings.Contains(rec.Body.String(), token) {
		t.Error("the PUT response carries the token")
	}
	rec, _ = g.call(t, http.MethodGet, "/settings", nil)
	if strings.Contains(rec.Body.String(), token) || !strings.Contains(rec.Body.String(), `"hasToken":true`) ||
		!strings.Contains(rec.Body.String(), `"serverUrl":"https://argocd.example"`) {
		t.Errorf("GET = %s", rec.Body.String())
	}
	raw, _, err := g.settings.row(context.Background(), g.cluster)
	if err != nil || raw.token != "enc:v1:"+token {
		t.Errorf("stored token = %q, want it sealed", raw.token)
	}
	for _, ev := range g.audit.events {
		if strings.Contains(fmt.Sprint(ev.Fields), token) {
			t.Errorf("the audit row carries the token: %+v", ev)
		}
	}

	for name, body := range map[string]map[string]any{
		"http url":         {"serverUrl": "http://argocd.example"},
		"credentials":      {"serverUrl": "https://user:pw@argocd.example"},
		"argocd, no token": {"apiToken": "", "defaultSyncVia": "argocd"},
		"bad CA":           {"caCert": "not a certificate"},
	} {
		if rec, env := g.call(t, http.MethodPut, "/settings", body); rec.Code != http.StatusBadRequest || env.Code != codeArgoSettingsInvalid {
			t.Errorf("%s: %d %q, want 400 %q", name, rec.Code, env.Code, codeArgoSettingsInvalid)
		}
	}

	if rec, _ := g.call(t, http.MethodDelete, "/settings", nil); rec.Code != http.StatusOK {
		t.Fatalf("delete = %d", rec.Code)
	}
	if _, found, _ := g.settings.row(context.Background(), g.cluster); found {
		t.Error("delete left the connection behind")
	}
}

// TestFluxActionsAuditedAndAllowListed: suspend is audited at warning, reconcile is not,
// and an unknown kind is refused with no call to the cluster.
func TestFluxActionsAuditedAndAllowListed(t *testing.T) {
	g := newGitOpsHarness(t, []string{permGitOpsManage}, kustomization("apps", "main@sha1:aaaa", "True", false))
	if rec, env := g.call(t, http.MethodPost, "/flux/secrets/flux-system/apps/suspend", nil); rec.Code != http.StatusBadRequest || env.Code != codeGitOpsInvalidKind {
		t.Fatalf("unknown kind = %d %q", rec.Code, env.Code)
	}
	if g.patches() != 0 {
		t.Fatal("an unknown kind reached the cluster")
	}
	if rec, env := g.call(t, http.MethodPost, "/flux/kustomizations/flux-system/apps/suspend", nil); rec.Code != http.StatusOK || env.Code != msgFluxSuspended {
		t.Fatalf("suspend = %d %q", rec.Code, env.Code)
	}
	if rec, _ := g.call(t, http.MethodPost, "/flux/kustomizations/flux-system/apps/reconcile", nil); rec.Code != http.StatusOK {
		t.Fatalf("reconcile = %d", rec.Code)
	}
	if len(g.audit.events) != 2 {
		t.Fatalf("audit events = %d, want 2", len(g.audit.events))
	}
	if ev := g.audit.events[0]; ev.Action != auditFluxSuspended || ev.Severity != "warning" {
		t.Errorf("suspend audit = %+v", ev)
	}
	if ev := g.audit.events[1]; ev.Action != auditFluxReconciled || ev.Severity != "" {
		t.Errorf("reconcile audit = %+v", ev)
	}
}

// TestArgoDiffWithoutTokenIsResourceLevelOnly: no token means available:false, not an error.
func TestArgoDiffWithoutTokenIsResourceLevelOnly(t *testing.T) {
	g := newGitOpsHarness(t, nil)
	rec, _ := g.call(t, http.MethodGet, "/argo/argocd/shop/diff", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"available":false`) {
		t.Errorf("diff without a token = %d %s", rec.Code, rec.Body.String())
	}
}

// TestArgoTokenNeverLoggedOrReturned: an Argo CD failure on the diff path writes neither
// the token into a log line nor into the response.
func TestArgoTokenNeverLoggedOrReturned(t *testing.T) {
	g := newGitOpsHarness(t, nil)
	const token = "argo-token-SECRET-456"
	if _, err := g.settings.put(context.Background(), g.cluster, ArgoSettingsInput{
		ServerURL: strp("https://argocd.example"), APIToken: strp(token),
	}); err != nil {
		t.Fatal(err)
	}
	g.argo.err = &argoRefusedError{Status: 400, Message: "permission denied"}
	rec, env := g.call(t, http.MethodGet, "/argo/argocd/shop/diff", nil)
	if rec.Code != http.StatusConflict || env.Code != codeArgoRefused {
		t.Fatalf("refused diff = %d %q", rec.Code, env.Code)
	}
	if strings.Contains(rec.Body.String(), token) {
		t.Error("the response carries the token")
	}
	if len(g.log.lines) == 0 {
		t.Fatal("the failure was not logged")
	}
	for _, line := range g.log.lines {
		if strings.Contains(line, token) {
			t.Errorf("a log line carries the token: %s", line)
		}
	}
}
