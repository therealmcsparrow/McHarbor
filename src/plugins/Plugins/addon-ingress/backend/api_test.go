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
	"path/filepath"
	"sort"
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

type fakeEngine struct {
	ports     []publishedPort
	installs  int
	applies   []string
	applyErr  error
	removed   bool
	purged    bool
	connected []string
	ids       map[string]string
	idsErr    error
	wake      map[string]string
}

func (f *fakeEngine) WriteWakeFiles(_ context.Context, _ string, files map[string]string) error {
	f.wake = files
	return nil
}

func (f *fakeEngine) PublishedPorts(context.Context, string) ([]publishedPort, error) {
	return f.ports, nil
}
func (f *fakeEngine) ContainerIDs(context.Context, string) (map[string]string, error) {
	return f.ids, f.idsErr
}
func (f *fakeEngine) Inspect(context.Context, string) (*controllerState, error) {
	return &controllerState{Running: true, State: "running"}, nil
}
func (f *fakeEngine) Install(context.Context, string, string, string) error { f.installs++; return nil }
func (f *fakeEngine) Remove(_ context.Context, _ string, purge bool) error {
	f.removed, f.purged = true, purge
	return nil
}
func (f *fakeEngine) Apply(_ context.Context, _, cfg string) error {
	if f.applyErr != nil {
		return f.applyErr
	}
	f.applies = append(f.applies, cfg)
	return nil
}
func (f *fakeEngine) ConnectTargets(_ context.Context, _ string, targets []string) map[string]error {
	f.connected = append(f.connected, targets...)
	return map[string]error{}
}
func (f *fakeEngine) Certs(context.Context, string) (map[string]CertInfo, error) {
	return map[string]CertInfo{}, nil
}

type rig struct {
	h   *Handler
	eng *fakeEngine
	mux http.Handler
}

func newRig(t *testing.T) *rig {
	t.Helper()
	db := openTestDB(t)
	eng := &fakeEngine{}
	h := &Handler{}
	h.attach(&Service{st: &store{db: sqlDB{db}, enc: newTestEncryption(t)}, eng: eng}, nil, nil)
	return newRigMux(h, eng)
}

// openTestDB opens an in-memory database with every migration applied.
func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	// Every file in the folder, in name order, as the host's installer applies them.
	files, err := filepath.Glob("../migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("no migrations: %v", err)
	}
	sort.Strings(files)
	for _, file := range files {
		ddl, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(ddl)); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func newRigMux(h *Handler, eng *fakeEngine) *rig {
	r := chi.NewRouter()
	r.Get("/controller", h.HandleStatus)
	r.Post("/controller", h.HandleInstall)
	r.Delete("/controller", h.HandleUninstall)
	r.Get("/routes", h.HandleRouteList)
	r.Get("/links", h.HandleServiceLinks)
	r.Post("/routes", h.HandleRouteCreate)
	r.Put("/routes/{id}", h.HandleRouteUpdate)
	r.Delete("/routes/{id}", h.HandleRouteDelete)
	r.Post("/hostnames", h.HandleHostnameRequest)
	r.Get("/hostnames", h.HandleHostnameStatus)
	r.Delete("/hostnames", h.HandleHostnameRelease)
	return &rig{h: h, eng: eng, mux: r}
}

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

func TestInstallRefusedWhenPortHeld(t *testing.T) {
	g := newRig(t)
	g.eng.ports = []publishedPort{{Container: "legacy-nginx", Port: 80}}
	code, out, _ := g.call("POST", "/controller?env=e1", map[string]string{"acmeEmail": "a@example.com"}, true)
	if code != http.StatusConflict || out["code"] != "ingress.port_in_use" {
		t.Fatalf("got %d %v", code, out)
	}
	if g.eng.installs != 0 {
		t.Fatal("installed despite a port conflict")
	}
	g.eng.ports = nil
	if code, _, _ := g.call("POST", "/controller?env=e1", map[string]string{"acmeEmail": "a@example.com"}, true); code != http.StatusCreated {
		t.Fatalf("install: %d", code)
	}
	if code, out, _ := g.call("POST", "/controller?env=e1", map[string]string{}, true); code != http.StatusConflict || out["code"] != "ingress.already_installed" {
		t.Fatalf("second install: %d %v", code, out)
	}
}

func TestRequiresAuthAndEnvironment(t *testing.T) {
	g := newRig(t)
	if code, _, _ := g.call("GET", "/routes?env=e1", nil, false); code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated: %d", code)
	}
	if code, out, _ := g.call("GET", "/routes", nil, true); code != http.StatusBadRequest || out["code"] != "ingress.environment_required" {
		t.Fatalf("no env: %d %v", code, out)
	}
}

func TestRouteLifecycleAppliesAndNeverReturnsSecrets(t *testing.T) {
	g := newRig(t)
	g.call("POST", "/controller?env=e1", map[string]string{}, true)

	in := map[string]any{
		"host": "app.example.com", "target": "web", "port": 8080, "authUser": "ops", "password": "correct horse",
		"allowIps": []string{"10.0.0.0/8"},
	}
	code, out, raw := g.call("POST", "/routes?env=e1", in, true)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, raw)
	}
	if strings.Contains(raw, "correct horse") || strings.Contains(raw, "$2a$") || strings.Contains(raw, "authHash") {
		t.Fatalf("secret leaked: %s", raw)
	}
	if out["data"].(map[string]any)["hasAuth"] != true {
		t.Fatal("hasAuth not reported")
	}
	last := g.eng.applies[len(g.eng.applies)-1]
	if !strings.Contains(last, "app.example.com {") || !strings.Contains(last, "basic_auth") || !strings.Contains(last, "reverse_proxy web:8080") {
		t.Fatalf("config not applied:\n%s", last)
	}

	if code, out, _ := g.call("POST", "/routes?env=e1", in, true); code != http.StatusConflict || out["code"] != "ingress.route_exists" {
		t.Fatalf("duplicate: %d %v", code, out)
	}

	_, list, _ := g.call("GET", "/routes?env=e1", nil, true)
	rid := list["data"].([]any)[0].(map[string]any)["id"].(string)

	if code, _, raw := g.call("PUT", "/routes/"+rid+"?env=e1", map[string]any{"host": "app.example.com", "target": "web2", "port": 9000, "authUser": "ops"}, true); code != http.StatusOK {
		t.Fatalf("update keeping hash: %d %s", code, raw)
	}
	if !strings.Contains(g.eng.applies[len(g.eng.applies)-1], "web2:9000") {
		t.Fatal("update not applied")
	}

	if code, _, _ := g.call("DELETE", "/routes/"+rid+"?env=e1", nil, true); code != http.StatusOK {
		t.Fatalf("delete: %d", code)
	}
	if strings.Contains(g.eng.applies[len(g.eng.applies)-1], "app.example.com") {
		t.Fatal("deleted route still in config")
	}
}

func TestRejectedConfigRollsTheRouteBack(t *testing.T) {
	g := newRig(t)
	g.call("POST", "/controller?env=e1", map[string]string{}, true)
	g.eng.applyErr = errors.Join(ErrConfigRejected, errors.New("line 3: unknown directive"))
	code, out, _ := g.call("POST", "/routes?env=e1", map[string]any{"host": "bad.example.com", "target": "web", "port": 80}, true)
	if code != http.StatusUnprocessableEntity || out["code"] != "ingress.config_rejected" {
		t.Fatalf("got %d %v", code, out)
	}
	g.eng.applyErr = nil
	_, list, _ := g.call("GET", "/routes?env=e1", nil, true)
	if n := len(list["data"].([]any)); n != 0 {
		t.Fatalf("rejected route was kept (%d rows)", n)
	}
}

func TestHostileInputIsRefusedBeforeStorage(t *testing.T) {
	g := newRig(t)
	for _, host := range []string{"a.example.com\n}", "*.example.com", "a_b.example.com", "10.0.0.1"} {
		code, out, _ := g.call("POST", "/routes?env=e1", map[string]any{"host": host, "target": "web", "port": 80}, true)
		if code != http.StatusBadRequest || out["code"] != "ingress.invalid_host" {
			t.Errorf("%q: %d %v", host, code, out)
		}
	}
	if code, out, _ := g.call("POST", "/routes?env=e1", map[string]any{"host": "a.example.com", "target": "web", "port": 80, "authUser": "u", "password": "short"}, true); code != http.StatusBadRequest || out["code"] != "ingress.weak_password" {
		t.Errorf("weak password: %d %v", code, out)
	}
}

func TestUninstallKeepsCertificatesUnlessAsked(t *testing.T) {
	g := newRig(t)
	g.call("POST", "/controller?env=e1", map[string]string{}, true)
	if code, _, _ := g.call("DELETE", "/controller?env=e1", nil, true); code != http.StatusOK || g.eng.purged {
		t.Fatalf("default uninstall purged certs (%d)", code)
	}
	g.call("POST", "/controller?env=e1", map[string]string{}, true)
	g.call("DELETE", "/controller?env=e1&purge=true", nil, true)
	if !g.eng.purged {
		t.Fatal("purge=true did not purge")
	}
	if code, out, _ := g.call("DELETE", "/controller?env=e1", nil, true); code != http.StatusConflict || out["code"] != "ingress.not_installed" {
		t.Fatalf("uninstall when absent: %d %v", code, out)
	}
}
