// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package router

import (
	"bytes"
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/config"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// chainProbe records which gate saw a request, in order, so the order a module's
// contributed gate runs in relative to the session and the audit fallback is observable.
type chainProbe struct {
	mu   sync.Mutex
	seen []string
}

func (p *chainProbe) add(s string) {
	p.mu.Lock()
	p.seen = append(p.seen, s)
	p.mu.Unlock()
}

func (p *chainProbe) take() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.seen
	p.seen = nil
	return out
}

func openChainOrderDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "chain.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return database
}

func countAuditRows(t *testing.T, database *sql.DB) int {
	t.Helper()
	var n int
	if err := database.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM audit_logs").Scan(&n); err != nil {
		t.Fatalf("count audit rows: %v", err)
	}
	return n
}

// buildChainOrderRouter returns a router over a real session, self-guard, usage and audit
// fallback chain, with an MFA enrolment check and an approval gate that only record.
// The approval gate holds POST /api/probe/held with a 202, as a real held request does.
func buildChainOrderRouter(t *testing.T) (http.Handler, *chainProbe, *sql.DB) {
	t.Helper()
	database := openChainOrderDB(t)
	authSvc := auth.NewService(database)
	authSvc.SetAuthEnabled(false)
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	app := NewAppDeps(&config.Config{Port: 5474}, database, nil, nil, authSvc, rbac.NewService(database), audit.NewLogger(database, "secret"), nil, nil, logger)
	app.StaticDir = filepath.Join(t.TempDir(), "missing")
	probe := &chainProbe{}

	mfaCheck := func(_ context.Context, user *auth.User) (bool, error) {
		if user == nil {
			t.Error("mfa enrolment check ran without a session user")
		}
		probe.add("mfa")
		return false, nil
	}
	approval := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if auth.UserFromContext(r.Context()) == nil {
				t.Error("approval gate ran without a session user")
			}
			probe.add("approval")
			if r.URL.Path == "/api/probe/held" {
				w.WriteHeader(http.StatusAccepted)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	installChainOrderGates(app, mfaCheck, approval)

	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		handler := func(w http.ResponseWriter, _ *http.Request) {
			probe.add("handler")
			w.WriteHeader(http.StatusOK)
		}
		r.Post("/probe/pass", handler, apispec.Exempt("self-service: test probe"))
		r.Post("/probe/held", handler, apispec.Exempt("self-service: test probe"))
	})
	app.PluginRoutes.Set("probe-plugin", []PluginRoute{{
		Method: http.MethodPost, Pattern: "/probe-plugin/act", AuthClass: PluginAuthProtected,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			probe.add("plugin-handler")
			w.WriteHeader(http.StatusOK)
		}),
	}})
	return New(app), probe, database
}

func serveChainOrder(h http.Handler, path string) int {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
	return rec.Code
}

// TestProtectedChainGateOrder pins where the two module gates sit in the protected chain:
// MFA enrolment after the session and before the approval gate, the approval gate before
// the audit fallback (a held request leaves no fallback row). Plugin routes take the same
// chain: both gates run, since approvals applies to plugin actions too.
func TestProtectedChainGateOrder(t *testing.T) {
	h, probe, database := buildChainOrderRouter(t)

	if code := serveChainOrder(h, "/api/probe/pass"); code != http.StatusOK {
		t.Fatalf("pass: status %d", code)
	}
	if got, want := probe.take(), []string{"mfa", "approval", "handler"}; !slices.Equal(got, want) {
		t.Fatalf("host protected order = %v, want %v", got, want)
	}
	if n := countAuditRows(t, database); n != 1 {
		t.Fatalf("audit fallback rows after a passed request = %d, want 1", n)
	}

	if code := serveChainOrder(h, "/api/probe/held"); code != http.StatusAccepted {
		t.Fatalf("held: status %d", code)
	}
	if got, want := probe.take(), []string{"mfa", "approval"}; !slices.Equal(got, want) {
		t.Fatalf("held order = %v, want %v", got, want)
	}
	if n := countAuditRows(t, database); n != 1 {
		t.Fatalf("audit fallback wrote a row for a held request (rows = %d): the approval gate must sit outside it", n)
	}

	if code := serveChainOrder(h, "/api/probe-plugin/act"); code != http.StatusOK {
		t.Fatalf("plugin: status %d", code)
	}
	if got, want := probe.take(), []string{"mfa", "approval", "plugin-handler"}; !slices.Equal(got, want) {
		t.Fatalf("plugin protected order = %v, want %v", got, want)
	}
}
