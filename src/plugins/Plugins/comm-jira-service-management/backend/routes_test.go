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
	var paths []string
	comms := &fakeComms{}
	h, cfg := newRouteHandler(t, comms, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("the test wrote: %s %s", r.Method, r.URL.Path)
		}
		paths = append(paths, r.URL.Path)
		if strings.HasSuffix(r.URL.Path, "/field") {
			writeBody(t, w, `{"requestTypeFields":[{"fieldId":"priority"}]}`)
			return
		}
		writeBody(t, w, `{}`)
	})
	comms.cfgs = map[string]map[string]string{"ch1": cfg}
	status, reply, body := call(t, h.handleTest, routeTest+"?channel=ch1")
	if status != http.StatusOK || !reply.Success {
		t.Fatalf("status %d: %s", status, body)
	}
	if len(paths) != 3 || comms.perms[0] != usePermission {
		t.Fatalf("paths %v perms %v", paths, comms.perms)
	}
	if strings.Contains(body, "ATATT-secret-token") {
		t.Fatal("the reply carries the API token")
	}
}

func TestCLIDetectCloudIDComparesWithTheSavedOne(t *testing.T) {
	comms := &fakeComms{}
	h, cfg := newRouteHandler(t, comms, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_edge/tenant_info" {
			t.Errorf("path %s", r.URL.Path)
		}
		writeBody(t, w, `{"cloudId":"c0ffee-1"}`)
	})
	cfg["cloud_id"] = "old-id"
	comms.cfgs = map[string]map[string]string{"ch1": cfg}
	status, reply, body := call(t, h.handleCloudID, routeCloudID+"?channel=ch1")
	if status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}
	var got struct {
		CloudID    string `json:"cloudId"`
		Configured string `json:"configured"`
		Matches    bool   `json:"matches"`
	}
	if err := json.Unmarshal(reply.Data, &got); err != nil || got.CloudID != "c0ffee-1" || got.Configured != "old-id" || got.Matches {
		t.Fatalf("data %s (%v)", reply.Data, err)
	}
}

func TestCLIDetectCloudIDRefusesDataCenter(t *testing.T) {
	comms := &fakeComms{}
	h, cfg := newRouteHandler(t, comms, func(http.ResponseWriter, *http.Request) {
		t.Error("a Data Center site must not be asked for a Cloud ID")
	})
	cfg["deployment"] = "datacenter"
	comms.cfgs = map[string]map[string]string{"ch1": cfg}
	if status, reply, _ := call(t, h.handleCloudID, routeCloudID+"?channel=ch1"); status != http.StatusBadRequest || reply.Code != string(codeNotCloud) {
		t.Fatalf("status %d code %q", status, reply.Code)
	}
}

func TestCLITransitionsMarksTheResolveTransition(t *testing.T) {
	comms := &fakeComms{}
	h, cfg := newRouteHandler(t, comms, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/api/2/issue/OPS-42/transitions" {
			t.Errorf("path %s", r.URL.Path)
		}
		writeBody(t, w, `{"transitions":[{"id":"11","name":"Start","to":{"name":"In Progress"}},{"id":"31","name":"resolve","to":{"name":"Done"}}]}`)
	})
	comms.cfgs = map[string]map[string]string{"ch1": cfg}
	status, reply, body := call(t, h.handleTransitions, routeTransitions+"?channel=ch1&issue=ops-42")
	if status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}
	var got []transitionView
	if err := json.Unmarshal(reply.Data, &got); err != nil || len(got) != 2 {
		t.Fatalf("data %s (%v)", reply.Data, err)
	}
	if got[0].Resolve || !got[1].Resolve || got[1].To != "Done" {
		t.Fatalf("rows %+v", got)
	}
}

func TestCLITransitionsRefusesABadIssueKey(t *testing.T) {
	comms := &fakeComms{}
	h, _ := newRouteHandler(t, comms, func(http.ResponseWriter, *http.Request) { t.Error("no call expected") })
	if status, reply, _ := call(t, h.handleTransitions, routeTransitions+"?channel=ch1&issue=../x"); status != http.StatusBadRequest || reply.Code != string(codeIssueRequired) {
		t.Fatalf("status %d code %q", status, reply.Code)
	}
	if len(comms.perms) != 0 {
		t.Fatal("the channel config was read for a refused request")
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

func writeBody(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()
	if _, err := w.Write([]byte(body)); err != nil {
		t.Error(err)
	}
}
