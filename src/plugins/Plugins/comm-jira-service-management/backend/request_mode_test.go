// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func reply(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()
	if _, err := w.Write([]byte(body)); err != nil {
		t.Errorf("write: %v", err)
	}
}

func readBody(t *testing.T, r *http.Request) string {
	t.Helper()
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		t.Errorf("read body: %v", err)
	}
	return string(raw)
}

func TestOpenFindsBySummaryTokenWhenLabelMissing(t *testing.T) {
	var labelPut, created bool
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/api/2/search/jql":
			jql := r.URL.Query().Get("jql")
			tok := token("a:e:s")
			if !strings.Contains(jql, `labels = "`+tok+`"`) || !strings.Contains(jql, `summary ~ "\"`+tok+`\""`) || !strings.Contains(jql, "statusCategory != Done") {
				t.Errorf("jql = %s", jql)
			}
			reply(t, w, `{"issues":[{"id":"10001","key":"OPS-7","fields":{"labels":[],"status":{"statusCategory":{"key":"new"}}}}]}`)
		case "/rest/api/2/issue/OPS-7":
			labelPut = true
			w.WriteHeader(http.StatusNoContent)
		case "/rest/servicedeskapi/request":
			created = true
		}
	}), nil)
	ref, err := c.Open(context.Background(), cfg, fire("a:e:s"))
	if err != nil || ref.Number != "OPS-7" || ref.ExternalID != "10001" {
		t.Fatalf("ref=%+v err=%v", ref, err)
	}
	if created {
		t.Fatal("must not create when the token search hits")
	}
	if !labelPut {
		t.Fatal("missing label must be re-applied")
	}
}

func TestOpenCreatesRequestThenLabels(t *testing.T) {
	var req map[string]any
	var labelled string
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/api/2/search/jql":
			reply(t, w, `{"issues":[]}`)
		case "/rest/servicedeskapi/request":
			if err := json.Unmarshal([]byte(readBody(t, r)), &req); err != nil {
				t.Errorf("decode: %v", err)
			}
			w.WriteHeader(http.StatusCreated)
			reply(t, w, `{"issueId":"10002","issueKey":"OPS-8"}`)
		case "/rest/api/2/issue/OPS-8":
			labelled = readBody(t, r)
			w.WriteHeader(http.StatusNoContent)
		}
	}), nil)
	ref, err := c.Open(context.Background(), cfg, fire("a:e:s"))
	if err != nil || ref.Number != "OPS-8" || ref.URL != cfgMust(t, cfg).Site+"/browse/OPS-8" {
		t.Fatalf("ref=%+v err=%v", ref, err)
	}
	fv, _ := req["requestFieldValues"].(map[string]any)
	if s, _ := fv["summary"].(string); !strings.HasSuffix(s, "["+token("a:e:s")+"]") {
		t.Fatalf("summary = %v", fv["summary"])
	}
	if p, _ := fv["priority"].(map[string]any); p["name"] != "Highest" || req["serviceDeskId"] != "3" || req["requestTypeId"] != "17" {
		t.Fatalf("request = %v", req)
	}
	if !strings.Contains(labelled, token("a:e:s")) || !strings.Contains(labelled, `"mcharbor"`) {
		t.Fatalf("label body = %s", labelled)
	}
}

func TestOpenOmitsPriorityWhenDisabled(t *testing.T) {
	var body string
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/api/2/search/jql":
			reply(t, w, `{"issues":[]}`)
		case "/rest/servicedeskapi/request":
			body = readBody(t, r)
			reply(t, w, `{"issueId":"1","issueKey":"OPS-1"}`)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}), map[string]string{"send_priority": "false", "raise_on_behalf_of": "acc-1"})
	if _, err := c.Open(context.Background(), cfg, fire("k")); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body, "priority") || !strings.Contains(body, `"raiseOnBehalfOf":"acc-1"`) {
		t.Fatalf("body = %s", body)
	}
}

func TestOpenLabelFailureKeepsTheCreatedRef(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/api/2/search/jql":
			reply(t, w, `{"issues":[]}`)
		case "/rest/servicedeskapi/request":
			reply(t, w, `{"issueId":"1","issueKey":"OPS-1"}`)
		default:
			w.WriteHeader(http.StatusBadGateway)
		}
	}), nil)
	ref, err := c.Open(context.Background(), cfg, fire("k"))
	if err == nil || ref.Number != "OPS-1" {
		t.Fatalf("ref=%+v err=%v", ref, err)
	}
}

func TestUpdatePostsInternalComment(t *testing.T) {
	var path, body string
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, body = r.URL.Path, readBody(t, r)
		w.WriteHeader(http.StatusCreated)
	}), nil)
	ev := fire("k")
	ev.State = incident.StateUpdate
	if err := c.Update(context.Background(), cfg, incident.Ref{ExternalID: "1", Number: "OPS-7"}, ev); err != nil {
		t.Fatal(err)
	}
	if path != "/rest/servicedeskapi/request/OPS-7/comment" || !strings.Contains(body, `"public":false`) {
		t.Fatalf("path=%s body=%s", path, body)
	}
}

func TestUpdateOnRepeatDisabledSkipsTheCall(t *testing.T) {
	called := false
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }), map[string]string{"update_on_repeat": "false"})
	if err := c.Update(context.Background(), cfg, incident.Ref{Number: "OPS-7"}, fire("k")); err != nil || called {
		t.Fatalf("err=%v called=%v", err, called)
	}
}

func TestResolveTransitionNotFoundListsNames(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply(t, w, `{"transitions":[{"id":"11","name":"Start progress"},{"id":"31","name":"Resolve this issue"}]}`)
	}), nil)
	err := c.Resolve(context.Background(), cfg, incident.Ref{ExternalID: "10001", Number: "OPS-7"}, fire("k"))
	if !errors.Is(err, incident.ErrOperatorMessage) || !strings.Contains(err.Error(), "Resolve this issue") {
		t.Fatalf("got %v", err)
	}
}

func TestResolveRetriesWithoutResolution(t *testing.T) {
	var bodies []string
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			reply(t, w, `{"transitions":[{"id":"31","name":"Resolve"}]}`)
			return
		}
		raw := readBody(t, r)
		bodies = append(bodies, raw)
		if strings.Contains(raw, "resolution") {
			w.WriteHeader(http.StatusBadRequest)
			reply(t, w, `{"errorMessages":[],"errors":{"resolution":"Field 'resolution' cannot be set. It is not on the appropriate screen, or unknown."}}`)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}), nil)
	if err := c.Resolve(context.Background(), cfg, incident.Ref{ExternalID: "10001", Number: "OPS-7"}, fire("k")); err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 2 || strings.Contains(bodies[1], "resolution") {
		t.Fatalf("bodies = %v", bodies)
	}
}

func TestResolveNeverPostsAlertInternalsInThePublicComment(t *testing.T) {
	var body string
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			reply(t, w, `{"transitions":[{"id":"31","name":"Resolve"}]}`)
			return
		}
		body = readBody(t, r)
		w.WriteHeader(http.StatusNoContent)
	}), nil)
	ev := fire("k")
	ev.Message = "internal-detail-95-percent"
	if err := c.Resolve(context.Background(), cfg, incident.Ref{Number: "OPS-7"}, ev); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body, "internal-detail") || !strings.Contains(body, "Recovered in McHarbor") {
		t.Fatalf("body = %s", body)
	}
}

func TestSearchPathPerDeployment(t *testing.T) {
	if p := searchPath(jsmConfig{Deployment: "cloud"}); p != "/rest/api/2/search/jql" {
		t.Fatal(p)
	}
	if p := searchPath(jsmConfig{Deployment: "datacenter"}); p != "/rest/api/2/search" {
		t.Fatal(p)
	}
}

func TestJQLQuoteEscapes(t *testing.T) {
	if got := jqlQuote(`a"b\c`); got != `"a\"b\\c"` {
		t.Fatal(got)
	}
}

func TestHashKeyKeepsShortKeysAndBoundsLongOnes(t *testing.T) {
	if hashKey("short", 250) != "short" {
		t.Fatal("short key must pass through")
	}
	long := strings.Repeat("x", 255)
	h := hashKey(long, 250)
	if len(h) > 250 || h == long || h != hashKey(long, 250) {
		t.Fatalf("hash = %q", h)
	}
}
