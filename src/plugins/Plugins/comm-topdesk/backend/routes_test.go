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
	var methods []string
	comms := &fakeComms{}
	h, cfg := newRouteHandler(t, comms, func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method)
		switch r.URL.Path {
		case "/tas/api/incidents/closure_codes":
			writeJSON(t, w, http.StatusOK, []tdName{{Name: "Solved"}})
		case "/tas/api/incidents":
			writeJSON(t, w, http.StatusPartialContent, []tdIncident{{ID: "x"}})
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
	cfg["closure_code"] = "solved"
	comms.cfgs = map[string]map[string]string{"ch1": cfg}
	status, reply, body := call(t, h.handleTest, routeTest+"?channel=ch1")
	if status != http.StatusOK || !reply.Success || comms.perms[0] != usePermission {
		t.Fatalf("status %d perms %v: %s", status, comms.perms, body)
	}
	for _, m := range methods {
		if m != http.MethodGet {
			t.Fatalf("the test wrote: %v", methods)
		}
	}
	if strings.Contains(body, testToken) {
		t.Fatal("the reply carries the application token")
	}
}

func TestCLITestCarriesTheOperatorMessage(t *testing.T) {
	comms := &fakeComms{}
	h, cfg := newRouteHandler(t, comms, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tas/api/incidents/closure_codes":
			writeJSON(t, w, http.StatusOK, []tdName{{Name: "Solved"}})
		case "/tas/api/incidents":
			writeJSON(t, w, http.StatusPartialContent, []tdIncident{{ID: "x"}})
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
	cfg["closure_code"] = "Opgelost"
	comms.cfgs = map[string]map[string]string{"ch1": cfg}
	status, reply, _ := call(t, h.handleTest, routeTest+"?channel=ch1")
	if status != http.StatusBadGateway || reply.Code != string(codeProviderRefused) || !strings.Contains(reply.Detail, "closure code") {
		t.Fatalf("status %d code %q detail %q", status, reply.Code, reply.Detail)
	}
}

func TestCLIIncidentsListsOnlyMcHarborIncidents(t *testing.T) {
	comms := &fakeComms{}
	h, cfg := newRouteHandler(t, comms, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/tas/api/incidents" || q.Get("query") != "closed==false" || q.Get("sort") != "creationDate:desc" {
			t.Errorf("query %s %v", r.URL.Path, q)
		}
		writeJSON(t, w, http.StatusOK, []tdIncident{
			{ID: "a", Number: "I 2612 001", ExternalNumber: ExternalNumber("k1"), ProcessingStatus: &tdName{Name: "Logged"}},
			{ID: "b", Number: "I 2612 002", ExternalNumber: "someone-else"},
			{ID: "c", Number: "I 2612 003", ExternalNumber: ExternalNumber("k2"), Operator: &tdOperator{Name: "Ann", Status: "operator"}},
		})
	})
	comms.cfgs = map[string]map[string]string{"ch1": cfg}
	status, reply, body := call(t, h.handleIncidents, routeIncidents+"?channel=ch1")
	if status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}
	var got []incidentView
	if err := json.Unmarshal(reply.Data, &got); err != nil || len(got) != 2 {
		t.Fatalf("data %s (%v)", reply.Data, err)
	}
	if got[0].ID != "a" || got[0].State != "open" || got[0].Status != "Logged" || got[1].Assignee != "Ann" || got[1].State != "acknowledged" {
		t.Fatalf("rows %+v", got)
	}
	if !strings.Contains(got[0].URL, "unid=a") {
		t.Fatalf("url %s", got[0].URL)
	}
}

func TestCLIIncidentsHonoursTheLimit(t *testing.T) {
	comms := &fakeComms{}
	h, cfg := newRouteHandler(t, comms, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, http.StatusOK, []tdIncident{
			{ID: "a", ExternalNumber: ExternalNumber("k1")}, {ID: "b", ExternalNumber: ExternalNumber("k2")},
		})
	})
	comms.cfgs = map[string]map[string]string{"ch1": cfg}
	_, reply, _ := call(t, h.handleIncidents, routeIncidents+"?channel=ch1&limit=1")
	var got []incidentView
	if err := json.Unmarshal(reply.Data, &got); err != nil || len(got) != 1 {
		t.Fatalf("data %s (%v)", reply.Data, err)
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
