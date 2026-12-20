// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// parkedLifetime parks the standard call as user and returns how long it was given.
func parkedLifetime(t *testing.T, f *fixture, now time.Time, user string) time.Duration {
	t.Helper()
	in := parking()
	in.RequesterID = user
	req, made, err := f.svc.ParkStepUp(context.Background(), in)
	if err != nil || !made {
		t.Fatalf("park: %v made=%v", err, made)
	}
	expires, err := time.Parse(time.RFC3339, req.ExpiresAt)
	if err != nil {
		t.Fatal(err)
	}
	return expires.Sub(now)
}

func TestParkedExpiryDefaultsToOneHour(t *testing.T) {
	f := newFixture(t, allowAll{})
	now := time.Now().UTC().Truncate(time.Second)
	f.svc.now = func() time.Time { return now }
	if got := parkedLifetime(t, f, now, "req"); got != time.Hour {
		t.Fatalf("default parked lifetime = %s, want 1h", got)
	}
	s, err := f.svc.Settings(context.Background())
	if err != nil || s.StepUpParkExpiryMinutes != 60 || s.MinMinutes != 15 || s.MaxMinutes != 4320 {
		t.Fatalf("settings = %+v %v", s, err)
	}
}

func TestParkedExpiryChangedValueIsUsedAtParkTime(t *testing.T) {
	f := newFixture(t, allowAll{})
	now := time.Now().UTC().Truncate(time.Second)
	f.svc.now = func() time.Time { return now }
	first := parkedLifetime(t, f, now, "early")
	if _, err := f.svc.UpdateSettings(context.Background(), SettingsInput{StepUpParkExpiryMinutes: 15}); err != nil {
		t.Fatal(err)
	}
	if got := parkedLifetime(t, f, now, "req"); got != 15*time.Minute {
		t.Fatalf("parked lifetime after the change = %s, want 15m", got)
	}
	if _, err := f.svc.UpdateSettings(context.Background(), SettingsInput{StepUpParkExpiryMinutes: 4320}); err != nil {
		t.Fatal(err)
	}
	if got := parkedLifetime(t, f, now, "late"); got != 72*time.Hour {
		t.Fatalf("parked lifetime after the second change = %s, want 72h", got)
	}
	if first != time.Hour {
		t.Fatalf("a request parked before the change = %s, want it kept at 1h", first)
	}
}

func TestParkedExpiryOutOfRangeIsRefused(t *testing.T) {
	f := newFixture(t, allowAll{})
	for _, minutes := range []int{0, 14, 4321, -5} {
		if _, err := f.svc.UpdateSettings(context.Background(), SettingsInput{StepUpParkExpiryMinutes: minutes}); !errors.Is(err, ErrSettingOutOfRange) {
			t.Fatalf("%d minutes = %v, want ErrSettingOutOfRange", minutes, err)
		}
	}
	h := &Handler{app: &router.AppDeps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), AuditLog: audit.NewLogger(f.db, "s")}, svc: f.svc}
	put := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPut, "/api/approvals/settings", strings.NewReader(body)).WithContext(asUser("admin"))
		rec := httptest.NewRecorder()
		h.HandleUpdateSettings(rec, r)
		return rec
	}
	if rec := put(`{"stepUpParkExpiryMinutes":4321}`); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), string(ErrParkExpiryOutOfRange)) {
		t.Fatalf("PUT 4321 = %d %s", rec.Code, rec.Body.String())
	}
	if s, err := f.svc.Settings(context.Background()); err != nil || s.StepUpParkExpiryMinutes != 60 {
		t.Fatalf("a refused value was stored: %+v %v", s, err)
	}
	if rec := put(`{"stepUpParkExpiryMinutes":90}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"stepUpParkExpiryMinutes":90`) {
		t.Fatalf("PUT 90 = %d %s", rec.Code, rec.Body.String())
	}
	var action string
	if err := f.db.QueryRow(`SELECT action FROM audit_logs WHERE action = ? LIMIT 1`, AuditActionSettingsUpdated).Scan(&action); err != nil {
		t.Fatalf("the change was not audited: %v", err)
	}
}
