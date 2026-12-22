// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
)

const settingsTable = `CREATE TABLE plugin_addon_demo_settings (id TEXT PRIMARY KEY, settings TEXT, token TEXT)`

// demoDeclarations parses an encrypted-columns declaration the way the loader does, so the
// sweep is tested against what a real plugin.yaml produces.
func demoDeclarations(t *testing.T, paths ...string) []plugincaps.Capability {
	t.Helper()
	quoted := make([]string, len(paths))
	for i, p := range paths {
		quoted[i] = `"` + p + `"`
	}
	manifest := "slug: addon-demo\ncontributes:\n  capabilities:\n" +
		"    - kind: encrypted-columns\n      table: plugin_addon_demo_settings\n      columns:\n" +
		"        - name: settings\n          json_paths: [" + strings.Join(quoted, ", ") + "]\n" +
		"        - name: gone\n"
	caps, err := plugincaps.Parse("addon-demo", []byte(manifest))
	if err != nil {
		t.Fatal(err)
	}
	return caps
}

// splitPaths turns declared paths into the segments a rule carries.
func splitPaths(t *testing.T, paths ...string) [][]string {
	t.Helper()
	out := make([][]string, len(paths))
	for i, p := range paths {
		segs, err := plugincaps.ParseJSONPath(p)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = segs
	}
	return out
}

// TestPluginJSONRewriteRoundTrip re-seals the values at declared paths inside a JSON cell and
// checks the rest of the cell is kept as written: key order, a 20-digit number, a plaintext
// sibling, and a stale value at an undeclared path, which is left and counted as unconverted.
func TestPluginJSONRewriteRoundTrip(t *testing.T) {
	e := newRekeyEnv(t)
	oldKid := e.enc.ActiveKid()
	pw, h1, other := e.seal("pw"), e.seal("h1"), e.seal("other")
	v1, err := e.enc.EncryptMaster("legacy")
	if err != nil {
		t.Fatal(err)
	}
	newKid := e.rotate()
	cell := `{"name":"x", "n":12345678901234567890,"auth":{"password":"` + pw + `"},` +
		`"headers":[{"k":"a","value":"` + h1 + `"},{"k":"b","value":"plain"},{"k":"c","value":"` + v1 + `"}],` +
		`"other":"` + other + `"}`
	rs := resealer{enc: e.enc, active: newKid}

	r := rs.pluginJSON(cell, splitPaths(t, "auth.password", "headers.*.value"))
	if r.err != nil || !r.changed {
		t.Fatalf("changed=%v err=%v, want a rewrite", r.changed, r.err)
	}
	if !r.unconverted {
		t.Error("the stale value at the undeclared path must be counted as unconverted")
	}
	if !strings.HasPrefix(r.value, `{"name":"x", "n":12345678901234567890,"auth":{"password":"enc:v2:`+newKid+`:`) {
		t.Errorf("the cell was not kept as written around the rewrite: %s", r.value)
	}
	if !strings.Contains(r.value, `"other":"`+other+`"`) {
		t.Error("a value at an undeclared path must be left as it is")
	}
	var got struct {
		Auth    struct{ Password string }
		Headers []struct{ K, Value string }
	}
	if err := json.Unmarshal([]byte(r.value), &got); err != nil {
		t.Fatalf("the rewritten cell is not JSON: %v", err)
	}
	e.opensUnder(got.Auth.Password, newKid, "pw")
	e.opensUnder(got.Headers[0].Value, newKid, "h1")
	e.opensUnder(got.Headers[2].Value, newKid, "legacy")
	if got.Headers[1].Value != "plain" {
		t.Errorf("a plaintext value at a declared path must stay plaintext, got %q", got.Headers[1].Value)
	}
	if !containsKid(r.kids, oldKid) {
		t.Errorf("kids = %v, want the old key %s recorded for the retire check", r.kids, oldKid)
	}

	again := rs.pluginJSON(r.value, splitPaths(t, "auth.password", "headers.*.value"))
	if again.changed || again.err != nil {
		t.Errorf("a second pass must find nothing to do: changed=%v err=%v", again.changed, again.err)
	}

	if bad := rs.pluginJSON(`not json `+pw, splitPaths(t, "auth.password")); bad.err == nil || failReason(bad.err) != errNotJSON.Error() {
		t.Errorf("a declared JSON column that is not JSON must fail with %q, got %v", errNotJSON, bad.err)
	}
	if whole := rs.pluginJSON("  "+pw+"\n", splitPaths(t, "auth.password")); !whole.changed {
		t.Error("a whole sealed value in a declared JSON column must still be re-sealed")
	}
}

func containsKid(kids []string, kid string) bool {
	for _, k := range kids {
		if k == kid {
			return true
		}
	}
	return false
}

// TestPluginJSONEscapedLiteralFallsBack re-encodes the cell when the stored literal is escaped in
// a way the splice cannot match, instead of writing a cell that lost the new value.
func TestPluginJSONEscapedLiteralFallsBack(t *testing.T) {
	e := newRekeyEnv(t)
	pw := e.seal("pw")
	newKid := e.rotate()
	escaped := strings.Replace(pw, "enc:v2:", `enc:v2\u003a`, 1)
	rs := resealer{enc: e.enc, active: newKid}
	r := rs.pluginJSON(`{"auth":{"password":"`+escaped+`"},"n":1.50}`, splitPaths(t, "auth.password"))
	if r.err != nil || !r.changed {
		t.Fatalf("changed=%v err=%v", r.changed, r.err)
	}
	var got struct {
		Auth struct{ Password string }
		N    json.Number
	}
	if err := json.Unmarshal([]byte(r.value), &got); err != nil {
		t.Fatal(err)
	}
	e.opensUnder(got.Auth.Password, newKid, "pw")
	if got.N != "1.50" {
		t.Errorf("a re-encoded cell must keep a number's text, got %s", got.N)
	}
}

// TestDeclaredJSONColumnDiscovered checks a declaration turns a discovered column into a JSON
// rule with parsed paths, leaves undeclared columns as plain plugin rules, and reports a declared
// column the table does not have.
func TestDeclaredJSONColumnDiscovered(t *testing.T) {
	e := newRekeyEnv(t)
	e.exec(settingsTable)
	disc, err := DiscoverPluginRules(context.Background(), e.db, db.DriverSQLite, Registry(), demoDeclarations(t, "auth.password", "headers.*.value"))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Rule{}
	for _, r := range disc.Rules {
		got[r.Name()] = r
	}
	if r := got["plugin_addon_demo_settings.settings"]; r.Kind != RulePluginJSON || len(r.JSONPaths) != 2 || strings.Join(r.JSONPaths[1], "/") != "headers/*/value" {
		t.Errorf("declared column rule = %+v, want a JSON rule with both paths", r)
	}
	if r := got["plugin_addon_demo_settings.token"]; r.Kind != RulePlugin {
		t.Errorf("an undeclared column of a declared table stays a plain plugin rule, got %s", r.Kind)
	}
	if len(disc.Undeclared) != 1 || disc.Undeclared[0] != "plugin_addon_demo_settings.gone" {
		t.Errorf("undeclared = %v, want the missing declared column reported", disc.Undeclared)
	}
}

// TestDeclaredKeysWalkAKeylessTable uses a declaration's keys only where every column exists.
func TestDeclaredKeysWalkAKeylessTable(t *testing.T) {
	cols := []columnType{{"tenant", "TEXT"}, {"seq", "INTEGER"}, {"blob", "TEXT"}}
	keys, ints := declaredKeys([]string{"tenant", "seq"}, cols)
	if strings.Join(keys, ",") != "tenant,seq" || len(ints) != 2 || ints[0] || !ints[1] {
		t.Errorf("keys=%v ints=%v, want tenant,seq with seq an integer", keys, ints)
	}
	if keys, _ := declaredKeys([]string{"tenant", "missing"}, cols); keys != nil {
		t.Errorf("a declared key the table lacks must leave the table unwalkable, got %v", keys)
	}
}

// TestNestedValuesSweptCensusedAndRetired runs the worker over a declared JSON column: values at
// declared paths move to the new key, the census counts nested values before the sweep, a stale
// value at an undeclared path keeps the old key from retiring, and once it is gone the key retires.
func TestNestedValuesSweptCensusedAndRetired(t *testing.T) {
	e := newRekeyEnv(t)
	e.exec(settingsTable)
	e.w.declared = func() []plugincaps.Capability { return demoDeclarations(t, "auth.password", "headers.*.value") }
	oldKid := e.enc.ActiveKid()
	e.exec(`INSERT INTO plugin_addon_demo_settings (id, settings) VALUES ('a', ?)`,
		`{"auth":{"password":"`+e.seal("pw")+`"},"headers":[{"value":"`+e.seal("h")+`"}]}`)
	e.exec(`INSERT INTO plugin_addon_demo_settings (id, settings) VALUES ('b', ?)`,
		`{"auth":{"password":"plain"},"stray":"`+e.seal("stray")+`"}`)
	newKid := e.rotate()

	rule := Rule{Table: "plugin_addon_demo_settings", Keys: []string{"id"}, Value: "settings"}
	left, err := e.w.census(context.Background(), db.DriverSQLite, oldKid, []Rule{rule}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if left != 2 {
		t.Errorf("census = %d, want both rows counted for their nested values", left)
	}

	e.tick()
	var got struct {
		Auth    struct{ Password string }
		Headers []struct{ Value string }
	}
	if err := json.Unmarshal([]byte(e.cell("plugin_addon_demo_settings", "settings", "a")), &got); err != nil {
		t.Fatal(err)
	}
	e.opensUnder(got.Auth.Password, newKid, "pw")
	e.opensUnder(got.Headers[0].Value, newKid, "h")
	run := e.latest()
	if run.PluginUnconverted != 1 || run.Failed != 0 || run.Done != 1 {
		t.Errorf("run = %+v, want 1 done and the stray value counted unconverted", run)
	}

	e.clock = e.clock.Add(10 * time.Minute)
	e.tick()
	e.clock = e.clock.Add(10 * time.Minute)
	e.tick()
	if state, clean := e.keyState(oldKid); state != encryption.StateRetiring || clean.Valid {
		t.Fatalf("old key = %s clean_since=%v; a nested value still under it must hold it retiring", state, clean)
	}

	e.exec(`UPDATE plugin_addon_demo_settings SET settings = '{"auth":{"password":"plain"}}' WHERE id = 'b'`)
	e.clock = e.clock.Add(10 * time.Minute)
	e.tick()
	e.clock = e.clock.Add(10 * time.Minute)
	e.tick()
	if state, _ := e.keyState(oldKid); state != encryption.StateRetired {
		t.Errorf("old key = %s, want retired once no nested value uses it", state)
	}
}
