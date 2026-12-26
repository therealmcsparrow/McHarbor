// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

var allowedKeys = map[string]bool{
	"title": true, "description": true, "state": true, "components": true, "incidents": true, "generatedAt": true,
	"name": true, "uptimePercent": true, "days": true, "date": true,
	"downMinutes": true, "degradedMinutes": true, "sla": true,
	"component": true, "resolved": true, "startedAt": true, "resolvedAt": true,
}

func collectKeys(v any, out map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			out[k] = true
			collectKeys(val, out)
		}
	case []any:
		for _, val := range x {
			collectKeys(val, out)
		}
	}
}

// TestProjectNeverCarriesNonDisplayFields generates pages whose every internal field
// holds a unique marker and proves no marker, and no unexpected key, reaches the body.
func TestProjectNeverCarriesNonDisplayFields(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	for n := 0; n < 200; n++ {
		page := Page{
			ID: fmt.Sprintf("SECRETID%d", n), Slug: fmt.Sprintf("secretslug%d", n),
			Title: "Title", Description: "Desc", ShowIncidents: rng.Intn(2) == 0,
			CreatedBy: fmt.Sprintf("secretuser%d", n),
		}
		var health []TargetHealth
		var incidents []TargetIncident
		for i := 0; i < rng.Intn(6); i++ {
			page.Items = append(page.Items, Item{
				ID: fmt.Sprintf("SECRETITEM%d-%d", n, i), Kind: KindStack,
				EnvironmentID: fmt.Sprintf("SECRETENV%d-%d", n, i), Ref: fmt.Sprintf("SECRETREF%d-%d", n, i),
				DisplayName: fmt.Sprintf("Service %d", i),
			})
			h := TargetHealth{Index: i, Current: []string{"up", "down", "degraded", "weird", ""}[rng.Intn(5)]}
			for d := 0; d < rng.Intn(40); d++ {
				total := rng.Intn(100)
				h.Days = append(h.Days, DaySample{Date: utcDay(now.AddDate(0, 0, -d)), Samples: total, Running: rng.Intn(total + 1), Unhealthy: rng.Intn(3)})
			}
			health = append(health, h)
			incidents = append(incidents, TargetIncident{Index: rng.Intn(8) - 1, StartedAt: now.Format(time.RFC3339), Resolved: rng.Intn(2) == 0})
		}
		raw, err := json.Marshal(Project(page, health, incidents, now))
		if err != nil {
			t.Fatal(err)
		}
		body := string(raw)
		for _, marker := range []string{"SECRET", "secretslug", "secretuser", "stack", "env-"} {
			if strings.Contains(strings.ToLower(body), strings.ToLower(marker)) {
				t.Fatalf("public body leaked %q: %s", marker, body)
			}
		}
		var decoded any
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatal(err)
		}
		keys := map[string]bool{}
		collectKeys(decoded, keys)
		for k := range keys {
			if !allowedKeys[k] {
				t.Fatalf("public body has unexpected key %q", k)
			}
		}
	}
}

func TestProjectStatesAreHonest(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	page := Page{Items: []Item{{DisplayName: "Web"}, {DisplayName: "API"}}}
	empty := Project(Page{}, nil, nil, now)
	if empty.State != StateUnknown {
		t.Fatalf("an empty page must not claim to be healthy, got %s", empty.State)
	}
	got := Project(page, []TargetHealth{{Index: 0, Current: "up"}, {Index: 1, Current: "down"}}, nil, now)
	if got.State != StateOutage || got.Components[0].State != StateOperational {
		t.Fatalf("worst state must lead: %+v", got)
	}
	if got.Components[0].UptimePercent != nil || len(got.Components[0].Days) != uptimeWindowDays {
		t.Fatalf("no samples means no percentage and a full strip of unknown days")
	}
}

func TestProjectHidesIncidentsWhenOff(t *testing.T) {
	now := time.Now()
	page := Page{ShowIncidents: false, Items: []Item{{DisplayName: "Web"}}}
	got := Project(page, nil, []TargetIncident{{Index: 0, StartedAt: "2026-12-01T00:00:00Z"}}, now)
	if len(got.Incidents) != 0 {
		t.Fatal("incidents must stay off unless the operator asked for them")
	}
}

func newTestService(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "sp.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() }) //nolint:errcheck // test teardown
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO environments (id, name) VALUES ('env-1', 'secret host name')`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return NewService(NewStore(database), nil, nil, defaultAccess()), database
}

func input(slug string, published bool) PageInput {
	return PageInput{Slug: slug, Title: "Status", Published: published, ShowIncidents: true,
		Items: []ItemInput{{Kind: KindContainer, EnvironmentID: "env-1", Ref: "db-prod-01", DisplayName: "Database"}}}
}

func publicRouter(svc *Service) http.Handler {
	h := &Handler{app: &router.AppDeps{}, service: svc}
	r := chi.NewRouter()
	r.With(publicRateLimit(nil)).Get("/api/public/status/{slug}", h.HandlePublic)
	return r
}

func get(h http.Handler, slug string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/public/status/"+slug, nil)
	req.RemoteAddr = "192.0.2.10:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestUnknownAndUnpublishedAreIdentical404(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, err := svc.Create(ctx, input("hidden", false), "admin", "u1"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, input("live", true), "admin", "u1"); err != nil {
		t.Fatal(err)
	}
	h := publicRouter(svc)
	unknown, unpublished, malformed := get(h, "nope"), get(h, "hidden"), get(h, "UP%20PER")
	for _, rec := range []*httptest.ResponseRecorder{unknown, unpublished, malformed} {
		if rec.Code != http.StatusNotFound {
			t.Fatalf("want 404, got %d", rec.Code)
		}
	}
	if unknown.Body.String() != unpublished.Body.String() || unknown.Body.String() != malformed.Body.String() {
		t.Fatalf("404 bodies differ:\n%s\n%s\n%s", unknown.Body, unpublished.Body, malformed.Body)
	}
	if unknown.Header().Get("Cache-Control") != unpublished.Header().Get("Cache-Control") {
		t.Fatal("404 headers differ")
	}
	live := get(h, "live")
	if live.Code != http.StatusOK {
		t.Fatalf("published page: %d", live.Code)
	}
	for _, leak := range []string{"env-1", "secret host name", "db-prod-01", "container"} {
		if strings.Contains(live.Body.String(), leak) {
			t.Fatalf("public response leaked %q: %s", leak, live.Body)
		}
	}
	if !strings.Contains(live.Body.String(), "Database") {
		t.Fatal("the operator's display name must appear")
	}
}

func TestWithdrawingTakesEffectAtOnce(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	p, err := svc.Create(ctx, input("flip", true), "admin", "u1")
	if err != nil {
		t.Fatal(err)
	}
	h := publicRouter(svc)
	if get(h, "flip").Code != http.StatusOK {
		t.Fatal("expected published")
	}
	if _, err := svc.SetPublished(ctx, p.ID, false); err != nil {
		t.Fatal(err)
	}
	if get(h, "flip").Code != http.StatusNotFound {
		t.Fatal("a cached copy must not outlive unpublishing")
	}
}

func TestPublicRouteIsRateLimited(t *testing.T) {
	svc, _ := newTestService(t)
	h := publicRouter(svc)
	var limited bool
	for i := 0; i < publicRequestsPerMinute+5; i++ {
		if get(h, "nope").Code == http.StatusTooManyRequests {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("the route must answer 429 once a client exceeds its budget")
	}
}

func TestValidation(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	cases := map[string]struct {
		mutate func(*PageInput)
		want   error
	}{
		"slug":        {func(in *PageInput) { in.Slug = "-bad" }, ErrInvalidSlug},
		"title":       {func(in *PageInput) { in.Title = " " }, ErrInvalidTitle},
		"kind":        {func(in *PageInput) { in.Items[0].Kind = "image" }, ErrInvalidItem},
		"display":     {func(in *PageInput) { in.Items[0].DisplayName = "" }, ErrInvalidItem},
		"environment": {func(in *PageInput) { in.Items[0].EnvironmentID = "nope" }, ErrUnknownEnvironment},
	}
	for name, c := range cases {
		in := input("valid", false)
		c.mutate(&in)
		if _, err := svc.Create(ctx, in, "a", "u1"); !errors.Is(err, c.want) {
			t.Fatalf("%s: want %v, got %v", name, c.want, err)
		}
	}
	if _, err := svc.Create(ctx, input("dup", false), "a", "u1"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, input("dup", false), "a", "u1"); !errors.Is(err, ErrSlugTaken) {
		t.Fatalf("duplicate slug: %v", err)
	}
}
