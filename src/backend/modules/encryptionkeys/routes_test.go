// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	ibc "github.com/therealmcsparrow/mcharbor/core/contracts/instancebackup"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// routeNode is one node with its ring Reloader, switcher and the service the routes call.
type routeNode struct {
	*rekeyEnv
	ring   *Reloader
	backup *fakeBackup
	sw     *Switcher
	svc    *Service
	h      *Handler
}

// newRouteNode wires the routes over a booted node; counters stand in for the agent and SCIM modules.
func newRouteNode(e *rekeyEnv, ring *Reloader, counters ...FingerprintCounter) *routeNode {
	n := &routeNode{rekeyEnv: e, ring: ring, backup: &fakeBackup{db: e.db}}
	if e.log == nil {
		e.log = &bytes.Buffer{}
	}
	if e.w == nil {
		e.w = e.worker()
	}
	app := testApp(e)
	rekeyer := NewRekeyer(NewStore(e.db), e.db, e.enc, quiet(), nil, nil)
	n.sw = NewSwitcher(ring, rekeyer, app, n.backup)
	e.t.Cleanup(func() {
		if err := n.sw.Stop(context.Background()); err != nil {
			e.t.Errorf("stopping the switcher: %v", err)
		}
	})
	n.svc = NewService(ServiceDeps{
		DB: e.db, Enc: e.enc, Ring: ring, Rekeyer: rekeyer, Switcher: n.sw,
		DataDir: e.t.TempDir(), MasterSource: MasterSourceEnv, Counters: func() []FingerprintCounter { return counters },
	})
	n.h = NewHandler(app, n.svc)
	return n
}

// loadedNode is a fresh install's node: the ring exists and is loaded.
func loadedNode(t *testing.T, counters ...FingerprintCounter) *routeNode {
	t.Helper()
	database, _ := migratedDB(t)
	enc := newEnc(t, masterA)
	rl := NewReloader(NewStore(database), enc, quiet())
	if err := rl.Boot(context.Background(), (&countingCheck{}).check); err != nil {
		t.Fatal(err)
	}
	e := &rekeyEnv{t: t, db: database, enc: enc, log: &bytes.Buffer{}, clock: time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)}
	return newRouteNode(e, rl, counters...)
}

func allow(next http.Handler) http.Handler { return next }

// anyRun reports whether a re-encryption run was ever recorded.
func (n *routeNode) anyRun() bool {
	n.t.Helper()
	r, err := NewStore(n.db).LatestRun(context.Background())
	if err != nil {
		n.t.Fatal(err)
	}
	return r != nil
}

// envelope is the response shape every route answers with.
type envelope struct {
	Success bool            `json:"success"`
	Code    string          `json:"code"`
	Data    json.RawMessage `json:"data"`
}

// call serves one request through the module's routes, gated by view and rotate, as user.
func (n *routeNode) call(view, rotate func(http.Handler) http.Handler, user, method, path, body string) (*httptest.ResponseRecorder, envelope) {
	n.t.Helper()
	mux := chi.NewRouter()
	registerRoutes(apispec.NewRouter(mux, apispec.NewRegistry(), "/api", apispec.GroupProtected), n.h, view, rotate)
	// The apispec prefix only names the documented path; the mux serves what follows it.
	req := httptest.NewRequest(method, strings.TrimPrefix(path, "/api"), strings.NewReader(body))
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: user, Username: user}))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var env envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		n.t.Fatalf("%s %s: body %q: %v", method, path, rec.Body.String(), err)
	}
	return rec, env
}

func (n *routeNode) do(method, path, body string) (*httptest.ResponseRecorder, envelope) {
	n.t.Helper()
	return n.call(allow, allow, "admin", method, path, body)
}

func (n *routeNode) status() Status {
	n.t.Helper()
	rec, env := n.do(http.MethodGet, "/api/encryption/status", "")
	if rec.Code != http.StatusOK {
		n.t.Fatalf("status = %d %s", rec.Code, rec.Body)
	}
	var st Status
	if err := json.Unmarshal(env.Data, &st); err != nil {
		n.t.Fatal(err)
	}
	return st
}

// TestEncryptionRoutesNeedTheirKeys guards the gates: status needs settings.view, every action
// encryption.rotate, and a user holding neither is refused with 403 before anything changes.
func TestEncryptionRoutesNeedTheirKeys(t *testing.T) {
	n := loadedNode(t)
	reg := apispec.NewRegistry()
	registerRoutes(apispec.NewRouter(chi.NewRouter(), reg, "/api", apispec.GroupProtected), n.h,
		rbac.RequireGlobalPermission(nil, rbac.PermSettingsView), rbac.RequireGlobalPermission(nil, PermEncryptionRotate))
	want := map[string]string{
		"GET /api/encryption/status":        string(rbac.PermSettingsView),
		"POST /api/encryption/rotate":       string(PermEncryptionRotate),
		"POST /api/encryption/reencrypt":    string(PermEncryptionRotate),
		"POST /api/encryption/switch":       string(PermEncryptionRotate),
		"POST /api/encryption/master-key":   string(PermEncryptionRotate),
		"DELETE /api/encryption/master-key": string(PermEncryptionRotate),
	}
	got := map[string]string{}
	for _, op := range reg.Operations() {
		got[op.Method+" "+op.Path] = strings.Join(op.PermissionKeys(), ",")
	}
	for route, key := range want {
		if got[route] != key {
			t.Errorf("%s is gated by %q, want %q", route, got[route], key)
		}
	}

	if _, err := n.db.ExecContext(context.Background(), `INSERT INTO users (id, username, password_hash) VALUES ('nobody', 'nobody', 'x')`); err != nil {
		t.Fatal(err)
	}
	authz := rbac.NewService(n.db)
	view, rotate := rbac.RequireGlobalPermission(authz, rbac.PermSettingsView), rbac.RequireGlobalPermission(authz, PermEncryptionRotate)
	kid := n.enc.ActiveKid()
	for _, r := range [][2]string{{http.MethodGet, "/api/encryption/status"}, {http.MethodPost, "/api/encryption/rotate"},
		{http.MethodPost, "/api/encryption/reencrypt"}, {http.MethodPost, "/api/encryption/switch"},
		{http.MethodPost, "/api/encryption/master-key"}, {http.MethodDelete, "/api/encryption/master-key"}} {
		rec, _ := n.call(view, rotate, "nobody", r[0], r[1], `{"withBackup":false}`)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s %s without the key = %d, want 403", r[0], r[1], rec.Code)
		}
	}
	if n.enc.ActiveKid() != kid || n.anyRun() {
		t.Fatalf("a refused request changed the ring or started a run")
	}
}

// TestStatusCarriesNoKeyMaterial guards the status response: kids, kinds, states and dates only —
// never a wrapped key — plus the master source and both legacy fingerprint counters.
func TestStatusCarriesNoKeyMaterial(t *testing.T) {
	agent := func(context.Context) (map[string]int, error) {
		return map[string]int{"environments.agent_token_hash": 2}, nil
	}
	scim := func(context.Context) (map[string]int, error) {
		return map[string]int{"scim_endpoints.bearer_hash": 1}, nil
	}
	n := loadedNode(t, agent, scim)
	old := n.enc.ActiveKid()
	n.rotate()

	rec, _ := n.do(http.MethodGet, "/api/encryption/status", "")
	body := rec.Body.String()
	keys, err := NewStore(n.db).Keys(context.Background())
	if err != nil || len(keys) != 3 {
		t.Fatalf("ring rows %d, %v", len(keys), err)
	}
	for _, k := range keys {
		if strings.Contains(body, k.Wrapped) {
			t.Fatalf("the status response carries the wrapped %s key %s", k.Kind, k.Kid)
		}
	}
	if strings.Contains(strings.ToLower(body), "wrapped") {
		t.Fatalf("the status response names a wrapped field: %s", body)
	}
	st := n.status()
	if !st.RingLoaded || st.PendingSwitch || st.ActiveKid == "" || st.ActiveKid == old || st.MasterSource != MasterSourceEnv {
		t.Fatalf("status %+v", st)
	}
	states := map[string]string{}
	for _, k := range st.Keys {
		states[k.Kid] = k.Kind + "/" + k.State
		if k.CreatedAt == "" {
			t.Errorf("key %s has no creation date", k.Kid)
		}
	}
	if states[old] != "data/retiring" || states[st.ActiveKid] != "data/active" || len(states) != 3 {
		t.Fatalf("key states %v", states)
	}
	if st.LegacyFingerprints["environments.agent_token_hash"] != 2 || st.LegacyFingerprints["scim_endpoints.bearer_hash"] != 1 {
		t.Fatalf("legacy fingerprints %v; want both counters", st.LegacyFingerprints)
	}
	if !st.RunActive || st.CanRotate || st.CanReencrypt || st.LatestRun == nil || st.LatestRun.Reason != ReasonRotation {
		t.Fatalf("after a rotation the run must show as active: %+v", st)
	}
	assertNoSecretIn(t, body, "the env master key", n.enc.KeyMaterial())

	// A node whose raw ring keys the test knows: neither the data key nor the HMAC key reaches the body.
	database, _ := migratedDB(t)
	enc := newEnc(t, masterA)
	var ring []encryption.WrappedKey
	raws := map[string][]byte{}
	for _, kind := range []encryption.KeyKind{encryption.KindData, encryption.KindHMAC} {
		kid, wrapped, raw, err := enc.WrapNewKey(kind)
		if err != nil {
			t.Fatal(err)
		}
		raws[string(kind)] = raw
		ring = append(ring, encryption.WrappedKey{Kid: kid, Kind: kind, Wrapped: wrapped, State: encryption.StateActive})
	}
	if err := NewStore(database).InsertKeys(context.Background(), ring); err != nil {
		t.Fatal(err)
	}
	rl := NewReloader(NewStore(database), enc, quiet())
	if err := rl.Boot(context.Background(), (&countingCheck{}).check); err != nil {
		t.Fatal(err)
	}
	known := newRouteNode(&rekeyEnv{t: t, db: database, enc: enc, clock: time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)}, rl)
	rec, _ = known.do(http.MethodGet, "/api/encryption/status", "")
	if rec.Code != http.StatusOK || known.status().ActiveKid != ring[0].Kid {
		t.Fatalf("status %d on the node with known keys", rec.Code)
	}
	for kind, raw := range raws {
		assertNoSecretIn(t, rec.Body.String(), "the raw "+kind+" key", raw)
	}
	assertNoSecretIn(t, rec.Body.String(), "the env master key", enc.KeyMaterial())
}

// assertNoSecretIn fails when key appears in body as base64 (standard or URL), hex or raw bytes.
func assertNoSecretIn(t *testing.T, body, what string, key []byte) {
	t.Helper()
	if len(key) == 0 {
		t.Fatalf("%s: no key to look for", what)
	}
	for _, form := range []string{
		base64.StdEncoding.EncodeToString(key), base64.RawStdEncoding.EncodeToString(key),
		base64.URLEncoding.EncodeToString(key), base64.RawURLEncoding.EncodeToString(key),
		hex.EncodeToString(key), string(key),
	} {
		if strings.Contains(body, form) {
			t.Fatalf("the status response carries %s", what)
		}
	}
}

// TestRotateRefusedWhileARunIsActive guards 409 on rotate and re-encrypt while a run is in
// progress; the active key does not move.
func TestRotateRefusedWhileARunIsActive(t *testing.T) {
	n := loadedNode(t)
	if _, err := n.w.StartRun(context.Background(), ReasonManual); err != nil {
		t.Fatal(err)
	}
	kid := n.enc.ActiveKid()
	for _, path := range []string{"/api/encryption/rotate", "/api/encryption/reencrypt"} {
		rec, env := n.do(http.MethodPost, path, "")
		if rec.Code != http.StatusConflict || env.Code != string(ErrEncryptionRunActive) {
			t.Fatalf("%s while running = %d %s", path, rec.Code, env.Code)
		}
	}
	if n.enc.ActiveKid() != kid || activeCount(t, n.db, "data") != 1 || rowCount(t, n.db) != 2 {
		t.Fatal("a refused rotation changed the ring")
	}
}

// TestRotateAndReencryptRefusedWhilePendingSwitch guards an install waiting for the switch: there
// is no ring to rotate, both actions answer 409 with the pending-switch code, and status says why.
func TestRotateAndReencryptRefusedWhilePendingSwitch(t *testing.T) {
	s := pendingInstall(t, newEnc(t, masterA), nil)
	n := newRouteNode(s.rekeyEnv, s.ring)
	for _, path := range []string{"/api/encryption/rotate", "/api/encryption/reencrypt"} {
		rec, env := n.do(http.MethodPost, path, "")
		if rec.Code != http.StatusConflict || env.Code != string(ErrEncryptionPendingSwitch) {
			t.Fatalf("%s while pending = %d %s", path, rec.Code, env.Code)
		}
	}
	st := n.status()
	if st.RingLoaded || !st.PendingSwitch || st.RingReason != ReasonPendingSwitch || st.CanRotate || st.CanReencrypt {
		t.Fatalf("pending status %+v", st)
	}
	if rowCount(t, n.db) != 0 || n.anyRun() {
		t.Fatal("a refused action wrote ring rows or a run")
	}
}

// TestRotateAndReencryptAreAuditedAtWarning guards the two actions on a loaded ring: rotate makes a
// new active key and starts its run, re-encrypt starts a manual run, both audited at warning.
func TestRotateAndReencryptAreAuditedAtWarning(t *testing.T) {
	n := loadedNode(t)
	rec, env := n.do(http.MethodPost, "/api/encryption/reencrypt", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("reencrypt = %d %s", rec.Code, rec.Body)
	}
	var run RunStatus
	if err := json.Unmarshal(env.Data, &run); err != nil || run.ID == "" || run.Reason != ReasonManual {
		t.Fatalf("reencrypt run %+v, %v", run, err)
	}
	n.tick()
	old := n.enc.ActiveKid()
	rec, env = n.do(http.MethodPost, "/api/encryption/rotate", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("rotate = %d %s", rec.Code, rec.Body)
	}
	var res RotateResult
	if err := json.Unmarshal(env.Data, &res); err != nil || res.Kid == "" || res.Kid == old || !res.Complete || n.enc.ActiveKid() != res.Kid {
		t.Fatalf("rotate result %+v (%v), active %s", res, err, n.enc.ActiveKid())
	}
	got := auditedActions(t, n.rekeyEnv)
	if !slices.Contains(got, ActionReencrypt+"/warning") || !slices.Contains(got, ActionRotate+"/warning") {
		t.Fatalf("audited %v; want rotate and reencrypt at warning", got)
	}
}

// TestSwitchRouteStartsAJob guards POST /switch: a pending install answers with a running job,
// status shows its progress until done, and a second call is refused as already switched.
func TestSwitchRouteStartsAJob(t *testing.T) {
	s := pendingInstall(t, newEnc(t, masterA), nil)
	n := newRouteNode(s.rekeyEnv, s.ring)
	n.backup.checkErr = ibc.ErrNoBackupKey
	rec, env := n.do(http.MethodPost, "/api/encryption/switch", `{"withBackup":true}`)
	if rec.Code != http.StatusBadRequest || env.Code != string(ErrEncryptionBackupPassphraseRequired) {
		t.Fatalf("switch with no backup key = %d %s; want the passphrase-required code", rec.Code, env.Code)
	}
	n.backup.checkErr = nil
	rec, env = n.do(http.MethodPost, "/api/encryption/switch", `{"withBackup":true,"passphrase":"operator chosen passphrase"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("switch = %d %s", rec.Code, rec.Body)
	}
	var job SwitchJob
	if err := json.Unmarshal(env.Data, &job); err != nil || job.ID == "" {
		t.Fatalf("switch job %+v, %v", job, err)
	}
	done := waitJob(t, n.sw)
	st := n.status()
	if done.Status != SwitchDone || st.Switch == nil || st.Switch.ID != job.ID || st.Switch.Status != SwitchDone || !st.RingLoaded || st.PendingSwitch {
		t.Fatalf("job %+v, status %+v", done, st)
	}
	rec, env = n.do(http.MethodPost, "/api/encryption/switch", `{"withBackup":false}`)
	if rec.Code != http.StatusConflict || env.Code != string(ErrEncryptionAlreadySwitched) {
		t.Fatalf("second switch = %d %s", rec.Code, env.Code)
	}
}

// TestStatusNamesWhatHoldsThePreviousMaster guards the master-change view: the first column with a
// value only the previous master opens, re-encryption offered next to it once no run is active, and
// the first column whose values failed in the latest run.
func TestStatusNamesWhatHoldsThePreviousMaster(t *testing.T) {
	s := pendingInstall(t, changedMaster(t), func(e *rekeyEnv) { e.exec(itemsTable) })
	n := newRouteNode(s.rekeyEnv, s.ring)
	if _, err := n.sw.SwitchToKeyRing(context.Background(), "user-1", false, ""); err != nil {
		t.Fatal(err)
	}
	vault, err := n.enc.EncryptWithAAD("misplaced", "secret:1")
	if err != nil {
		t.Fatal(err)
	}
	n.exec(`INSERT INTO plugin_demo_items (id, token, blob) VALUES (?, ?, ?)`, "row-vault", "plain", vault)
	w := NewRekeyer(NewStore(n.db), n.db, n.enc, quiet(), nil, nil)
	if err := w.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	v1, err := newEnc(t, masterA).EncryptMaster("written by a node on the old key")
	if err != nil {
		t.Fatal(err)
	}
	n.exec(`INSERT INTO plugin_demo_items (id, token) VALUES (?, ?)`, "row-old", v1)

	st := n.status()
	pm := st.PreviousMaster
	if !pm.Configured || !pm.Needed || !slices.Contains(pm.Reasons, ReasonPreviousV1Values) || pm.BlockingColumn != "plugin_demo_items.token" {
		t.Fatalf("previous master %+v", pm)
	}
	if !pm.ReencryptAvailable || !st.CanReencrypt || st.RunActive {
		t.Fatalf("re-encryption should be offered next to the v1 values: %+v", st)
	}
	if st.LatestRun == nil || st.LatestRun.Failed == 0 || st.LatestRun.FirstFailedColumn != "plugin_demo_items.blob" || st.FailedCount == 0 {
		t.Fatalf("latest run %+v, failed %d; want the blob column named", st.LatestRun, st.FailedCount)
	}
}
