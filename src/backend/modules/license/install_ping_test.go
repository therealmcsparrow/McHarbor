// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package license

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/modules/license/licenseclient"
)

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// pingRecorder is a stand-in licence server that remembers what it was sent.
type pingRecorder struct {
	mu     sync.Mutex
	bodies [][]byte
	paths  []string
	status int
}

func (p *pingRecorder) handler(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	p.mu.Lock()
	p.bodies = append(p.bodies, body)
	p.paths = append(p.paths, r.Method+" "+r.URL.Path)
	status := p.status
	p.mu.Unlock()
	if status == 0 {
		status = http.StatusNoContent
	}
	w.WriteHeader(status)
}

func (p *pingRecorder) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.bodies)
}

func pingFixture(t *testing.T, dbPath string) (*sql.DB, *Service, *pingRecorder) {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=foreign_keys(0)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	rec := &pingRecorder{}
	srv := httptest.NewServer(http.HandlerFunc(rec.handler))
	t.Cleanup(srv.Close)
	if _, err := database.Exec(`UPDATE settings SET value = ? WHERE key = 'license.server_url'`, srv.URL); err != nil {
		t.Fatal(err)
	}
	svc := NewService(database, nil, slog.New(slog.NewTextHandler(io.Discard, nil)), "2026.12.03")
	return database, svc, rec
}

func newPingFixture(t *testing.T) (*sql.DB, *Service, *pingRecorder) {
	return pingFixture(t, filepath.Join(t.TempDir(), "ping.db"))
}

func TestInstallPingSendsExactlyThreeFields(t *testing.T) {
	_, svc, rec := newPingFixture(t)
	svc.InstallPing(context.Background())

	if rec.count() != 1 {
		t.Fatalf("pings = %d, want 1", rec.count())
	}
	if rec.paths[0] != "POST /api/v1/install/ping" {
		t.Fatalf("request = %q", rec.paths[0])
	}
	var got map[string]any
	if err := json.Unmarshal(rec.bodies[0], &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("body has %d fields, want exactly 3: %s", len(got), rec.bodies[0])
	}
	if got["instance_type"] != "server" || got["version"] != "2026.12.03" {
		t.Fatalf("body = %s", rec.bodies[0])
	}
	id, _ := got["install_id"].(string)
	if !uuidV4.MatchString(id) {
		t.Fatalf("install_id %q is not a v4 UUID", id)
	}
	if id == licenseclient.MachineID() {
		t.Fatal("install_id must not be the machine id")
	}
}

func TestInstallPingIDIsStableAcrossRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "restart.db")
	_, first, _ := pingFixture(t, path)
	a, err := first.InstallPingID(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !uuidV4.MatchString(a) {
		t.Fatalf("id %q is not a v4 UUID", a)
	}
	_, second, _ := pingFixture(t, path) // a fresh Service over the same database
	b, err := second.InstallPingID(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("id changed across restart: %q then %q", a, b)
	}
	_, other, _ := newPingFixture(t)
	c, err := other.InstallPingID(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if c == a {
		t.Fatal("two installs share an id")
	}
}

func TestInstallPingSilentWhenALicenceKeyIsConfigured(t *testing.T) {
	database, svc, rec := newPingFixture(t)
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := database.Exec(
		`INSERT INTO licenses (id, license_key, key_masked, active, activated_at, created_at, updated_at) VALUES ('l1', 'sealed', 'MH-****', 1, ?, ?, ?)`,
		now, now, now,
	); err != nil {
		t.Fatal(err)
	}
	svc.InstallPing(context.Background())
	if rec.count() != 0 {
		t.Fatalf("a keyed install pinged %d times", rec.count())
	}
}

func TestInstallPingSilentWhenOptedOut(t *testing.T) {
	t.Run("environment", func(t *testing.T) {
		_, svc, rec := newPingFixture(t)
		svc.SetInstallPing(false)
		svc.InstallPing(context.Background())
		if rec.count() != 0 {
			t.Fatalf("pinged %d times with the env var off", rec.count())
		}
	})
	for _, off := range []string{"false", "0", "off", "no", "FALSE"} {
		t.Run("setting "+off, func(t *testing.T) {
			database, svc, rec := newPingFixture(t)
			if _, err := database.Exec(
				`INSERT INTO settings (id, key, value, category, created_at, updated_at) VALUES ('s_ping', 'license.install_ping', ?, 'license', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`, off,
			); err != nil {
				t.Fatal(err)
			}
			svc.InstallPing(context.Background())
			if rec.count() != 0 {
				t.Fatalf("pinged %d times with the setting %q", rec.count(), off)
			}
			var ids int
			if err := database.QueryRow(`SELECT COUNT(*) FROM settings WHERE key = 'license.install_ping_id'`).Scan(&ids); err != nil {
				t.Fatal(err)
			}
			if ids != 0 {
				t.Fatal("an opted-out install must not even mint an install id")
			}
		})
	}
}

func TestInstallPingSilentWhenServerNotConfigured(t *testing.T) {
	database, svc, rec := newPingFixture(t)
	if _, err := database.Exec(`UPDATE settings SET value = '' WHERE key = 'license.server_url'`); err != nil {
		t.Fatal(err)
	}
	svc.InstallPing(context.Background())
	if rec.count() != 0 {
		t.Fatalf("pinged %d times with no server URL", rec.count())
	}
}

func TestInstallPingSwallowsFailures(t *testing.T) {
	for _, status := range []int{http.StatusInternalServerError, http.StatusTooManyRequests, http.StatusUnprocessableEntity} {
		_, svc, rec := newPingFixture(t)
		rec.status = status
		svc.InstallPing(context.Background()) // must neither panic nor return anything
		if rec.count() != 1 {
			t.Fatalf("status %d: pings = %d", status, rec.count())
		}
		svc.InstallPing(context.Background()) // retried later, not hammered
		if rec.count() != 1 {
			t.Fatalf("status %d: retried immediately, pings = %d", status, rec.count())
		}
	}

	_, svc, _ := newPingFixture(t)
	svc.InstallPing(cancelled()) // transport failure
}

func TestInstallPingUnreachableServerIsSwallowed(t *testing.T) {
	database, svc, _ := newPingFixture(t)
	dead := httptest.NewServer(http.NotFoundHandler())
	url := dead.URL
	dead.Close()
	if _, err := database.Exec(`UPDATE settings SET value = ? WHERE key = 'license.server_url'`, url); err != nil {
		t.Fatal(err)
	}
	svc.InstallPing(context.Background())
}

func TestInstallPingRunsOncePerCycle(t *testing.T) {
	database, svc, rec := newPingFixture(t)
	svc.InstallPing(context.Background())
	svc.InstallPing(context.Background())
	if rec.count() != 1 {
		t.Fatalf("pings inside one cycle = %d, want 1", rec.count())
	}

	var next string
	if err := database.QueryRow(`SELECT value FROM settings WHERE key = 'license.install_ping_next'`).Scan(&next); err != nil {
		t.Fatal(err)
	}
	at, err := time.Parse(time.RFC3339, next)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Until(at); d < 23*time.Hour || d > 29*time.Hour {
		t.Fatalf("next ping in %s, want 24h plus a few hours of jitter", d)
	}

	past := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	if _, err := database.Exec(`UPDATE settings SET value = ? WHERE key = 'license.install_ping_next'`, past); err != nil {
		t.Fatal(err)
	}
	svc.InstallPing(context.Background())
	if rec.count() != 2 {
		t.Fatalf("pings after the cycle elapsed = %d, want 2", rec.count())
	}
}

func TestClientPingMapsErrors(t *testing.T) {
	cases := map[int]error{
		http.StatusTooManyRequests:     licenseclient.ErrRateLimited,
		http.StatusUnprocessableEntity: licenseclient.ErrInvalidRequest,
		http.StatusInternalServerError: licenseclient.ErrUnavailable,
	}
	for status, want := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		err := licenseclient.New(srv.URL).Ping(context.Background(), licenseclient.PingRequest{})
		srv.Close()
		if !isErr(err, want) {
			t.Fatalf("status %d: err = %v, want %v", status, err, want)
		}
	}
	if err := licenseclient.New("").Ping(context.Background(), licenseclient.PingRequest{}); !isErr(err, licenseclient.ErrNotConfigured) {
		t.Fatalf("unconfigured: %v", err)
	}
}
