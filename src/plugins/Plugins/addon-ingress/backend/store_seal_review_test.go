// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

type recLog struct{ lines []string }

func (l *recLog) add(level, msg string, args []any) {
	l.lines = append(l.lines, fmt.Sprintf("%s %s %v", level, msg, args))
}
func (l *recLog) Info(msg string, args ...any)  { l.add("info", msg, args) }
func (l *recLog) Warn(msg string, args ...any)  { l.add("warn", msg, args) }
func (l *recLog) Error(msg string, args ...any) { l.add("error", msg, args) }
func (l *recLog) Debug(msg string, args ...any) { l.add("debug", msg, args) }
func (l *recLog) text() string                  { return strings.Join(l.lines, "\n") }

// breakToken makes the stored wake token of a route unreadable (a truncated ciphertext) and returns it.
func breakToken(t *testing.T, st *store, id string) string {
	t.Helper()
	raw := rawWakeToken(t, st, id)
	bad := raw[:len(raw)-6]
	if _, err := st.db.Exec(context.Background(), `UPDATE plugin_addon_ingress_routes SET wake_token = ? WHERE id = ?`, bad, id); err != nil {
		t.Fatal(err)
	}
	return bad
}

func TestOneUnreadableWakeTokenDoesNotBreakTheList(t *testing.T) {
	log := &recLog{}
	st := &store{db: sqlDB{openTestDB(t)}, enc: newTestEncryption(t), log: log}
	ctx := context.Background()
	for _, r := range []Route{sealRoute("good", "a.example.com", testWakeToken), sealRoute("bad", "b.example.com", testWakeToken)} {
		if err := st.insertRoute(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	bad := breakToken(t, st, "bad")
	all, err := st.routes(ctx, "env1")
	if err != nil || len(all) != 2 {
		t.Fatalf("routes() = (%d routes, %v), want both routes", len(all), err)
	}
	for _, r := range all {
		switch r.ID {
		case "good":
			if r.WakeToken != testWakeToken || r.LastError != "" {
				t.Errorf("good route = token %q, last_error %q", r.WakeToken, r.LastError)
			}
		case "bad":
			if r.WakeToken != "" || r.LastError == "" {
				t.Errorf("bad route = token %q, last_error %q, want blank token and an error", r.WakeToken, r.LastError)
			}
		}
	}
	if out := log.text(); !strings.Contains(out, "bad") || strings.Contains(out, testWakeToken) || strings.Contains(out, bad) {
		t.Errorf("log must name the route and never the value:\n%s", out)
	}
}

func TestARouteWithAnUnreadableWakeTokenCanBeDeletedAndParkedAgain(t *testing.T) {
	g, _ := sleepRig(t)
	ctx := context.Background()
	wake := SleepRequest{Project: "shop", WakeURL: "http://mcharbor:8705/api/stack-wake", Token: testWakeToken}
	if _, err := g.h.svc.Sleep(ctx, "env1", wake); err != nil {
		t.Fatal(err)
	}
	st := g.h.svc.st
	routes, err := st.routes(ctx, "env1")
	if err != nil {
		t.Fatal(err)
	}
	var shop, api Route
	for _, r := range routes {
		switch r.Host {
		case "shop.example.com":
			shop = r
		case "api.shop.example.com":
			api = r
		}
	}
	bad := breakToken(t, st, shop.ID)

	// The environment still lists, reloads and reports status.
	if _, err := g.h.svc.Routes(ctx, "env1"); err != nil {
		t.Fatalf("Routes with one unreadable token: %v", err)
	}
	if _, err := g.h.svc.Status(ctx, "env1"); err != nil {
		t.Fatalf("Status with one unreadable token: %v", err)
	}
	if err := g.h.svc.Resync(ctx, "env1"); err != nil {
		t.Fatalf("Resync with one unreadable token: %v", err)
	}
	// The unreadable value is never put in the config, and no guessed token takes its place.
	cfg := lastConfig(t, g)
	block := hostBlock(cfg, "shop.example.com")
	if strings.Contains(cfg, bad) || strings.Contains(block, "header_up X-McHarbor-Wake") {
		t.Errorf("the unreadable token reached the config:\n%s", block)
	}
	if !strings.Contains(hostBlock(cfg, "api.shop.example.com"), "header_up X-McHarbor-Wake {file./etc/caddy/wake/") {
		t.Error("the readable route lost its token")
	}

	// Parking again gives it a fresh token.
	fresh := strings.Repeat("Z", len(testWakeToken))
	wake.Token = fresh
	if _, err := g.h.svc.Sleep(ctx, "env1", wake); err != nil {
		t.Fatalf("re-parking: %v", err)
	}
	if got, err := st.route(ctx, "env1", shop.ID); err != nil || got.WakeToken != fresh || got.LastError != "" {
		t.Fatalf("after re-parking = (%q, %q, %v), want the fresh token", got.WakeToken, got.LastError, err)
	}

	// And an unreadable one can be deleted.
	breakToken(t, st, api.ID)
	if _, err := g.h.svc.DeleteRoute(ctx, "env1", api.ID); err != nil {
		t.Fatalf("DeleteRoute of a route with an unreadable token: %v", err)
	}
	if _, err := st.route(ctx, "env1", api.ID); !errors.Is(err, ErrRouteNotFound) {
		t.Fatalf("route still there: %v", err)
	}
}

// racingDB lets a test change the database between the backfill's read and its write.
type racingDB struct {
	sqlDB
	needle string
	hook   func()
	fired  bool
}

func (r *racingDB) Exec(ctx context.Context, q string, args ...any) (int64, error) {
	if !r.fired && strings.Contains(q, r.needle) {
		r.fired = true
		r.hook()
	}
	return r.sqlDB.Exec(ctx, q, args...)
}

func TestBackfillDoesNotOverwriteAWakeTokenSavedAfterItWasRead(t *testing.T) {
	raw := openTestDB(t)
	if _, err := raw.Exec(`INSERT INTO plugin_addon_ingress_routes
(id, environment_id, host, target, port, created_at, updated_at, sleep_project, wake_url, wake_token)
VALUES ('r1', 'env1', 'a.example.com', 'web', 80, '2026-01-01', '2026-01-01', 'shop', 'http://mcharbor:8705/api/stack-wake', ?)`, testWakeToken); err != nil {
		t.Fatal(err)
	}
	newer := strings.Repeat("N", len(testWakeToken))
	db := &racingDB{sqlDB: sqlDB{raw}, needle: "SET wake_token", hook: func() {
		if _, err := raw.Exec(`UPDATE plugin_addon_ingress_routes SET wake_token = ? WHERE id = 'r1'`, newer); err != nil {
			t.Error(err)
		}
	}}
	st := &store{db: db, enc: newTestEncryption(t)}
	n, err := st.sealExistingWakeTokens(context.Background())
	if err != nil || n != 0 {
		t.Fatalf("backfill = (%d, %v), want (0, nil): the value changed after it was read", n, err)
	}
	if got := rawWakeToken(t, st, "r1"); got != newer {
		t.Fatalf("stored wake_token = %q, want the newer value %q untouched", got, newer)
	}
}

func rawLastGood(t *testing.T, st *store, env string) string {
	t.Helper()
	rows, err := st.db.Query(context.Background(), `SELECT last_good_config FROM plugin_addon_ingress_controllers WHERE environment_id = ?`, env)
	if err != nil {
		t.Fatal(err)
	}
	defer closeQuietly(rows)
	if !rows.Next() {
		t.Fatalf("controller %s not found", env)
	}
	var v string
	if err := rows.Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestStoredConfigNeverContainsTheWakeToken(t *testing.T) {
	g, _ := sleepRig(t)
	ctx := context.Background()
	if _, err := g.h.svc.Sleep(ctx, "env1", SleepRequest{Project: "shop", WakeURL: "http://mcharbor:8705/api/stack-wake", Token: testWakeToken}); err != nil {
		t.Fatal(err)
	}
	// The applied config only references the token file; the token itself goes to the controller's 0600 file.
	if strings.Contains(lastConfig(t, g), testWakeToken) {
		t.Fatal("the applied config carries the plaintext token")
	}
	if len(g.eng.wake) == 0 {
		t.Fatal("no wake token file was written to the controller")
	}
	for id, tok := range g.eng.wake {
		if tok != testWakeToken || !strings.Contains(lastConfig(t, g), "{file./etc/caddy/wake/"+id+"}") {
			t.Fatalf("wake file %s = %q, want the token and a reference in the config", id, tok)
		}
	}
	st := g.h.svc.st
	if raw := rawLastGood(t, st, "env1"); strings.Contains(raw, testWakeToken) || !strings.HasPrefix(raw, "enc:") {
		t.Fatalf("stored last_good_config = %.60q, want sealed and free of the token", raw)
	}
	// It still reads back whole, for the rollback path.
	c, err := st.controller(ctx, "env1")
	if err != nil || c == nil || !strings.Contains(c.LastGood, "header_up X-McHarbor-Wake {file./etc/caddy/wake/") || strings.Contains(c.LastGood, testWakeToken) {
		t.Fatalf("controller() = (%v, %v), want the opened config", c, err)
	}
}

func TestPlaintextLastGoodConfigFromBeforeUpgradeStillReadsAndGetsSealed(t *testing.T) {
	db := openTestDB(t)
	st := &store{db: sqlDB{db}, enc: newTestEncryption(t)}
	ctx := context.Background()
	cfg := "{\n}\nhttps://a.example.com {\n\theader_up X-McHarbor-Wake " + testWakeToken + "\n}\n"
	if _, err := db.Exec(`INSERT INTO plugin_addon_ingress_controllers (id, environment_id, image, last_good_config, created_at, updated_at)
VALUES ('c1', 'env1', 'caddy', ?, '2026-01-01', '2026-01-01')`, cfg); err != nil {
		t.Fatal(err)
	}
	if c, err := st.controller(ctx, "env1"); err != nil || c.LastGood != cfg {
		t.Fatalf("legacy controller() = (%v, %v), want the plaintext config", c, err)
	}
	n, err := st.sealExistingConfigs(ctx)
	if err != nil || n != 1 {
		t.Fatalf("sealExistingConfigs() = (%d, %v), want (1, nil)", n, err)
	}
	if raw := rawLastGood(t, st, "env1"); strings.Contains(raw, testWakeToken) || !strings.HasPrefix(raw, "enc:") {
		t.Fatalf("stored last_good_config after backfill = %.60q", raw)
	}
	if c, err := st.controller(ctx, "env1"); err != nil || c.LastGood != cfg {
		t.Fatalf("controller() after backfill = (%v, %v)", c, err)
	}
	if n, err = st.sealExistingConfigs(ctx); err != nil || n != 0 {
		t.Fatalf("second backfill = (%d, %v), want (0, nil)", n, err)
	}
}

func TestConfigBackfillDoesNotOverwriteAConfigSavedAfterItWasRead(t *testing.T) {
	raw := openTestDB(t)
	if _, err := raw.Exec(`INSERT INTO plugin_addon_ingress_controllers (id, environment_id, image, last_good_config, created_at, updated_at)
VALUES ('c1', 'env1', 'caddy', 'old config', '2026-01-01', '2026-01-01')`); err != nil {
		t.Fatal(err)
	}
	db := &racingDB{sqlDB: sqlDB{raw}, needle: "SET last_good_config", hook: func() {
		if _, err := raw.Exec(`UPDATE plugin_addon_ingress_controllers SET last_good_config = 'newer config' WHERE id = 'c1'`); err != nil {
			t.Error(err)
		}
	}}
	st := &store{db: db, enc: newTestEncryption(t)}
	if n, err := st.sealExistingConfigs(context.Background()); err != nil || n != 0 {
		t.Fatalf("backfill = (%d, %v), want (0, nil)", n, err)
	}
	if got := rawLastGood(t, st, "env1"); got != "newer config" {
		t.Fatalf("stored last_good_config = %q, want the newer one untouched", got)
	}
}

func TestUnreadableLastGoodConfigIsDroppedNotFatal(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	log := &recLog{}
	writer := &store{db: sqlDB{db}, enc: newTestEncryption(t), log: log}
	if err := writer.saveController(ctx, Controller{EnvironmentID: "env1", Image: "caddy", LastGood: "cfg " + testWakeToken}); err != nil {
		t.Fatal(err)
	}
	other := &store{db: sqlDB{db}, enc: newTestEncryption(t), log: log}
	c, err := other.controller(ctx, "env1")
	if err != nil || c == nil || c.LastGood != "" || c.Image != "caddy" {
		t.Fatalf("controller() with the wrong key = (%+v, %v), want the controller with an empty last-good config", c, err)
	}
	if out := log.text(); !strings.Contains(out, "env1") || strings.Contains(out, testWakeToken) {
		t.Errorf("log = %q", out)
	}
}

func TestBackfillLogsHowManyRowsAreLeftAtTheCap(t *testing.T) {
	db := openTestDB(t)
	log := &recLog{}
	st := &store{db: sqlDB{db}, enc: newTestEncryption(t), log: log}
	for i := 0; i < sealBatchSize+3; i++ {
		if _, err := db.Exec(`INSERT INTO plugin_addon_ingress_routes
(id, environment_id, host, target, port, created_at, updated_at, sleep_project, wake_url, wake_token)
VALUES (?, 'env1', ?, 'web', 80, '2026-01-01', '2026-01-01', 'shop', 'http://mcharbor:8705/api/stack-wake', ?)`,
			fmt.Sprintf("r%05d", i), fmt.Sprintf("h%d.example.com", i), testWakeToken); err != nil {
			t.Fatal(err)
		}
	}
	n, err := st.sealExistingWakeTokens(context.Background())
	if err != nil || n != sealBatchSize {
		t.Fatalf("backfill = (%d, %v), want %d", n, err, sealBatchSize)
	}
	if out := log.text(); !strings.Contains(out, "warn") || !strings.Contains(out, "remaining 3") {
		t.Errorf("want a warning that 3 rows remain:\n%s", out)
	}
}
