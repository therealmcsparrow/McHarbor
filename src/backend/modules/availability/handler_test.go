// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// keyHolder grants the keys in held, in every environment.
type keyHolder struct{ held map[rbac.Permission]bool }

func (k keyHolder) HasPermission(_ context.Context, _, _ string, perm rbac.Permission) (bool, error) {
	return k.held[perm], nil
}

type apiFixture struct {
	router http.Handler
	svc    *Service
}

func newAPIFixture(t *testing.T, held ...rbac.Permission) apiFixture {
	t.Helper()
	database := newTestDB(t)
	svc := NewService(database)
	reg := plugincaps.NewRegistry()
	reg.Set("addon-one", []plugincaps.Capability{{Kind: plugincaps.KindAvailabilitySource, SubjectType: "one_pod", Permission: "one.view", LabelKey: "availability.pod", LabelNS: "one"}})
	set := map[rbac.Permission]bool{}
	for _, p := range held {
		set[p] = true
	}
	h := NewHandler(svc, reg, keyHolder{held: set}, audit.NewLogger(database, "test"), discardLogger())
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "u1"})
			next.ServeHTTP(w, req.WithContext(ctx))
		})
	})
	r.Get("/uptime", h.HandleUptime)
	r.Get("/subjects", h.HandleSubjects)
	r.Get("/subject-types", h.HandleSubjectTypes)
	r.Put("/settings", h.HandleUpdateSettings)
	r.Get("/sla", h.HandleSLA)
	r.Put("/sla/targets", h.HandleSetSLATarget)
	r.Delete("/sla/targets", h.HandleDeleteSLATarget)
	bridge := NewPluginBridge(svc.Store(), reg, nil)
	if _, err := svc.Store().Record(t.Context(), ctr("web"), StatusUp, "running", time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := bridge.RecordFromPlugin(t.Context(), "addon-one", report("one_pod", "uid-1", StatusUp, time.Now().Add(-time.Hour))); err != nil {
		t.Fatal(err)
	}
	return apiFixture{router: r, svc: svc}
}

func (f apiFixture) do(t *testing.T, method, target, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s %s: %v (%s)", method, target, err, rec.Body.String())
	}
	return rec.Code, out
}

// TestAPIRequiresAnEnvironment: every read is environment-scoped.
func TestAPIRequiresAnEnvironment(t *testing.T) {
	f := newAPIFixture(t)
	for _, target := range []string{"/uptime?subject_type=container&subject_id=web", "/subjects", "/subject-types"} {
		if code, body := f.do(t, http.MethodGet, target, ""); code != http.StatusBadRequest || body["code"] != string(ErrAvailabilityEnvRequired) {
			t.Errorf("%s = %d %v, want 400 %s", target, code, body["code"], ErrAvailabilityEnvRequired)
		}
	}
}

// TestPluginTypeNeedsThePluginsKey: availability.view alone reads host subjects; a plugin's
// subjects also need the key the plugin declared, and listing leaves them out without it.
func TestPluginTypeNeedsThePluginsKey(t *testing.T) {
	denied := newAPIFixture(t)
	if code, _ := denied.do(t, http.MethodGet, "/uptime?env=e1&subject_type=one_pod&subject_id=uid-1", ""); code != http.StatusForbidden {
		t.Fatalf("plugin subject without its key = %d, want 403", code)
	}
	if code, _ := denied.do(t, http.MethodGet, "/uptime?env=e1&subject_type=container&subject_id=web", ""); code != http.StatusOK {
		t.Fatalf("host subject = %d, want 200", code)
	}
	if _, body := denied.do(t, http.MethodGet, "/subjects?env=e1", ""); body["data"].(map[string]any)["total"].(float64) != 1 {
		t.Fatalf("listing without the plugin key = %v, want only the container", body["data"])
	}
	allowed := newAPIFixture(t, "one.view")
	if code, _ := allowed.do(t, http.MethodGet, "/uptime?env=e1&subject_type=one_pod&subject_id=uid-1", ""); code != http.StatusOK {
		t.Fatalf("plugin subject with its key = %d, want 200", code)
	}
	if _, body := allowed.do(t, http.MethodGet, "/subjects?env=e1", ""); body["data"].(map[string]any)["total"].(float64) != 2 {
		t.Fatalf("listing with the plugin key = %v, want both", body["data"])
	}
	if code, body := allowed.do(t, http.MethodGet, "/uptime?env=e1&subject_type=two_vm&subject_id=x", ""); code != http.StatusBadRequest || body["code"] != string(ErrAvailabilitySubjectType) {
		t.Fatalf("undeclared type = %d %v, want 400", code, body["code"])
	}
}

// TestUptimeWindowValidation refuses an unknown or inverted window.
func TestUptimeWindowValidation(t *testing.T) {
	f := newAPIFixture(t)
	for _, q := range []string{"window=1y", "from=2026-12-02T00:00:00Z&to=2026-12-01T00:00:00Z", "from=nope"} {
		if code, body := f.do(t, http.MethodGet, "/uptime?env=e1&subject_type=container&subject_id=web&"+q, ""); code != http.StatusBadRequest || body["code"] != string(ErrAvailabilityWindow) {
			t.Errorf("%s = %d %v, want 400 window", q, code, body["code"])
		}
	}
}

// TestSettingsUpdateValidatesAndAudits: an out-of-range retention is refused and nothing is
// stored; a valid one is stored and leaves an audit row.
func TestSettingsUpdateValidatesAndAudits(t *testing.T) {
	f := newAPIFixture(t)
	if code, body := f.do(t, http.MethodPut, "/settings", `{"retentionDays":5}`); code != http.StatusBadRequest || body["code"] != string(ErrAvailabilityRetention) {
		t.Fatalf("retention 5 = %d %v", code, body["code"])
	}
	if code, _ := f.do(t, http.MethodPut, "/settings", `{"retentionDays":120}`); code != http.StatusOK {
		t.Fatalf("retention 120 = %d", code)
	}
	if got := ReadRetentionDays(t.Context(), f.svc.db); got != 120 {
		t.Fatalf("stored retention = %d", got)
	}
	if n := auditRows(t, f.svc.db, "availability.settings.update"); n != 1 {
		t.Fatalf("audit rows = %d, want 1", n)
	}
}
