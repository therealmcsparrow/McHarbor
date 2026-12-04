// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// fakeAccess allows an environment when it is listed, for every kind.
type fakeAccess struct{ allow map[string]bool }

func (f fakeAccess) CanView(_ context.Context, _, envID, _ string) (bool, error) {
	return f.allow[envID], nil
}

func seedSecond(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO environments (id, name) VALUES ('env-2', 'second')`); err != nil {
		t.Fatalf("seed: %v", err)
	}
}

func mixedInput(slug string) PageInput {
	in := input(slug, false)
	in.Items = append(in.Items, ItemInput{Kind: KindStack, EnvironmentID: "env-2", Ref: "web", DisplayName: "Web"})
	return in
}

func TestItemsInUnviewableEnvironmentsAreRefused(t *testing.T) {
	svc, db := newTestService(t)
	seedSecond(t, db)
	ctx := context.Background()
	in := mixedInput("mixed")
	if _, err := svc.Create(ctx, in, "a", "u1"); !errors.Is(err, ErrEnvironmentForbidden) {
		t.Fatalf("create: want forbidden, got %v", err)
	}
	ok, err := svc.Create(ctx, input("ok", false), "a", "u1")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Update(ctx, ok.ID, in, "u1"); !errors.Is(err, ErrEnvironmentForbidden) {
		t.Fatalf("update: want forbidden, got %v", err)
	}
	svc.access = fakeAccess{allow: map[string]bool{"env-1": true, "env-2": true}}
	if _, err := svc.Create(ctx, in, "a", "u1"); err != nil {
		t.Fatalf("with the key the same page must be accepted: %v", err)
	}
}

func TestHiddenItemsAreOmittedAndSurviveAnUpdate(t *testing.T) {
	svc, db := newTestService(t)
	seedSecond(t, db)
	ctx := context.Background()
	svc.access = fakeAccess{allow: map[string]bool{"env-1": true, "env-2": true}}
	p, err := svc.Create(ctx, mixedInput("both"), "a", "admin")
	if err != nil {
		t.Fatal(err)
	}
	svc.access = fakeAccess{allow: map[string]bool{"env-1": true}}
	got, err := svc.Get(ctx, p.ID, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 || got.HiddenItems != 1 || got.Items[0].EnvironmentID != "env-1" {
		t.Fatalf("get: %+v", got)
	}
	list, err := svc.List(ctx, "u1")
	if err != nil || len(list) != 1 || len(list[0].Items) != 1 || list[0].HiddenItems != 1 {
		t.Fatalf("list: %+v %v", list, err)
	}
	pv, err := svc.Preview(ctx, p.ID, "u1")
	if err != nil || len(pv.Components) != 1 {
		t.Fatalf("preview must show only viewable items: %+v %v", pv, err)
	}
	edit := input("both", false)
	edit.Title = "Renamed"
	if _, _, err := svc.Update(ctx, p.ID, edit, "u1"); err != nil {
		t.Fatal(err)
	}
	svc.access = fakeAccess{allow: map[string]bool{"env-1": true, "env-2": true}}
	full, err := svc.Get(ctx, p.ID, "admin")
	if err != nil || len(full.Items) != 2 {
		t.Fatalf("the hidden item must survive an update by a narrower editor: %+v %v", full, err)
	}
}

func TestNilAccessDeniesEverything(t *testing.T) {
	svc, _ := newTestService(t)
	svc.access = nil
	if _, err := svc.Create(context.Background(), input("nil", false), "a", "u1"); !errors.Is(err, ErrEnvironmentForbidden) {
		t.Fatalf("want forbidden, got %v", err)
	}
}

type hookHealth struct{ before func() }

func (b hookHealth) Health(context.Context, []Target, int, time.Time) ([]TargetHealth, error) {
	b.before()
	return nil, nil
}

func TestRenderStartedBeforeAWriteIsNotCached(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, err := svc.Create(ctx, input("race", true), "a", "u1"); err != nil {
		t.Fatal(err)
	}
	svc.health = hookHealth{before: svc.forget}
	if _, err := svc.Public(ctx, "race"); err != nil {
		t.Fatal(err)
	}
	svc.mu.Lock()
	n := len(svc.cache)
	svc.mu.Unlock()
	if n != 0 {
		t.Fatal("a render that began before forget must not be cached")
	}
}

func TestConcurrentMissesShareOneRender(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, err := svc.Create(ctx, input("burst", true), "a", "u1"); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	var mu sync.Mutex
	calls := 0
	svc.health = hookHealth{before: func() {
		mu.Lock()
		calls++
		mu.Unlock()
		<-release
	}}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := svc.Public(ctx, "burst"); err != nil {
				t.Error(err)
			}
		}()
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		svc.mu.Lock()
		_, started := svc.flights["burst"]
		svc.mu.Unlock()
		if started {
			break
		}
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	if calls != 1 {
		t.Fatalf("want one render, got %d", calls)
	}
}

func TestLimiterKeyGroupsIPv6ByPrefix(t *testing.T) {
	a := limiterKey("2001:db8:1:2:aaaa::1", "")
	b := limiterKey("2001:db8:1:2:bbbb::9", "")
	c := limiterKey("2001:db8:1:3::1", "")
	if a != b || a == c {
		t.Fatalf("same /64 must share a key and another /64 must not: %s %s %s", a, b, c)
	}
	if limiterKey("", "192.0.2.10:1234") != "192.0.2.10" {
		t.Fatal("IPv4 must stay per address")
	}
}

func TestUpdateReportsPreviousPublishedState(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	p, err := svc.Create(ctx, input("aud", false), "a", "u1")
	if err != nil {
		t.Fatal(err)
	}
	got, was, err := svc.Update(ctx, p.ID, input("aud", true), "u1")
	if err != nil || was || !got.Published {
		t.Fatalf("update must report the previous state so the handler can audit the flip: %v %v %v", was, got, err)
	}
}

func TestPublishViaUpdateIsAuditedAtWarning(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	p, err := svc.Create(ctx, input("audited", false), "a", "u1")
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{app: &router.AppDeps{AuditLog: audit.NewLogger(db, "test-secret")}, service: svc}
	body, err := json.Marshal(input("audited", true))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPut, "/status-pages/"+p.ID, bytes.NewReader(body))
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "alice"}))
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", p.ID)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	rec := httptest.NewRecorder()
	h.HandleUpdate(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("update: %d %s", rec.Code, rec.Body)
	}
	var severity string
	if err := db.QueryRow(`SELECT severity FROM audit_logs WHERE action = 'status_page.publish'`).Scan(&severity); err != nil {
		t.Fatalf("publishing through an update must leave a publish entry: %v", err)
	}
	if severity != "warning" {
		t.Fatalf("severity %q", severity)
	}
}
