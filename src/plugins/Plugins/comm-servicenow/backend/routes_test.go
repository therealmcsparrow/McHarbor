// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeComms is a host comms handle that also hands out channel configs, as the current host does.
type fakeComms struct {
	cfgs  map[string]map[string]string
	code  string
	perms []string
}

type codedErr string

func (e codedErr) Error() string             { return "channel config " + string(e) }
func (e codedErr) ChannelConfigCode() string { return string(e) }

func (f *fakeComms) ChannelConfig(_ context.Context, id, permission string) (map[string]string, error) {
	f.perms = append(f.perms, permission)
	if f.code != "" {
		return nil, codedErr(f.code)
	}
	cfg, ok := f.cfgs[id]
	if !ok {
		return nil, codedErr("not_found")
	}
	return cfg, nil
}

// oldHostComms is an older host's comms handle: it sends, but has no ChannelConfig.
type oldHostComms struct{}

func (oldHostComms) Send() {}

func newRouteHandler(t *testing.T, comms any, h http.HandlerFunc) (*cliHandler, map[string]string) {
	t.Helper()
	client, cfg := newTestClient(t, h, nil)
	return &cliHandler{comms: func() any { return comms }, client: client}, cfg
}

type routeReply struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Code    string          `json:"code"`
	Detail  string          `json:"detail"`
	Error   string          `json:"error"`
}

func call(t *testing.T, h http.HandlerFunc, target string) (int, routeReply, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, target, nil))
	var out routeReply
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("reply %q: %v", rec.Body.String(), err)
	}
	return rec.Code, out, rec.Body.String()
}

func TestCLITestRunsTheReadOnlyProbe(t *testing.T) {
	var hits []string
	comms := &fakeComms{}
	h, cfg := newRouteHandler(t, comms, probeHandler(t, `{"result":[{"max_length":"100"}]}`, `{"result":[{"value":"Solution provided"}]}`, 0, &hits))
	comms.cfgs = map[string]map[string]string{"ch1": cfg}
	status, reply, body := call(t, h.handleTest, routeTest+"?channel=ch1")
	if status != http.StatusOK || !reply.Success || len(hits) != 3 {
		t.Fatalf("status %d hits %v: %s", status, hits, body)
	}
	if comms.perms[0] != usePermission {
		t.Fatalf("asked for %v", comms.perms)
	}
	if strings.Contains(body, "s3cret-pw") {
		t.Fatal("the reply carries the password")
	}
}

func TestCLITestCarriesTheOperatorMessage(t *testing.T) {
	var hits []string
	comms := &fakeComms{}
	h, cfg := newRouteHandler(t, comms, probeHandler(t, `{"result":[{"max_length":"40"}]}`, ``, 0, &hits))
	comms.cfgs = map[string]map[string]string{"ch1": cfg}
	status, reply, _ := call(t, h.handleTest, routeTest+"?channel=ch1")
	if status != http.StatusBadGateway || reply.Code != string(codeProviderRefused) || !strings.Contains(reply.Detail, "40 characters") {
		t.Fatalf("status %d code %q detail %q", status, reply.Code, reply.Detail)
	}
}

func TestCLIProbeReportsBothSettings(t *testing.T) {
	var hits []string
	comms := &fakeComms{}
	h, cfg := newRouteHandler(t, comms, probeHandler(t, `{"result":[{"max_length":"255"}]}`, `{"result":[]}`, 0, &hits))
	comms.cfgs = map[string]map[string]string{"ch1": cfg}
	status, reply, body := call(t, h.handleProbe, routeProbe+"?channel=ch1")
	if status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}
	var got probeReport
	if err := json.Unmarshal(reply.Data, &got); err != nil {
		t.Fatal(err)
	}
	if got.CorrelationIDLength == nil || *got.CorrelationIDLength != 255 || !*got.CorrelationIDFits {
		t.Fatalf("correlation %+v", got)
	}
	if got.CloseCodeActive == nil || *got.CloseCodeActive || got.CloseCode != "Solution provided" {
		t.Fatalf("close code %+v", got)
	}
}

func TestCLIProbeLeavesForbiddenMetadataUnknown(t *testing.T) {
	var hits []string
	comms := &fakeComms{}
	h, cfg := newRouteHandler(t, comms, probeHandler(t, ``, ``, http.StatusForbidden, &hits))
	comms.cfgs = map[string]map[string]string{"ch1": cfg}
	_, reply, _ := call(t, h.handleProbe, routeProbe+"?channel=ch1")
	var got probeReport
	if err := json.Unmarshal(reply.Data, &got); err != nil {
		t.Fatal(err)
	}
	if got.CorrelationIDLength != nil || got.CloseCodeActive != nil {
		t.Fatalf("a 403 must read as unknown: %+v", got)
	}
}

func TestCLIIncidentsListsMcHarborIncidents(t *testing.T) {
	comms := &fakeComms{}
	h, cfg := newRouteHandler(t, comms, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/api/now/table/incident" || !strings.HasPrefix(q.Get("sysparm_query"), "correlation_display=McHarbor^active=true") || q.Get("sysparm_limit") != "200" {
			t.Errorf("query %s %v", r.URL.Path, q)
		}
		write(t, w, `{"result":[{"sys_id":"abc","number":"INC001","state":"2","assigned_to.user_name":"ann","sys_updated_on":"2026-12-20 10:00:00"}]}`)
	})
	comms.cfgs = map[string]map[string]string{"ch1": cfg}
	status, reply, body := call(t, h.handleIncidents, routeIncidents+"?channel=ch1&limit=900")
	if status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}
	var got []incidentView
	if err := json.Unmarshal(reply.Data, &got); err != nil || len(got) != 1 {
		t.Fatalf("data %s (%v)", reply.Data, err)
	}
	if got[0].Number != "INC001" || got[0].State != "acknowledged" || got[0].Assignee != "ann" || !strings.HasSuffix(got[0].URL, "sys_id=abc") {
		t.Fatalf("row %+v", got[0])
	}
}

func TestCLIIncidentsRefusesEventMode(t *testing.T) {
	comms := &fakeComms{}
	h, cfg := newRouteHandler(t, comms, func(http.ResponseWriter, *http.Request) { t.Error("no call expected") })
	cfg["mode"] = "event"
	comms.cfgs = map[string]map[string]string{"ch1": cfg}
	if status, reply, _ := call(t, h.handleIncidents, routeIncidents+"?channel=ch1"); status != http.StatusBadRequest || reply.Code != string(codeEventMode) {
		t.Fatalf("status %d code %q", status, reply.Code)
	}
}

// Every host refusal reaches the operator as its own code and never as a vendor call.
func TestCLIRefusalsFromTheHostHandle(t *testing.T) {
	cases := []struct {
		comms  any
		status int
		code   msgCode
	}{
		{oldHostComms{}, http.StatusNotImplemented, codeHostTooOld},
		{nil, http.StatusNotImplemented, codeHostTooOld},
		{&fakeComms{code: "denied"}, http.StatusForbidden, codeChannelDenied},
		{&fakeComms{code: "not_found"}, http.StatusNotFound, codeChannelNotFound},
		{&fakeComms{code: "not_found"}, http.StatusNotFound, codeChannelNotFound},
		{&fakeComms{code: "unavailable"}, http.StatusServiceUnavailable, codeChannelUnavailable},
	}
	for _, c := range cases {
		h, _ := newRouteHandler(t, c.comms, func(http.ResponseWriter, *http.Request) { t.Error("no vendor call expected") })
		status, reply, _ := call(t, h.handleTest, routeTest+"?channel=ch1")
		if status != c.status || reply.Code != string(c.code) || reply.Error == "" {
			t.Errorf("%T %v: status %d code %q error %q", c.comms, c.comms, status, reply.Code, reply.Error)
		}
	}
	h, _ := newRouteHandler(t, &fakeComms{}, func(http.ResponseWriter, *http.Request) {})
	if status, reply, _ := call(t, h.handleTest, routeTest); status != http.StatusBadRequest || reply.Code != string(codeChannelRequired) {
		t.Fatalf("no channel: status %d code %q", status, reply.Code)
	}
}

func TestOldHostMessageIsTranslated(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Accept-Language", "nl-NL,nl;q=0.9")
	if got := translate(r, codeHostTooOld); got == messages["en"][codeHostTooOld] || got == "" {
		t.Fatalf("nl text %q", got)
	}
	for lang, m := range messages {
		if len(m) != len(messages["en"]) {
			t.Errorf("%s has %d messages, en has %d", lang, len(m), len(messages["en"]))
		}
	}
}

func TestReadChannelConfigWrapsAnUncodedError(t *testing.T) {
	_, err := readChannelConfig(context.Background(), &erroringComms{}, "x")
	if !errors.Is(err, errChannelUnavailable) {
		t.Fatalf("err %v", err)
	}
}

type erroringComms struct{}

func (erroringComms) ChannelConfig(context.Context, string, string) (map[string]string, error) {
	return nil, errors.New("boom")
}
