// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

const (
	testAccount = "0123456789abcdef0123456789abcdef"
	testZone    = "fedcba9876543210fedcba9876543210"
	testTunnel  = "11111111-2222-3333-4444-555555555555"
	testToken   = "cf-secret-api-token"
	testMarker  = "mcharbor-tunnel:exp1"
)

// fakeCF is an in-memory Cloudflare API: one tunnel configuration and one zone of DNS records.
type fakeCF struct {
	t       *testing.T
	config  map[string]json.RawMessage
	records map[string]*dnsRecord // by id
	puts    int
	posts   int
	deletes int
	failAll bool
	failDNS bool
	// onDNS runs when a DNS record is about to be created, to stage an edit someone else makes meanwhile.
	onDNS func()
}

func newFakeCF(t *testing.T) (*fakeCF, *cfClient) {
	t.Helper()
	f := &fakeCF{t: t, records: map[string]*dnsRecord{}, config: map[string]json.RawMessage{
		"ingress":      json.RawMessage(`[{"service":"http_status:404"}]`),
		"warp-routing": json.RawMessage(`{"enabled":true}`),
	}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, &cfClient{base: srv.URL, token: testToken, hc: srv.Client()}
}

func (f *fakeCF) setRules(rules string) { f.config["ingress"] = json.RawMessage(rules) }

func (f *fakeCF) reply(w http.ResponseWriter, status int, ok bool, result any, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	env := map[string]any{"success": ok, "result": result}
	if !ok {
		env["errors"] = []map[string]any{{"code": 1003, "message": msg}}
	}
	_ = json.NewEncoder(w).Encode(env)
}

func (f *fakeCF) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+testToken {
		f.reply(w, http.StatusUnauthorized, false, nil, "bad token")
		return
	}
	if f.failAll {
		f.reply(w, http.StatusBadRequest, false, nil, "Invalid hostname")
		return
	}
	cfgPath := "/accounts/" + testAccount + "/cfd_tunnel/" + testTunnel + "/configurations"
	zone := "/zones/" + testZone + "/dns_records"
	switch {
	case r.URL.Path == cfgPath && r.Method == http.MethodGet:
		f.reply(w, 200, true, map[string]any{"config": f.config}, "")
	case r.URL.Path == cfgPath && r.Method == http.MethodPut:
		var body struct {
			Config map[string]json.RawMessage `json:"config"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.config = body.Config
		f.puts++
		f.reply(w, 200, true, map[string]any{"config": f.config}, "")
	case r.URL.Path == zone && r.Method == http.MethodGet:
		out := []*dnsRecord{}
		for _, rec := range f.records {
			if rec.Name == r.URL.Query().Get("name") {
				out = append(out, rec)
			}
		}
		f.reply(w, 200, true, out, "")
	case r.URL.Path == zone && r.Method == http.MethodPost:
		if f.onDNS != nil {
			f.onDNS()
		}
		if f.failDNS {
			f.reply(w, 400, false, nil, "record quota exceeded")
			return
		}
		var rec dnsRecord
		_ = json.NewDecoder(r.Body).Decode(&rec)
		rec.ID = "rec-" + rec.Name
		f.records[rec.ID] = &rec
		f.posts++
		f.reply(w, 200, true, rec, "")
	case strings.HasPrefix(r.URL.Path, zone+"/") && r.Method == http.MethodGet:
		if rec, ok := f.records[strings.TrimPrefix(r.URL.Path, zone+"/")]; ok {
			f.reply(w, 200, true, rec, "")
			return
		}
		f.reply(w, 404, false, nil, "record not found")
	case strings.HasPrefix(r.URL.Path, zone+"/") && r.Method == http.MethodDelete:
		delete(f.records, strings.TrimPrefix(r.URL.Path, zone+"/"))
		f.deletes++
		f.reply(w, 200, true, map[string]string{}, "")
	default:
		f.t.Errorf("unexpected cloudflare call %s %s", r.Method, r.URL.Path)
		f.reply(w, 404, false, nil, "not found")
	}
}

func (f *fakeCF) rules() []ingressRule {
	var rules []ingressRule
	if err := json.Unmarshal(f.config["ingress"], &rules); err != nil {
		f.t.Fatal(err)
	}
	return rules
}

var testScope = cfScope{Account: testAccount, Tunnel: testTunnel, Zone: testZone}

func TestExposeAddsTheRuleBeforeTheCatchAllAndCreatesAMarkedCNAME(t *testing.T) {
	f, c := newFakeCF(t)
	id, err := c.Expose(context.Background(), testScope, "app.example.com", "http://web:8080", testMarker)
	if err != nil {
		t.Fatal(err)
	}
	rules := f.rules()
	if len(rules) != 2 || rules[0].Hostname != "app.example.com" || rules[0].Service != "http://web:8080" {
		t.Fatalf("rules = %+v", rules)
	}
	if !isCatchAll(rules[1]) || rules[1].Service != catchAllService {
		t.Fatalf("catch-all must stay last: %+v", rules)
	}
	if string(f.config["warp-routing"]) != `{"enabled":true}` {
		t.Fatalf("a key the plugin does not own was dropped: %v", f.config)
	}
	rec := f.records[id]
	if id == "" || rec == nil || rec.Type != "CNAME" || rec.Content != testTunnel+".cfargotunnel.com" || rec.Comment != testMarker {
		t.Fatalf("id %q dns record = %+v", id, rec)
	}
}

func TestExposeKeepsEveryForeignRuleAndTheExistingCatchAll(t *testing.T) {
	f, c := newFakeCF(t)
	f.setRules(`[{"hostname":"old.example.com","service":"http://old:80"},` +
		`{"path":"/api","service":"http://api:80"},{"service":"http://legacy:8000"}]`)
	if _, err := c.Expose(context.Background(), testScope, "app.example.com", "http://web:8080", testMarker); err != nil {
		t.Fatal(err)
	}
	want := []ingressRule{
		{Hostname: "old.example.com", Service: "http://old:80"},
		{Path: "/api", Service: "http://api:80"},
		{Hostname: "app.example.com", Service: "http://web:8080"},
		{Service: "http://legacy:8000"},
	}
	if got := f.rules(); !reflect.DeepEqual(got, want) {
		t.Fatalf("rules = %+v, want %+v", got, want)
	}
}

func TestExposeRefusesAHostnameThatAlreadyHasAnIngressRuleAndWritesNothing(t *testing.T) {
	f, c := newFakeCF(t)
	f.setRules(`[{"hostname":"app.example.com","service":"http://theirs:80"},{"service":"http_status:404"}]`)
	_, err := c.Expose(context.Background(), testScope, "app.example.com", "http://web:80", testMarker)
	if !errors.Is(err, ErrForeignRule) || !strings.Contains(err.Error(), "app.example.com") {
		t.Fatalf("err = %v", err)
	}
	if f.puts != 0 || f.posts != 0 {
		t.Fatalf("changed something: puts=%d posts=%d", f.puts, f.posts)
	}
	if got := f.rules(); got[0].Service != "http://theirs:80" {
		t.Fatalf("the foreign rule was altered: %+v", got)
	}
}

func TestExposeRefusesAHostnameThatAlreadyHasAnyDNSRecordAndWritesNothing(t *testing.T) {
	for name, rec := range map[string]dnsRecord{
		"cname elsewhere":          {ID: "x", Type: "CNAME", Name: "app.example.com", Content: "other.example.net"},
		"a record":                 {ID: "y", Type: "A", Name: "app.example.com", Content: "203.0.113.4"},
		"cname to this tunnel too": {ID: "z", Type: "CNAME", Name: "app.example.com", Content: testTunnel + ".cfargotunnel.com"},
	} {
		f, c := newFakeCF(t)
		f.records[rec.ID] = &dnsRecord{ID: rec.ID, Type: rec.Type, Name: rec.Name, Content: rec.Content}
		_, err := c.Expose(context.Background(), testScope, "app.example.com", "http://web:80", testMarker)
		if !errors.Is(err, ErrForeignDNS) || !strings.Contains(err.Error(), "app.example.com") {
			t.Fatalf("%s: err = %v", name, err)
		}
		if f.puts != 0 || f.posts != 0 || f.deletes != 0 || f.records[rec.ID].Content != rec.Content {
			t.Fatalf("%s: touched something (puts=%d posts=%d deletes=%d)", name, f.puts, f.posts, f.deletes)
		}
	}
}

func TestExposeTakesTheRuleBackOutWhenTheDNSRecordCannotBeCreated(t *testing.T) {
	f, c := newFakeCF(t)
	f.failDNS = true
	before := string(f.config["ingress"])
	if _, err := c.Expose(context.Background(), testScope, "app.example.com", "http://web:80", testMarker); err == nil {
		t.Fatal("expected the DNS failure to be reported")
	}
	if got := f.rules(); len(got) != 1 || got[0].Service != catchAllService {
		t.Fatalf("rule left behind: %+v (was %s)", got, before)
	}
	if f.puts != 2 {
		t.Fatalf("expected the rule written then taken out, puts = %d", f.puts)
	}
}

func TestTheRollbackKeepsAnEditMadeBysomeoneElseMeanwhile(t *testing.T) {
	f, c := newFakeCF(t)
	f.failDNS = true
	f.onDNS = func() {
		// Another operator adds a rule between our write and the failed DNS call.
		f.setRules(`[{"hostname":"app.example.com","service":"http://web:80"},` +
			`{"hostname":"late.example.com","service":"http://late:80"},{"service":"http_status:404"}]`)
	}
	if _, err := c.Expose(context.Background(), testScope, "app.example.com", "http://web:80", testMarker); err == nil {
		t.Fatal("expected the DNS failure to be reported")
	}
	want := []ingressRule{{Hostname: "late.example.com", Service: "http://late:80"}, {Service: catchAllService}}
	if got := f.rules(); !reflect.DeepEqual(got, want) {
		t.Fatalf("rules = %+v, want only our rule gone: %+v", got, want)
	}
}

func TestUnexposeRemovesOnlyItsOwnRuleAndMarkedRecord(t *testing.T) {
	f, c := newFakeCF(t)
	ctx := context.Background()
	f.setRules(`[{"hostname":"keep.example.com","service":"http://keep:80"},{"service":"http://legacy:8000"}]`)
	id, err := c.Expose(ctx, testScope, "app.example.com", "http://web:80", testMarker)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Unexpose(ctx, testScope, "app.example.com", "http://web:80", id, testMarker); err != nil {
		t.Fatal(err)
	}
	want := []ingressRule{{Hostname: "keep.example.com", Service: "http://keep:80"}, {Service: "http://legacy:8000"}}
	if got := f.rules(); !reflect.DeepEqual(got, want) {
		t.Fatalf("rules = %+v", got)
	}
	if len(f.records) != 0 || f.deletes != 1 {
		t.Fatalf("records = %v deletes = %d", f.records, f.deletes)
	}
}

func TestUnexposeLeavesAForeignRuleAndAForeignRecordAlone(t *testing.T) {
	f, c := newFakeCF(t)
	ctx := context.Background()
	f.setRules(`[{"hostname":"app.example.com","service":"http://theirs:80"},{"service":"http_status:404"}]`)
	f.records["r1"] = &dnsRecord{ID: "r1", Type: "CNAME", Name: "app.example.com", Content: testTunnel + ".cfargotunnel.com", Comment: "created by hand"}
	if err := c.Unexpose(ctx, testScope, "app.example.com", "http://web:80", "r1", testMarker); err != nil {
		t.Fatal(err)
	}
	if f.records["r1"] == nil || f.deletes != 0 {
		t.Fatal("deleted a DNS record whose comment is not this exposure's marker")
	}
	if got := f.rules(); len(got) != 2 || got[0].Service != "http://theirs:80" {
		t.Fatalf("removed a rule this exposure did not write: %+v", got)
	}
}

func TestSetServiceSwitchesOnlyOurRuleAndKeepsTheHostnameAndRecord(t *testing.T) {
	f, c := newFakeCF(t)
	ctx := context.Background()
	f.setRules(`[{"hostname":"keep.example.com","service":"http://keep:80"},{"service":"http://legacy:8000"}]`)
	if _, err := c.Expose(ctx, testScope, "app.example.com", "http://web:80", testMarker); err != nil {
		t.Fatal(err)
	}
	if err := c.SetService(ctx, testScope, "app.example.com", "http://web:80", suspendedService); err != nil {
		t.Fatal(err)
	}
	want := []ingressRule{
		{Hostname: "keep.example.com", Service: "http://keep:80"},
		{Hostname: "app.example.com", Service: suspendedService},
		{Service: "http://legacy:8000"},
	}
	if got := f.rules(); !reflect.DeepEqual(got, want) {
		t.Fatalf("rules = %+v, want %+v", got, want)
	}
	if len(f.records) != 1 || f.deletes != 0 {
		t.Fatalf("the DNS record must survive a suspension: %v", f.records)
	}
	if err := c.SetService(ctx, testScope, "app.example.com", suspendedService, "http://web:80"); err != nil {
		t.Fatal(err)
	}
	if got := f.rules(); got[1].Service != "http://web:80" {
		t.Fatalf("not switched back: %+v", got)
	}
}

func TestSetServiceLeavesARuleSomeoneElseRewrote(t *testing.T) {
	f, c := newFakeCF(t)
	f.setRules(`[{"hostname":"app.example.com","service":"http://theirs:9000"},{"service":"http_status:404"}]`)
	before := f.puts
	if err := c.SetService(context.Background(), testScope, "app.example.com", "http://web:80", suspendedService); err != nil {
		t.Fatal(err)
	}
	if f.puts != before || f.rules()[0].Service != "http://theirs:9000" {
		t.Fatalf("a rule that is not ours was changed: puts=%d %+v", f.puts-before, f.rules())
	}
}

func TestUnexposeWithAMissingRecordStillRemovesTheRule(t *testing.T) {
	f, c := newFakeCF(t)
	ctx := context.Background()
	if _, err := c.Expose(ctx, testScope, "app.example.com", "http://web:80", testMarker); err != nil {
		t.Fatal(err)
	}
	f.records = map[string]*dnsRecord{}
	if err := c.Unexpose(ctx, testScope, "app.example.com", "http://web:80", "rec-app.example.com", testMarker); err != nil {
		t.Fatal(err)
	}
	if got := f.rules(); len(got) != 1 {
		t.Fatalf("rules = %+v", got)
	}
}

func TestAPIErrorsCarryTheCodeAndNeverTheToken(t *testing.T) {
	f, c := newFakeCF(t)
	f.failAll = true
	_, err := c.Expose(context.Background(), testScope, "app.example.com", "http://web:80", testMarker)
	var ce *cfError
	if !errors.As(err, &ce) || ce.Code != 1003 || ce.Message != "Invalid hostname" {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), testToken) {
		t.Fatalf("token leaked into %q", err)
	}
	c.token = "wrong"
	f.failAll = false
	if err := c.Check(context.Background(), testScope); !errors.As(err, &ce) || ce.Status != http.StatusUnauthorized {
		t.Fatalf("bad token: %v", err)
	}
}
