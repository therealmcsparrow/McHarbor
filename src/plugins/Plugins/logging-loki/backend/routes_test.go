// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/plugin/services"
)

type sqlDB struct{ db *sql.DB }

func (s sqlDB) Exec(ctx context.Context, q string, args ...any) (int64, error) {
	res, err := s.db.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s sqlDB) Query(ctx context.Context, q string, args ...any) (services.Rows, error) {
	return s.db.QueryContext(ctx, q, args...)
}

func (s sqlDB) KV() services.KVStore { return nil }

// fakeEngine records what the service asks of Docker.
type fakeEngine struct {
	runs     []containerSpec
	files    map[string]string
	restarts []string
	removed  []string
}

func (f *fakeEngine) EnsureNetwork(context.Context, string, string, bool) error { return nil }
func (f *fakeEngine) EnsureVolume(context.Context, string, string) error        { return nil }
func (f *fakeEngine) Run(_ context.Context, _ string, spec containerSpec) (string, error) {
	f.runs = append(f.runs, spec)
	for _, file := range spec.Files {
		f.files[spec.Name+":"+file.Path] = string(file.Body)
	}
	return "id-" + spec.Name, nil
}
func (f *fakeEngine) WriteFile(_ context.Context, _, name string, file fileSpec) error {
	f.files[name+":"+file.Path] = string(file.Body)
	return nil
}
func (f *fakeEngine) Restart(_ context.Context, _, name string) error {
	f.restarts = append(f.restarts, name)
	return nil
}
func (f *fakeEngine) Remove(_ context.Context, _ string, containers, _, _ []string) error {
	f.removed = append(f.removed, containers...)
	return nil
}

// fakeLoki records the target and query each read carried.
type fakeLoki struct {
	tenants []string
	queries []string
	auths   []lokiAuth
	targets []lokiTarget
	lines   []logLine
}

func (f *fakeLoki) queryRange(_ context.Context, t lokiTarget, logql string, _, _ time.Time, limit int) ([]logLine, error) {
	f.tenants, f.queries, f.auths, f.targets = append(f.tenants, t.Tenant), append(f.queries, logql), append(f.auths, t.Auth), append(f.targets, t)
	if len(f.lines) > limit {
		return f.lines[:limit], nil
	}
	return f.lines, nil
}
func (f *fakeLoki) labelValues(_ context.Context, t lokiTarget, _, sel string, _, _ time.Time) ([]string, error) {
	f.tenants, f.queries = append(f.tenants, t.Tenant), append(f.queries, sel)
	return []string{"web"}, nil
}
func (f *fakeLoki) probe(context.Context, lokiTarget) error { return nil }

// fakeVault answers one secret by name, as the host's vault view does for a permitted user.
type fakeVault struct{ values map[string]string }

func (f fakeVault) Available() bool { return true }
func (f fakeVault) Resolve(_ context.Context, _, _, name, _, _, _ string) (string, error) {
	return f.values[name], nil
}
func (f fakeVault) Release(context.Context, string) error { return nil }

// plainSealer marks sealed values, so a test can tell a sealed column from a raw token.
type plainSealer struct{}

func (plainSealer) EncryptString(p string) (string, error) { return "sealed:" + p, nil }
func (plainSealer) DecryptString(c string) (string, error) {
	return strings.TrimPrefix(c, "sealed:"), nil
}

// allowAll grants every key except those listed as "env/key" in deny.
type allowAll struct{ deny map[string]bool }

func (a allowAll) HasPermission(_, env, perm string) (bool, error) { return !a.deny[env+"/"+perm], nil }

type fakeAudit struct{ events []map[string]any }

func (f *fakeAudit) Emit(event string, fields map[string]any) error {
	copied := map[string]any{"event": event}
	for k, v := range fields {
		copied[k] = v
	}
	f.events = append(f.events, copied)
	return nil
}

type chiRegistry struct{ r chi.Router }

func (c chiRegistry) Public(m, p string, h http.HandlerFunc)    { c.r.MethodFunc(m, p, h) }
func (c chiRegistry) Auth(m, p string, h http.HandlerFunc)      { c.r.MethodFunc(m, p, h) }
func (c chiRegistry) Protected(m, p string, h http.HandlerFunc) { c.r.MethodFunc(m, p, h) }

type rig struct {
	sql   *sql.DB
	eng   *fakeEngine
	loki  *fakeLoki
	audit *fakeAudit
	perms allowAll
	svc   *Service
	mux   http.Handler
}

// connectSecret is the connected Loki's credential in the fake vault; it must only ever reach
// the gateway's configuration and McHarbor's own reads.
const connectSecret = "upstream-secret-XYZ.987"

func newRig(t *testing.T) *rig {
	t.Helper()
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Log(err)
		}
	})
	ddl, err := os.ReadFile("../migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(string(ddl)); err != nil {
		t.Fatal(err)
	}
	g := &rig{sql: conn, eng: &fakeEngine{files: map[string]string{}}, loki: &fakeLoki{}, audit: &fakeAudit{}}
	g.perms = allowAll{deny: map[string]bool{}}
	g.svc = &Service{db: &db{h: sqlDB{conn}}, eng: g.eng, loki: g.loki, seal: plainSealer{}, perms: g.perms,
		vault: fakeVault{values: map[string]string{"loki-cred": connectSecret}}}
	p := &LokiPlugin{manifest: manifest, handler: &Handler{}}
	p.handler.attach(g.svc, nil, g.audit)
	r := chi.NewRouter()
	if err := p.RegisterRoutes(chiRegistry{r}); err != nil {
		t.Fatal(err)
	}
	g.mux = r
	return g
}

func (g *rig) call(t *testing.T, method, target string, body any) (int, map[string]any) {
	t.Helper()
	var raw []byte
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, target, bytes.NewReader(raw))
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "ops"}))
	rec := httptest.NewRecorder()
	g.mux.ServeHTTP(rec, req)
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s %s answered %q", method, target, rec.Body.String())
	}
	return rec.Code, out
}

func (g *rig) deployStore(t *testing.T) {
	t.Helper()
	if code, out := g.call(t, http.MethodPost, "/api/loki/store?env=store1", DeployInput{URL: "https://10.0.0.5:3100"}); code != http.StatusOK {
		t.Fatalf("deploy store: %d %v", code, out)
	}
}

// TestManifestRouteAuditsWithoutTheToken: both manifest routes emit the declared warning event
// for the right environment, and the token is in the response but never in the audit fields.
func TestManifestRouteAuditsWithoutTheToken(t *testing.T) {
	g := newRig(t)
	g.deployStore(t)
	if code, out := g.call(t, http.MethodPost, "/api/loki/shippers/k8s1?env=k8s1", ShipperInput{Kind: ShipperKubernetes, Target: "cluster-1"}); code != http.StatusOK {
		t.Fatalf("deploy k8s shipper: %d %v", code, out)
	}
	sh, err := g.svc.db.shipper(context.Background(), "k8s1")
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(sh.pushTokenSealed, "sealed:")
	if token == "" || !reToken.MatchString(token) {
		t.Fatalf("the push token was not stored sealed: %q", sh.pushTokenSealed)
	}
	for _, path := range []string{"/api/loki/shippers/k8s1/manifest?env=k8s1", "/api/loki/kubernetes-manifest?env=k8s1"} {
		g.audit.events = nil
		code, out := g.call(t, http.MethodGet, path, nil)
		if code != http.StatusOK {
			t.Fatalf("%s: %d %v", path, code, out)
		}
		data := out["data"].(map[string]any)
		if !strings.Contains(data["manifest"].(string), token) || data["target"] != "cluster-1" {
			t.Fatalf("%s: manifest without the token or target: %v", path, data["target"])
		}
		if len(g.audit.events) != 1 {
			t.Fatalf("%s: want one audit event, got %v", path, g.audit.events)
		}
		ev := g.audit.events[0]
		if ev["event"] != "plugin.loki.shipper.manifest_issued" || ev["severity"] != "warning" || ev["environment_id"] != "k8s1" || ev["user_id"] != "u1" {
			t.Fatalf("%s: audit = %v", path, ev)
		}
		raw, err := json.Marshal(ev)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), token) {
			t.Fatalf("%s: the push token reached the audit log", path)
		}
	}
}

// TestPathEnvironmentMustMatchTheCheckedOne: the host checks a route's key against ?env=, so a
// path naming another environment is refused before anything happens.
func TestPathEnvironmentMustMatchTheCheckedOne(t *testing.T) {
	g := newRig(t)
	g.deployStore(t)
	for _, c := range []struct{ method, path string }{
		{http.MethodPost, "/api/loki/shippers/envb?env=enva"},
		{http.MethodDelete, "/api/loki/shippers/envb?env=enva"},
		{http.MethodGet, "/api/loki/shippers/envb/manifest?env=enva"},
		{http.MethodPut, "/api/loki/tenants/envb?env=enva"},
	} {
		var body any
		if c.method == http.MethodPost {
			body = ShipperInput{Kind: ShipperDocker}
		}
		if c.method == http.MethodPut {
			body = Tenant{RetentionDays: 10, IngestRateMB: 4}
		}
		code, out := g.call(t, c.method, c.path, body)
		if code != http.StatusBadRequest || out["code"] != string(codeEnvMismatch) {
			t.Errorf("%s %s: %d %v", c.method, c.path, code, out)
		}
	}
	if _, err := g.svc.db.shipper(context.Background(), "envb"); err != ErrNoShipper {
		t.Fatal("a refused request still created a shipper")
	}
}

// TestQueryIsPinnedToTheRequestEnvironment: the tenant and the environment matcher come from
// ?env=, and the read token is the store's own, whatever the body says.
func TestQueryIsPinnedToTheRequestEnvironment(t *testing.T) {
	g := newRig(t)
	g.deployStore(t)
	now := time.Now().UTC()
	body := map[string]any{"start": now.Add(-time.Hour), "end": now, "labels": map[string]string{"container": "web"}, "text": "boom", "mode": "contains"}
	code, out := g.call(t, http.MethodPost, "/api/loki/query?env=enva", body)
	if code != http.StatusOK {
		t.Fatalf("query: %d %v", code, out)
	}
	if g.loki.tenants[0] != "enva" || !strings.HasPrefix(g.loki.queries[0], `{mcharbor_environment="enva", container="web"}`) {
		t.Fatalf("query ran as tenant %q with %q", g.loki.tenants[0], g.loki.queries[0])
	}
	if g.loki.auths[0].Kind != AuthBearer || g.loki.auths[0].Secret == "" || strings.HasPrefix(g.loki.auths[0].Secret, "sealed:") {
		t.Fatal("the query must carry the unsealed read token")
	}
	body["labels"] = map[string]string{envLabel: "envb"}
	if code, out := g.call(t, http.MethodPost, "/api/loki/query?env=enva", body); code != http.StatusBadRequest {
		t.Fatalf("a body naming the environment label must be refused: %d %v", code, out)
	}
	ev := g.audit.events[len(g.audit.events)-1]
	if ev["event"] != "plugin.loki.query.run" || ev["environment_id"] != "enva" {
		t.Fatalf("query audit = %v", ev)
	}
	view, err := g.svc.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "sealed:") || strings.Contains(string(raw), g.loki.auths[0].Secret) {
		t.Fatal("the store status leaks the read token")
	}
}

// TestRetentionRouteBoundsAndOverrides: out-of-bounds retention is refused, an accepted one is
// written to Loki's overrides file, and a connected store's retention is read-only.
func TestRetentionRouteBoundsAndOverrides(t *testing.T) {
	g := newRig(t)
	g.deployStore(t)
	if code, out := g.call(t, http.MethodPut, "/api/loki/tenants/enva?env=enva", Tenant{RetentionDays: 401, IngestRateMB: 4}); code != http.StatusBadRequest || out["code"] != string(codeRetentionBounds) {
		t.Fatalf("401 days: %d %v", code, out)
	}
	if code, out := g.call(t, http.MethodPut, "/api/loki/tenants/enva?env=enva", Tenant{RetentionDays: 14, IngestRateMB: 8}); code != http.StatusOK {
		t.Fatalf("14 days: %d %v", code, out)
	}
	if got := g.eng.files[nameLoki+":"+lokiOverridesPath]; !strings.Contains(got, "enva:") || !strings.Contains(got, "retention_period: 336h") {
		t.Fatalf("overrides file = %q", got)
	}
	ev := g.audit.events[len(g.audit.events)-1]
	if ev["event"] != "plugin.loki.retention.changed" || ev["retention_days"] != 14 {
		t.Fatalf("retention audit = %v", ev)
	}
	c := newRig(t)
	if _, err := c.svc.ConnectStore(context.Background(), "u1", "enva", ConnectInput{URL: "https://10.0.0.9:3100", UpstreamURL: "http://10.0.0.8:3100", AuthKind: AuthNone, TenantMode: TenantSingle}); err != nil {
		t.Fatal(err)
	}
	if code, out := c.call(t, http.MethodPut, "/api/loki/tenants/enva?env=enva", Tenant{RetentionDays: 14, IngestRateMB: 8}); code != http.StatusConflict || out["code"] != string(codeRetentionRO) {
		t.Fatalf("connected retention: %d %v", code, out)
	}
}

// TestShipperTokensAreRotatedAndRevoked: a redeploy issues a new push token, the gateway file
// carries exactly the live tokens, and removing a shipper revokes its token.
func TestShipperTokensAreRotatedAndRevoked(t *testing.T) {
	g := newRig(t)
	g.deployStore(t)
	gw := nameGateway + ":" + gatewayConfPath
	tokenOf := func(env string) string {
		sh, err := g.svc.db.shipper(context.Background(), env)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimPrefix(sh.pushTokenSealed, "sealed:")
	}
	if code, out := g.call(t, http.MethodPost, "/api/loki/shippers/enva?env=enva", ShipperInput{Kind: ShipperDocker}); code != http.StatusOK {
		t.Fatalf("deploy: %d %v", code, out)
	}
	first := tokenOf("enva")
	if !strings.Contains(g.eng.files[gw], `"Bearer `+first+`" "enva";`) {
		t.Fatal("the gateway does not accept the new push token for its tenant")
	}
	if !strings.Contains(g.eng.files[nameAlloy+":"+alloyConfigPath], first) {
		t.Fatal("the shipper was not given its push token")
	}
	if code, out := g.call(t, http.MethodPost, "/api/loki/shippers/enva?env=enva", ShipperInput{Kind: ShipperDocker}); code != http.StatusOK {
		t.Fatalf("redeploy: %d %v", code, out)
	}
	second := tokenOf("enva")
	if second == first || strings.Contains(g.eng.files[gw], first) || !strings.Contains(g.eng.files[gw], second) {
		t.Fatal("a redeploy must rotate the push token")
	}
	if code, out := g.call(t, http.MethodDelete, "/api/loki/store?env=store1", nil); code != http.StatusConflict || out["code"] != string(codeShippersExist) {
		t.Fatalf("removing the store with a shipper: %d %v", code, out)
	}
	if code, out := g.call(t, http.MethodDelete, "/api/loki/shippers/enva?env=enva", nil); code != http.StatusOK {
		t.Fatalf("remove shipper: %d %v", code, out)
	}
	if strings.Contains(g.eng.files[gw], second) {
		t.Fatal("a removed shipper's token still works at the gateway")
	}
	if code, out := g.call(t, http.MethodDelete, "/api/loki/store?env=store1", nil); code != http.StatusOK {
		t.Fatalf("remove store: %d %v", code, out)
	}
}

// TestConnectModeKeepsTheCredentialInTheGateway: the connected Loki's credential is written into
// the gateway's configuration and used by McHarbor's own reads, and appears in no shipper
// config, no manifest, no API answer and no audit record. Shippers get push tokens only.
func TestConnectModeKeepsTheCredentialInTheGateway(t *testing.T) {
	g := newRig(t)
	code, out := g.call(t, http.MethodPost, "/api/loki/store/connect?env=gw1", ConnectInput{
		URL: "https://10.0.0.9:3100", UpstreamURL: "https://loki.example.com", AuthKind: AuthBearer, AuthSecret: "loki-cred", TenantMode: TenantPerEnvironment,
	})
	if code != http.StatusOK {
		t.Fatalf("connect: %d %v", code, out)
	}
	if !strings.Contains(g.eng.files[nameGateway+":"+gatewayConfPath], "Bearer "+connectSecret) {
		t.Fatal("the gateway must forward pushes with the connected credential")
	}
	if code, out := g.call(t, http.MethodPost, "/api/loki/shippers/enva?env=enva", ShipperInput{Kind: ShipperDocker}); code != http.StatusOK {
		t.Fatalf("docker shipper: %d %v", code, out)
	}
	if code, out := g.call(t, http.MethodPost, "/api/loki/shippers/envk?env=envk", ShipperInput{Kind: ShipperKubernetes, Target: "c1"}); code != http.StatusOK {
		t.Fatalf("k8s shipper: %d %v", code, out)
	}
	alloy := g.eng.files[nameAlloy+":"+alloyConfigPath]
	sh, err := g.svc.db.shipper(context.Background(), "enva")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(alloy, connectSecret) || !strings.Contains(alloy, strings.TrimPrefix(sh.pushTokenSealed, "sealed:")) {
		t.Fatal("a Docker shipper must hold its push token and never the connected credential")
	}
	code, out = g.call(t, http.MethodGet, "/api/loki/shippers/envk/manifest?env=envk", nil)
	if code != http.StatusOK || strings.Contains(out["data"].(map[string]any)["manifest"].(string), connectSecret) {
		t.Fatalf("the manifest must not carry the connected credential: %d", code)
	}
	_, status := g.call(t, http.MethodGet, "/api/loki/store?env=gw1", nil)
	now := time.Now().UTC()
	if code, out := g.call(t, http.MethodPost, "/api/loki/query?env=enva", map[string]any{"start": now.Add(-time.Hour), "end": now}); code != http.StatusOK {
		t.Fatalf("query: %d %v", code, out)
	}
	if tg := g.loki.targets[0]; tg.Base != "https://loki.example.com" || tg.Auth.Secret != connectSecret || tg.Tenant != "enva" {
		t.Fatalf("McHarbor must read the connected Loki directly with its credential: %+v", tg)
	}
	raw, err := json.Marshal([]any{status, g.audit.events})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), connectSecret) {
		t.Fatal("the connected credential reached an API answer or the audit log")
	}
}

// TestSharedTenantNeedsAnAcknowledgement: in a single-tenant connected store the first
// environment ships freely; a second needs an explicit acknowledgement, which is recorded and
// audited; queries say the store is shared. A per-environment store needs none.
func TestSharedTenantNeedsAnAcknowledgement(t *testing.T) {
	g := newRig(t)
	if code, out := g.call(t, http.MethodPost, "/api/loki/store/connect?env=gw1", ConnectInput{
		URL: "https://10.0.0.9:3100", UpstreamURL: "http://10.0.0.8:3100", AuthKind: AuthNone, TenantMode: TenantSingle,
	}); code != http.StatusOK {
		t.Fatalf("connect: %d %v", code, out)
	}
	if code, out := g.call(t, http.MethodPost, "/api/loki/shippers/enva?env=enva", ShipperInput{Kind: ShipperDocker}); code != http.StatusOK {
		t.Fatalf("the first environment needs no acknowledgement: %d %v", code, out)
	}
	if code, out := g.call(t, http.MethodPost, "/api/loki/shippers/envb?env=envb", ShipperInput{Kind: ShipperDocker}); code != http.StatusConflict || out["code"] != string(codeSharedAck) {
		t.Fatalf("a second environment without acknowledgement: %d %v", code, out)
	}
	if _, err := g.svc.db.shipper(context.Background(), "envb"); err != ErrNoShipper {
		t.Fatal("a refused shipper must not be recorded")
	}
	if code, out := g.call(t, http.MethodPost, "/api/loki/shippers/envb?env=envb", ShipperInput{Kind: ShipperDocker, AcknowledgeSharedTenant: true}); code != http.StatusOK {
		t.Fatalf("acknowledged: %d %v", code, out)
	}
	sh, err := g.svc.db.shipper(context.Background(), "envb")
	if err != nil || sh.SharedAckBy != "u1" || sh.SharedAckAt == "" {
		t.Fatalf("the acknowledgement must be stored: %+v %v", sh, err)
	}
	ev := g.audit.events[len(g.audit.events)-1]
	if ev["event"] != "plugin.loki.shipper.deployed" || ev["shared_tenant_acknowledged"] != true || ev["shared_ack_by"] != "u1" {
		t.Fatalf("the acknowledgement must be audited: %v", ev)
	}
	if code, out := g.call(t, http.MethodPost, "/api/loki/shippers/envb?env=envb", ShipperInput{Kind: ShipperDocker}); code != http.StatusOK {
		t.Fatalf("a redeploy keeps its environment's acknowledgement: %d %v", code, out)
	}
	_, status := g.call(t, http.MethodGet, "/api/loki/store?env=gw1", nil)
	if status["data"].(map[string]any)["sharedTenant"] != true {
		t.Fatal("the store must say it is shared")
	}
	now := time.Now().UTC()
	_, page := g.call(t, http.MethodPost, "/api/loki/query?env=enva", map[string]any{"start": now.Add(-time.Hour), "end": now})
	if page["data"].(map[string]any)["shared"] != true {
		t.Fatalf("a query on a shared store must say so: %v", page)
	}

	d := newRig(t)
	d.deployStore(t)
	for _, env := range []string{"enva", "envb"} {
		if code, out := d.call(t, http.MethodPost, "/api/loki/shippers/"+env+"?env="+env, ShipperInput{Kind: ShipperDocker}); code != http.StatusOK {
			t.Fatalf("deploy-mode tenants are isolated and need no acknowledgement: %d %v", code, out)
		}
	}
	_, page = d.call(t, http.MethodPost, "/api/loki/query?env=enva", map[string]any{"start": now.Add(-time.Hour), "end": now})
	if _, shared := page["data"].(map[string]any)["shared"]; shared {
		t.Fatal("an isolated store must not be marked shared")
	}
}

// TestStoreIsPinnedToItsEnvironment: the store is managed from the environment it runs on, by
// someone who may manage containers there.
func TestStoreIsPinnedToItsEnvironment(t *testing.T) {
	g := newRig(t)
	g.deployStore(t)
	if code, out := g.call(t, http.MethodDelete, "/api/loki/store?env=other", nil); code != http.StatusConflict || out["code"] != string(codeStoreEnv) {
		t.Fatalf("removing from another environment: %d %v", code, out)
	}
	d := newRig(t)
	d.perms.deny["store1/"+permContainersManage] = true
	if code, out := d.call(t, http.MethodPost, "/api/loki/store?env=store1", DeployInput{URL: "https://10.0.0.5:3100"}); code != http.StatusForbidden || out["code"] != string(codeContainersPerm) {
		t.Fatalf("deploying without containers.manage: %d %v", code, out)
	}
	if code, out := d.call(t, http.MethodPost, "/api/loki/store/connect?env=store1", ConnectInput{URL: "https://10.0.0.5:3100", UpstreamURL: "https://l.example.com", AuthKind: AuthNone, TenantMode: TenantSingle}); code != http.StatusForbidden {
		t.Fatalf("connecting without containers.manage: %d %v", code, out)
	}
	if code, out := d.call(t, http.MethodPost, "/api/loki/store?env=store1", DeployInput{URL: "http://10.0.0.5:3100"}); code != http.StatusForbidden && code != http.StatusBadRequest {
		t.Fatalf("plain http gateway: %d %v", code, out)
	}
}

// TestShippersListsOnlyViewableEnvironments: the list spans environments, so each row is held to
// the requester's loki.view there, not only on the selected environment.
func TestShippersListsOnlyViewableEnvironments(t *testing.T) {
	g := newRig(t)
	g.deployStore(t)
	for _, env := range []string{"enva", "envb"} {
		if code, out := g.call(t, http.MethodPost, "/api/loki/shippers/"+env+"?env="+env, ShipperInput{Kind: ShipperDocker}); code != http.StatusOK {
			t.Fatalf("deploy %s: %d %v", env, code, out)
		}
	}
	g.perms.deny["envb/"+permLokiView] = true
	_, out := g.call(t, http.MethodGet, "/api/loki/shippers?env=enva", nil)
	rows := out["data"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["environmentId"] != "enva" {
		t.Fatalf("want only enva, got %v", rows)
	}
}

// TestGatewayCertificateIsPinned: the store reports the certificate's fingerprint, the gateway
// gets the certificate and key, and McHarbor reads through the gateway trusting only it.
func TestGatewayCertificateIsPinned(t *testing.T) {
	g := newRig(t)
	g.deployStore(t)
	_, out := g.call(t, http.MethodGet, "/api/loki/store?env=store1", nil)
	fp, _ := out["data"].(map[string]any)["tlsFingerprint"].(string)
	if len(strings.Split(fp, ":")) != 32 {
		t.Fatalf("fingerprint = %q", fp)
	}
	cert := g.eng.files[nameGateway+":"+gatewayCertPath]
	if certFingerprint(cert) != fp || !strings.Contains(g.eng.files[nameGateway+":"+gatewayKeyPath], "PRIVATE KEY") {
		t.Fatal("the gateway must get the pinned certificate and its key")
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "PRIVATE KEY") {
		t.Fatal("the key reached the API")
	}
	now := time.Now().UTC()
	g.call(t, http.MethodPost, "/api/loki/query?env=enva", map[string]any{"start": now.Add(-time.Hour), "end": now})
	if tg := g.loki.targets[0]; tg.CAPEM != cert || tg.Base != "https://10.0.0.5:3100" {
		t.Fatalf("reads must go through the gateway trusting its certificate only: %+v", tg.Base)
	}
}
