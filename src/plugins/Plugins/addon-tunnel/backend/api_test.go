// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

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

// fakeEngine records what the service asks Docker to do.
type fakeEngine struct {
	deployed  []ContainerSpec
	deployErr error
	files     []FileSpec
	connected []string
	connectEr map[string]error
	removed   []string
	managed   []managedContainer
	state     string
	// containers is what Docker lists in the environment; the default has plain containers, a
	// compose stack "shop" on shop_default, and another stack "other" on other_default.
	containers []containerInfo
	listErr    error
}

func plain(name string, ports ...int) containerInfo {
	return containerInfo{Names: []string{"/" + name}, Networks: []string{"bridge"}, Ports: ports}
}

func composeContainer(project, service string, ports ...int) containerInfo {
	return containerInfo{
		Names:    []string{"/" + project + "-" + service + "-1"},
		Labels:   map[string]string{composeProjectLabel: project, composeServiceLabel: service},
		Networks: []string{project + "_default"},
		Ports:    ports,
		// What Docker reports for a compose container on its project network: the service name and the short id.
		Aliases: map[string][]string{project + "_default": {service, "0123456789ab"}},
	}
}

func defaultContainers() []containerInfo {
	out := []containerInfo{plain("web", 8080), plain("api"), plain("admin"), plain("extra"), plain("db"),
		{Names: []string{"/mcharbor-tunnel-abcdef012345"}, Labels: map[string]string{managedLabel: "true"}, Networks: []string{"bridge"}}}
	for _, svc := range []string{"web", "api", "admin", "extra"} {
		out = append(out, composeContainer("shop", svc, 80))
	}
	return append(out, composeContainer("other", "db", 5432))
}

func (f *fakeEngine) Containers(context.Context, string) ([]containerInfo, error) {
	return f.containers, f.listErr
}

func (f *fakeEngine) Deploy(_ context.Context, _ string, spec ContainerSpec) error {
	if f.deployErr != nil {
		return f.deployErr
	}
	f.deployed = append(f.deployed, spec)
	return nil
}
func (f *fakeEngine) State(context.Context, string, string) (string, error) { return f.state, nil }
func (f *fakeEngine) PutFile(_ context.Context, _, _ string, file FileSpec) error {
	f.files = append(f.files, file)
	return nil
}
func (f *fakeEngine) Connect(_ context.Context, _, _ string, targets []string) map[string]error {
	f.connected = append(f.connected, targets...)
	return f.connectEr
}
func (f *fakeEngine) Remove(_ context.Context, _ string, t Tunnel) error {
	f.removed = append(f.removed, t.containerName())
	return nil
}
func (f *fakeEngine) Managed(context.Context, string) ([]managedContainer, error) {
	return f.managed, nil
}

// fakeProvider is the Cloudflare API as the service sees it.
type fakeProvider struct {
	token     string
	exposed   map[string]string
	unexposed []string
	markers   []string
	switched  []string
	withdrawn [][3]string
	checkErr  error
	exposeErr error
	unexpErr  error
}

func (f *fakeProvider) Check(context.Context, cfScope) error { return f.checkErr }

// SetService records the rule switch, and only applies it to a rule that is still what the caller expects.
func (f *fakeProvider) SetService(_ context.Context, _ cfScope, host, from, to string) error {
	if f.exposed[host] == from {
		f.exposed[host] = to
		f.switched = append(f.switched, host+" "+from+" -> "+to)
	}
	return nil
}

func (f *fakeProvider) Expose(_ context.Context, _ cfScope, host, svc, marker string) (string, error) {
	if f.exposeErr != nil {
		return "", f.exposeErr
	}
	f.exposed[host] = svc
	f.markers = append(f.markers, marker)
	return "rec-" + host, nil
}
func (f *fakeProvider) Unexpose(_ context.Context, _ cfScope, host, svc, recordID, marker string) error {
	if f.unexpErr != nil {
		return f.unexpErr
	}
	f.unexposed = append(f.unexposed, host)
	f.withdrawn = append(f.withdrawn, [3]string{svc, recordID, marker})
	return nil
}

type secretErr struct{ code string }

func (e secretErr) Error() string      { return "secret " + e.code }
func (e secretErr) SecretCode() string { return e.code }

type fakeVault struct {
	values   map[string]string
	released []string
}

func (v *fakeVault) Available() bool { return true }
func (v *fakeVault) Resolve(_ context.Context, _, _, name, _, _, _ string) (string, error) {
	if val, ok := v.values[name]; ok {
		return val, nil
	}
	return "", secretErr{"not_found"}
}
func (v *fakeVault) Release(_ context.Context, id string) error {
	v.released = append(v.released, id)
	return nil
}

type fakeRBAC struct{ reveal, manage bool }

func (f fakeRBAC) HasPermission(_, _, perm string) (bool, error) {
	switch perm {
	case permSecretsReveal:
		return f.reveal, nil
	case permContainersManage:
		return f.manage, nil
	}
	return false, nil
}

// fakeAudit records every audit event the handler emits.
type fakeAudit struct{ events []map[string]any }

func (f *fakeAudit) Emit(event string, fields map[string]any) error {
	row := map[string]any{"event": event}
	for k, v := range fields {
		row[k] = v
	}
	f.events = append(f.events, row)
	return nil
}

type rig struct {
	eng   *fakeEngine
	prov  *fakeProvider
	vault *fakeVault
	rbac  *fakeRBAC
	audit *fakeAudit
	svc   *Service
	mux   http.Handler
}

func newRig(t *testing.T) *rig {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	ddl, err := os.ReadFile("../migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(ddl)); err != nil {
		t.Fatal(err)
	}
	g := &rig{
		eng:   &fakeEngine{state: "running", containers: defaultContainers()},
		prov:  &fakeProvider{exposed: map[string]string{}},
		vault: &fakeVault{values: map[string]string{"cf-connector": secretValue, "cf-api": testToken, "ts-key": "tskey-auth-xyz"}},
		rbac:  &fakeRBAC{reveal: true, manage: true},
		audit: &fakeAudit{},
	}
	rbac := revealChecker(g.rbac)
	g.svc = &Service{st: &store{db: sqlDB{db}}, eng: g.eng, vault: g.vault, reveal: rbac, audits: g.audit,
		cf: func(token string) cloudflareAPI { g.prov.token = token; return g.prov }}
	p := &TunnelPlugin{manifest: manifest, handler: &Handler{}}
	p.handler.attach(g.svc, nil, g.audit)
	r := chi.NewRouter()
	if err := p.RegisterRoutes(chiRegistry{r}); err != nil {
		t.Fatal(err)
	}
	g.mux = r
	return g
}

// chiRegistry mounts RegisterRoutes onto a chi router, so the tests exercise the real route table.
type chiRegistry struct{ r chi.Router }

func (c chiRegistry) Public(m, p string, h http.HandlerFunc)    { c.r.MethodFunc(m, p, h) }
func (c chiRegistry) Auth(m, p string, h http.HandlerFunc)      { c.r.MethodFunc(m, p, h) }
func (c chiRegistry) Protected(m, p string, h http.HandlerFunc) { c.r.MethodFunc(m, p, h) }

func (g *rig) call(method, path string, body any, authed bool) (int, map[string]any, string) {
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rd)
	if authed {
		req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "op"}))
	}
	rec := httptest.NewRecorder()
	g.mux.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out, rec.Body.String()
}

func cfCreate() map[string]any {
	return map[string]any{"name": "edge", "provider": "cloudflare", "placement": "environment", "tokenSecret": "cf-connector",
		"apiTokenSecret": "cf-api", "accountId": testAccount, "tunnelId": testTunnel, "zoneId": testZone, "zoneName": "example.com"}
}

func tsCreate() map[string]any {
	return map[string]any{"name": "home", "provider": "tailscale", "placement": "stack", "stack": "shop",
		"tokenSecret": "ts-key", "nodeName": "shop", "tailnetDomain": "tail1234.ts.net"}
}

func (g *rig) create(t *testing.T, body map[string]any) string {
	t.Helper()
	code, out, raw := g.call("POST", "/api/tunnel/tunnels?env=e1", body, true)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, raw)
	}
	return out["data"].(map[string]any)["id"].(string)
}

func TestRoutesRequireAuthAndEnvironment(t *testing.T) {
	g := newRig(t)
	if code, _, _ := g.call("GET", "/api/tunnel/tunnels?env=e1", nil, false); code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated: %d", code)
	}
	if code, out, _ := g.call("GET", "/api/tunnel/tunnels", nil, true); code != http.StatusBadRequest || out["code"] != "tunnel.environment_required" {
		t.Fatalf("no env: %d %v", code, out)
	}
}

func TestCreateCloudflareDeploysTheConnectorWithTheTokenAsAFileOnly(t *testing.T) {
	g := newRig(t)
	g.create(t, cfCreate())
	if len(g.eng.deployed) != 1 {
		t.Fatalf("deployed %d connectors", len(g.eng.deployed))
	}
	spec := g.eng.deployed[0]
	if len(spec.Files) != 1 || string(spec.Files[0].Body) != secretValue {
		t.Fatalf("the vault value did not reach the token file: %+v", spec.Files)
	}
	if g.prov.token != testToken {
		t.Fatal("the API token was not resolved from the vault")
	}
	assertSecretOnlyInFiles(t, spec, secretValue)
	code, _, raw := g.call("GET", "/api/tunnel/tunnels?env=e1", nil, true)
	if code != http.StatusOK || strings.Contains(raw, secretValue) || strings.Contains(raw, testToken) {
		t.Fatalf("list %d leaked a secret: %s", code, raw)
	}
	if !strings.Contains(raw, `"tokenSecret":"cf-connector"`) {
		t.Fatalf("the vault name should be listed: %s", raw)
	}
}

func TestCreateIsRefusedWithoutRevealAndLeavesNothingBehind(t *testing.T) {
	g := newRig(t)
	g.rbac.reveal = false
	code, out, _ := g.call("POST", "/api/tunnel/tunnels?env=e1", cfCreate(), true)
	if code != http.StatusForbidden || out["code"] != "tunnel.vault_reveal_required" {
		t.Fatalf("got %d %v", code, out)
	}
	if len(g.eng.deployed) != 0 {
		t.Fatal("deployed a connector without proof the user may reveal the secret")
	}
}

func TestCreateWithAnUnknownVaultSecretIsABadRequest(t *testing.T) {
	g := newRig(t)
	body := cfCreate()
	body["tokenSecret"] = "missing"
	if code, out, _ := g.call("POST", "/api/tunnel/tunnels?env=e1", body, true); code != http.StatusBadRequest || out["code"] != "tunnel.vault_secret_not_found" {
		t.Fatalf("got %d %v", code, out)
	}
}

func TestCreateStopsWhenCloudflareRejectsTheCredentials(t *testing.T) {
	g := newRig(t)
	g.prov.checkErr = &cfError{Status: 403, Code: 9109, Message: "Unauthorized to access requested resource"}
	code, out, _ := g.call("POST", "/api/tunnel/tunnels?env=e1", cfCreate(), true)
	if code != http.StatusBadGateway || out["code"] != "tunnel.provider_rejected" {
		t.Fatalf("got %d %v", code, out)
	}
	if len(g.eng.deployed) != 0 {
		t.Fatal("a connector was started with credentials the provider refused")
	}
	if len(g.vault.released) != 1 {
		t.Fatalf("vault references were not released: %v", g.vault.released)
	}
	if _, _, raw := g.call("GET", "/api/tunnel/tunnels?env=e1", nil, true); strings.Contains(raw, `"name":"edge"`) {
		t.Fatal("a tunnel row was stored for a failed create")
	}
}

func TestCreateRefusesADuplicateNameAndInvalidSettings(t *testing.T) {
	g := newRig(t)
	g.create(t, cfCreate())
	if code, out, _ := g.call("POST", "/api/tunnel/tunnels?env=e1", cfCreate(), true); code != http.StatusConflict || out["code"] != "tunnel.exists" {
		t.Fatalf("duplicate: %d %v", code, out)
	}
	bad := cfCreate()
	bad["name"] = "other"
	bad["zoneId"] = "short"
	if code, out, _ := g.call("POST", "/api/tunnel/tunnels?env=e1", bad, true); code != http.StatusBadRequest || out["code"] != "tunnel.invalid_config" {
		t.Fatalf("invalid: %d %v", code, out)
	}
}

func TestExposeCloudflareWritesTheRuleAndJoinsTheTarget(t *testing.T) {
	g := newRig(t)
	id := g.create(t, cfCreate())
	code, _, raw := g.call("POST", "/api/tunnel/tunnels/"+id+"/exposures?env=e1",
		map[string]any{"hostname": "app.example.com", "target": "web", "port": 8080}, true)
	if code != http.StatusCreated {
		t.Fatalf("expose: %d %s", code, raw)
	}
	if g.prov.exposed["app.example.com"] != "http://web:8080" {
		t.Fatalf("provider saw %v", g.prov.exposed)
	}
	if len(g.eng.connected) != 1 || g.eng.connected[0] != "web" {
		t.Fatalf("target was not joined to the tunnel network: %v", g.eng.connected)
	}
	out := map[string]any{"hostname": "app.other.org", "target": "web", "port": 80}
	if code, _, _ := g.call("POST", "/api/tunnel/tunnels/"+id+"/exposures?env=e1", out, true); code != http.StatusBadRequest {
		t.Fatalf("a hostname outside the zone was accepted: %d", code)
	}
}

func TestExposeOnAStackTunnelDoesNotRejoinTheTarget(t *testing.T) {
	g := newRig(t)
	body := cfCreate()
	body["placement"], body["stack"] = "stack", "shop"
	id := g.create(t, body)
	g.call("POST", "/api/tunnel/tunnels/"+id+"/exposures?env=e1", map[string]any{"hostname": "app.example.com", "target": "web", "port": 80}, true)
	if len(g.eng.connected) != 0 {
		t.Fatalf("a sidecar already shares the stack network: %v", g.eng.connected)
	}
}

func TestExposeTailscaleRewritesTheServeConfigAndRunsOutOfPorts(t *testing.T) {
	g := newRig(t)
	id := g.create(t, tsCreate())
	post := func(target string) int {
		code, _, _ := g.call("POST", "/api/tunnel/tunnels/"+id+"/exposures?env=e1",
			map[string]any{"hostname": "shop.tail1234.ts.net", "target": target, "port": 80, "funnel": target == "web", "confirmFunnel": target == "web"}, true)
		return code
	}
	for _, target := range []string{"web", "api", "admin"} {
		if code := post(target); code != http.StatusCreated {
			t.Fatalf("%s: %d", target, code)
		}
	}
	if code := post("extra"); code != http.StatusConflict {
		t.Fatalf("the fourth exposure should find no free port: %d", code)
	}
	last := string(g.eng.files[len(g.eng.files)-1].Body)
	for _, want := range []string{"http://web:80", "http://api:80", "http://admin:80", `"AllowFunnel"`} {
		if !strings.Contains(last, want) {
			t.Fatalf("serve config lacks %q:\n%s", want, last)
		}
	}
	if len(g.eng.connected) != 0 {
		t.Fatalf("stack placement joined targets: %v", g.eng.connected)
	}
}

func TestUnexposeWithdrawsFromTheProvider(t *testing.T) {
	g := newRig(t)
	id := g.create(t, cfCreate())
	_, out, _ := g.call("POST", "/api/tunnel/tunnels/"+id+"/exposures?env=e1", map[string]any{"hostname": "app.example.com", "target": "web", "port": 80}, true)
	eid := out["data"].(map[string]any)["id"].(string)
	if code, _, _ := g.call("DELETE", "/api/tunnel/tunnels/"+id+"/exposures/"+eid+"?env=e1", nil, true); code != http.StatusOK {
		t.Fatalf("unexpose: %d", code)
	}
	if len(g.prov.unexposed) != 1 || g.prov.unexposed[0] != "app.example.com" {
		t.Fatalf("provider was not told: %v", g.prov.unexposed)
	}
	if code, _, _ := g.call("DELETE", "/api/tunnel/tunnels/"+id+"/exposures/"+eid+"?env=e1", nil, true); code != http.StatusNotFound {
		t.Fatalf("second unexpose: %d", code)
	}
}

func TestRemoveWithdrawsEveryHostnameThenDeletesTheConnector(t *testing.T) {
	g := newRig(t)
	id := g.create(t, cfCreate())
	for _, h := range []string{"a.example.com", "b.example.com"} {
		g.call("POST", "/api/tunnel/tunnels/"+id+"/exposures?env=e1", map[string]any{"hostname": h, "target": "web", "port": 80}, true)
	}
	if code, _, raw := g.call("DELETE", "/api/tunnel/tunnels/"+id+"?env=e1", nil, true); code != http.StatusOK {
		t.Fatalf("remove: %d %s", code, raw)
	}
	if len(g.prov.unexposed) != 2 || len(g.eng.removed) != 1 {
		t.Fatalf("unexposed=%v removed=%v", g.prov.unexposed, g.eng.removed)
	}
	if len(g.vault.released) == 0 {
		t.Fatal("vault references were not released")
	}
	if _, _, raw := g.call("GET", "/api/tunnel/tunnels?env=e1", nil, true); strings.Contains(raw, `"name":"edge"`) {
		t.Fatal("the tunnel is still listed")
	}
}

func TestRemoveKeepsTheConnectorWhenTheProviderRefusesUnlessForced(t *testing.T) {
	g := newRig(t)
	id := g.create(t, cfCreate())
	g.call("POST", "/api/tunnel/tunnels/"+id+"/exposures?env=e1", map[string]any{"hostname": "a.example.com", "target": "web", "port": 80}, true)
	g.prov.unexpErr = errors.New("boom")
	if code, _, _ := g.call("DELETE", "/api/tunnel/tunnels/"+id+"?env=e1", nil, true); code == http.StatusOK {
		t.Fatal("removal succeeded although a hostname could not be withdrawn")
	}
	if len(g.eng.removed) != 0 {
		t.Fatal("the connector was removed before every hostname was withdrawn")
	}
	if code, _, _ := g.call("DELETE", "/api/tunnel/tunnels/"+id+"?env=e1&force=true", nil, true); code != http.StatusOK || len(g.eng.removed) != 1 {
		t.Fatalf("forced removal: %d removed=%v", code, g.eng.removed)
	}
}

func TestSweepRemovesOnlyOrphanedAndLabelledConnectors(t *testing.T) {
	g := newRig(t)
	live := g.create(t, cfCreate())
	g.eng.managed = []managedContainer{
		{ID: "c1", Name: "mcharbor-tunnel-live", Labels: map[string]string{managedLabel: "true", tunnelIDLabel: live, environmentLabel: "e1"}},
		{ID: "c2", Name: "mcharbor-tunnel-orphan", Labels: map[string]string{managedLabel: "true", tunnelIDLabel: "deadbeefdeadbeef00000000", environmentLabel: "e1"}},
		{ID: "c6", Name: "mcharbor-tunnel-other-env", Labels: map[string]string{managedLabel: "true", tunnelIDLabel: "0badc0de0badc0de00000000", environmentLabel: "e2"}},
		{ID: "c3", Name: "mcharbor-tunnel-lookalike", Labels: map[string]string{tunnelIDLabel: "cafecafecafecafe00000000"}},
		{ID: "c4", Name: "plex", Labels: map[string]string{}},
		{ID: "c5", Name: "mcharbor-tunnel-nolabel", Labels: map[string]string{managedLabel: "true"}},
	}
	code, out, raw := g.call("POST", "/api/tunnel/sweep?env=e1", nil, true)
	if code != http.StatusOK {
		t.Fatalf("sweep: %d %s", code, raw)
	}
	if len(g.eng.removed) != 1 || g.eng.removed[0] != "mcharbor-tunnel-deadbeefdead" {
		t.Fatalf("removed %v", g.eng.removed)
	}
	if got := out["data"].(map[string]any)["removed"].([]any); len(got) != 1 || got[0] != "mcharbor-tunnel-orphan" {
		t.Fatalf("reported %v", got)
	}
}

func TestHostnameProviderRequestStatusRelease(t *testing.T) {
	g := newRig(t)
	g.create(t, cfCreate())
	req := map[string]any{"hostname": "pr-12.example.com", "upstream": map[string]any{"target": "web", "port": 3000}}

	code, out, raw := g.call("POST", "/api/tunnel/hostnames?env=e1", req, true)
	if code != http.StatusOK {
		t.Fatalf("request: %d %s", code, raw)
	}
	if st := out["data"].(map[string]any); st["status"] != "active" || st["hostname"] != "pr-12.example.com" {
		t.Fatalf("state = %v", st)
	}
	if g.prov.exposed["pr-12.example.com"] != "http://web:3000" {
		t.Fatalf("provider saw %v", g.prov.exposed)
	}
	if code, _, _ := g.call("POST", "/api/tunnel/hostnames?env=e1", req, true); code != http.StatusOK {
		t.Fatalf("the same request again must be answered, got %d", code)
	}

	g.eng.state = "exited"
	if _, out, _ := g.call("GET", "/api/tunnel/hostnames?env=e1&hostname=pr-12.example.com", nil, true); out["data"].(map[string]any)["status"] != "pending" {
		t.Fatalf("a stopped connector is not active: %v", out)
	}

	conflict := map[string]any{"hostname": "pr-12.example.com", "upstream": map[string]any{"target": "api", "port": 1}}
	if code, out, _ := g.call("POST", "/api/tunnel/hostnames?env=e1", conflict, true); code != http.StatusConflict || out["code"] != "tunnel.exposure_exists" {
		t.Fatalf("conflict: %d %v", code, out)
	}

	if code, _, _ := g.call("DELETE", "/api/tunnel/hostnames?env=e1&hostname=pr-12.example.com", nil, true); code != http.StatusOK {
		t.Fatalf("release: %d", code)
	}
	if len(g.prov.unexposed) != 1 {
		t.Fatalf("release did not withdraw: %v", g.prov.unexposed)
	}
	if code, _, _ := g.call("GET", "/api/tunnel/hostnames?env=e1&hostname=pr-12.example.com", nil, true); code != http.StatusNotFound {
		t.Fatalf("status after release: %d", code)
	}
	if code, _, _ := g.call("DELETE", "/api/tunnel/hostnames?env=e1&hostname=pr-12.example.com", nil, true); code != http.StatusOK {
		t.Fatalf("a second release must be a no-op, got %d", code)
	}
}

func TestHostnameStatusIsFailedWithTheProvidersMessage(t *testing.T) {
	g := newRig(t)
	id := g.create(t, cfCreate())
	g.call("POST", "/api/tunnel/tunnels/"+id+"/exposures?env=e1", map[string]any{"hostname": "bad.example.com", "target": "web", "port": 80}, true)
	if _, err := g.svc.st.db.Exec(context.Background(), `UPDATE plugin_addon_tunnel_exposures SET last_error = ?`, "origin refused the connection"); err != nil {
		t.Fatal(err)
	}
	_, out, _ := g.call("GET", "/api/tunnel/hostnames?env=e1&hostname=bad.example.com", nil, true)
	st := out["data"].(map[string]any)
	if st["status"] != "failed" || st["detail"] != "origin refused the connection" {
		t.Fatalf("state = %v", st)
	}
}

func TestHostnameProviderNeverReleasesAHandMadeExposure(t *testing.T) {
	g := newRig(t)
	id := g.create(t, cfCreate())
	g.call("POST", "/api/tunnel/tunnels/"+id+"/exposures?env=e1", map[string]any{"hostname": "keep.example.com", "target": "web", "port": 80}, true)
	if code, _, _ := g.call("DELETE", "/api/tunnel/hostnames?env=e1&hostname=keep.example.com", nil, true); code != http.StatusOK {
		t.Fatalf("release: %d", code)
	}
	if len(g.prov.unexposed) != 0 {
		t.Fatalf("released an exposure the provider contract did not create: %v", g.prov.unexposed)
	}
}

func TestHostnameProviderPicksTheTunnelThatServesTheName(t *testing.T) {
	g := newRig(t)
	g.create(t, cfCreate())
	g.create(t, tsCreate())
	req := map[string]any{"hostname": "unrelated.org", "upstream": map[string]any{"target": "web", "port": 80}}
	if code, out, _ := g.call("POST", "/api/tunnel/hostnames?env=e1", req, true); code != http.StatusConflict || out["code"] != "tunnel.no_provider" {
		t.Fatalf("no tunnel serves it: %d %v", code, out)
	}
	req["hostname"] = "shop.tail1234.ts.net"
	if code, _, raw := g.call("POST", "/api/tunnel/hostnames?env=e1", req, true); code != http.StatusOK {
		t.Fatalf("tailscale hostname: %d %s", code, raw)
	}
	if len(g.eng.files) != 1 || len(g.prov.exposed) != 0 {
		t.Fatalf("the tailscale name went to the wrong provider: files=%d cf=%v", len(g.eng.files), g.prov.exposed)
	}
}
