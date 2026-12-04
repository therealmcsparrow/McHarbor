// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package composeconvert

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

func newTestHandler(t *testing.T) (*Handler, *fakeEngine, *fakeStacks, *sql.DB) {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "cc.db")+"?_pragma=foreign_keys(0)")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	svc, eng, st := fixture()
	h := NewHandler(&router.AppDeps{
		DB: database, AuditLog: audit.NewLogger(database, ""), Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}, svc)
	return h, eng, st, database
}

func call(h *Handler, authed bool, path, body string) *httptest.ResponseRecorder {
	r := chi.NewRouter()
	r.Post("/compose-convert/preview", h.HandlePreview)
	r.Post("/compose-convert/adopt", h.HandleAdopt)
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	if authed {
		req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "op"}))
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

type envelope struct {
	Success bool            `json:"success"`
	Code    string          `json:"code"`
	Data    json.RawMessage `json:"data"`
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) envelope {
	t.Helper()
	var e envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return e
}

func TestHandlerPreviewNeverReturnsTheSecretValue(t *testing.T) {
	h, _, _, _ := newTestHandler(t)
	rec := call(h, true, "/compose-convert/preview", `{"containerIds":["id-web1234567"]}`)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "hunter2hunter2") {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") == "" {
		t.Error("a preview must not be cached")
	}
}

func TestHandlerRefusals(t *testing.T) {
	h, _, st, _ := newTestHandler(t)
	cases := []struct {
		name, path, body string
		authed           bool
		status           int
		code             string
	}{
		{"unauthenticated", "/compose-convert/preview", `{"containerIds":["id-web1234567"]}`, false, http.StatusUnauthorized, ""},
		{"empty", "/compose-convert/preview", `{"containerIds":[]}`, true, http.StatusBadRequest, "err.composegen.no_containers"},
		{"self", "/compose-convert/preview", `{"containerIds":["id-mcharbor12"]}`, true, http.StatusBadRequest, "err.composegen.self"},
		{"bad stack name", "/compose-convert/adopt", `{"containerIds":["id-web1234567"],"stackName":"Bad Name!"}`, true, http.StatusBadRequest, "err.stack.name_required"},
	}
	for _, c := range cases {
		rec := call(h, c.authed, c.path, c.body)
		if rec.Code != c.status || (c.code != "" && decode(t, rec).Code != c.code) {
			t.Errorf("%s: status %d body %s", c.name, rec.Code, rec.Body.String())
		}
	}
	if len(st.created) != 0 {
		t.Error("a refused request must not create a stack")
	}
}

func TestHandlerAdoptIsAudited(t *testing.T) {
	h, _, _, database := newTestHandler(t)
	rec := call(h, true, "/compose-convert/adopt", `{"containerIds":["id-web1234567"],"stackName":"app","dryRun":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var action, name string
	if err := database.QueryRow(`SELECT action, entity_name FROM audit_logs ORDER BY created_at DESC LIMIT 1`).Scan(&action, &name); err != nil {
		t.Fatal(err)
	}
	if action != "adopt_as_stack" || name != "app" {
		t.Fatalf("audit row: %s %s", action, name)
	}
}

func TestHandlerRollbackSurfacesTheCause(t *testing.T) {
	h, _, st, _ := newTestHandler(t)
	st.upErr = io.ErrUnexpectedEOF
	rec := call(h, true, "/compose-convert/adopt", `{"containerIds":["id-web1234567"],"stackName":"app"}`)
	if rec.Code != http.StatusInternalServerError || decode(t, rec).Code != "err.composegen.recreate_failed" {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}
