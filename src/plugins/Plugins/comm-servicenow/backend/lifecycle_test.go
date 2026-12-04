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

	"github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func TestOpenFindsExistingByCorrelation(t *testing.T) {
	posts := 0
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			q := r.URL.Query().Get("sysparm_query")
			if !strings.Contains(q, "correlation_id=a1:e1:s1^correlation_display=McHarbor^active=true") {
				t.Errorf("dedup query = %q", q)
			}
			if strings.Contains(q, "^NQ") {
				t.Errorf("no reopen window, so no OR branch: %q", q)
			}
			write(t, w, `{"result":[{"sys_id":"abc","number":"INC0010001","state":"1"}]}`)
			return
		}
		posts++
	}), nil)
	ref, err := c.Open(context.Background(), cfg, fire("a1:e1:s1"))
	if err != nil || ref.ExternalID != "abc" || ref.Number != "INC0010001" {
		t.Fatalf("ref=%+v err=%v", ref, err)
	}
	if posts != 0 {
		t.Fatal("Open must not POST when an active incident exists")
	}
	if !strings.HasSuffix(ref.URL, "/nav_to.do?uri=incident.do?sys_id=abc") {
		t.Fatalf("url = %s", ref.URL)
	}
}

func TestOpenCreatesWithMappedFields(t *testing.T) {
	var body map[string]string
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			write(t, w, `{"result":[]}`)
			return
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
			return
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusCreated)
		write(t, w, `{"result":{"sys_id":"new1","number":"INC0010002","state":"1","correlation_id":"`+body["correlation_id"]+`"}}`)
	}), map[string]string{"default_assignment_group": "grp1", "category": "software"})
	long := strings.Repeat("k", 180)
	ref, err := c.Open(context.Background(), cfg, fire(long))
	if err != nil || ref.ExternalID != "new1" {
		t.Fatalf("ref=%+v err=%v", ref, err)
	}
	if body["impact"] != "1" || body["urgency"] != "1" || body["assignment_group"] != "grp1" || body["correlation_display"] != "McHarbor" ||
		body["caller_id"] != "mch.integration" || body["category"] != "software" || body["contact_type"] != "monitoring" {
		t.Fatalf("body = %v", body)
	}
	if len(body["correlation_id"]) > 100 || body["correlation_id"] == long {
		t.Fatalf("correlation_id not hashed: %d chars", len(body["correlation_id"]))
	}
	if _, ok := body["priority"]; ok {
		t.Fatal("priority is computed by ServiceNow and must not be written")
	}
	if !strings.Contains(body["description"], "https://mch/alerts") {
		t.Fatalf("description lost the McHarbor link: %q", body["description"])
	}
}

func TestOpenNeverPutsAlertTextInTheQuery(t *testing.T) {
	var queries []string
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			queries = append(queries, r.URL.Query().Get("sysparm_query"))
			write(t, w, `{"result":[{"sys_id":"abc","number":"INC1","state":"1"}]}`)
		}
	}), nil)
	for _, key := range []string{"a^ORactive=false", "a^NQb", "k y", "a,b", "javascript:gs.log(1)^x", "JavaScript:x"} {
		if _, err := c.Open(context.Background(), cfg, fire(key)); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range queries {
		if strings.Count(q, "^") != 2 || strings.Contains(q, "javascript") || strings.Contains(q, ",") {
			t.Errorf("a dedup key altered the encoded query: %q", q)
		}
	}
}

func TestOpenRejectsInvalidEvent(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("an invalid event must not reach the instance")
	}), nil)
	ev := fire("k")
	ev.Title = ""
	if _, err := c.Open(context.Background(), cfg, ev); !errors.Is(err, incident.ErrInvalidEvent) {
		t.Fatalf("want ErrInvalidEvent, got %v", err)
	}
}

func TestOpenDetectsDroppedCorrelation(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			write(t, w, `{"result":[]}`)
			return
		}
		w.WriteHeader(http.StatusCreated)
		write(t, w, `{"result":{"sys_id":"new1","number":"INC1","state":"1","correlation_id":""}}`)
	}), nil)
	_, err := c.Open(context.Background(), cfg, fire("a:e:s"))
	if !errors.Is(err, incident.ErrOperatorMessage) || errors.Is(err, incident.ErrRetryable) || !strings.Contains(err.Error(), "correlation_id") || !strings.Contains(err.Error(), "INC1") {
		t.Fatalf("want a permanent operator message naming correlation_id and the created number, got %v", err)
	}
}

func TestOpenReopensRecentlyResolved(t *testing.T) {
	var patch map[string]string
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			q := r.URL.Query().Get("sysparm_query")
			if !strings.Contains(q, "^NQcorrelation_id=a:e:s^correlation_display=McHarbor^state=6^resolved_at>=javascript:gs.minutesAgoStart(30)") {
				t.Errorf("reopen branch missing: %q", q)
			}
			write(t, w, `{"result":[{"sys_id":"abc","number":"INC1","state":"6"}]}`)
		case http.MethodPatch:
			raw, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(raw, &patch); err != nil {
				t.Error(err)
			}
			write(t, w, `{"result":{"sys_id":"abc"}}`)
		default:
			t.Errorf("a recently resolved incident must be reopened, not duplicated: %s", r.Method)
		}
	}), map[string]string{"reopen_window_minutes": "30"})
	ref, err := c.Open(context.Background(), cfg, fire("a:e:s"))
	if err != nil || ref.ExternalID != "abc" {
		t.Fatalf("ref=%+v err=%v", ref, err)
	}
	if patch["state"] != "2" || !strings.Contains(patch["work_notes"], "Re-fired") {
		t.Fatalf("reopen patch = %v", patch)
	}
}

func TestUpdateAddsWorkNote(t *testing.T) {
	var body map[string]string
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/api/now/table/incident/abc" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Error(err)
		}
		write(t, w, `{"result":{}}`)
	}), nil)
	if err := c.Update(context.Background(), cfg, incident.Ref{ExternalID: "abc"}, fire("k")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body["work_notes"], "cpu 97%") || len(body) != 1 {
		t.Fatalf("update must only add a work note: %v", body)
	}
}

func TestRefsWithPathCharactersAreRefused(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("a malformed reference must not reach the instance")
	}), nil)
	for _, id := range []string{"", "../x", "a/b", "a?x=1", "a b"} {
		if err := c.Update(context.Background(), cfg, incident.Ref{ExternalID: id}, fire("k")); !errors.Is(err, incident.ErrOperatorMessage) {
			t.Errorf("id %q: want operator error, got %v", id, err)
		}
	}
}

func TestResolveSendsMandatoryFields(t *testing.T) {
	var body map[string]string
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/api/now/table/incident/abc" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
			return
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Error(err)
		}
		write(t, w, `{"result":{"sys_id":"abc","state":"6"}}`)
	}), nil)
	ev := fire("a:e:s")
	ev.State = incident.StateResolved
	if err := c.Resolve(context.Background(), cfg, incident.Ref{ExternalID: "abc"}, ev); err != nil {
		t.Fatal(err)
	}
	if body["state"] != "6" || body["close_code"] != "Solution provided" || body["close_notes"] == "" {
		t.Fatalf("resolve body = %v", body)
	}
}

func TestResolveInvalidCloseCodeIsOperatorMessage(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		write(t, w, `{"error":{"message":"Data Policy Exception","detail":"The following fields are mandatory: Resolution code"},"status":"failure"}`)
	}), map[string]string{"close_code": "Bogus"})
	err := c.Resolve(context.Background(), cfg, incident.Ref{ExternalID: "abc"}, fire("k"))
	if !errors.Is(err, incident.ErrOperatorMessage) || errors.Is(err, incident.ErrRetryable) {
		t.Fatalf("want permanent operator message, got %v", err)
	}
	if !strings.Contains(err.Error(), "Resolution code") || !strings.Contains(err.Error(), "close_code") {
		t.Fatalf("message must keep the vendor detail and name close_code: %v", err)
	}
}

func TestEventModeUsesMessageKey(t *testing.T) {
	var got struct {
		Records []map[string]string `json:"records"`
	}
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/global/em/jsonv2" || r.Method != http.MethodPost {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
			return
		}
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Error(err)
		}
		write(t, w, `{"result":{}}`)
	}), map[string]string{"mode": "event"})
	ref, err := c.Open(context.Background(), cfg, fire("a:e:s"))
	if err != nil || ref.ExternalID != "em:a:e:s" {
		t.Fatalf("ref=%+v err=%v", ref, err)
	}
	if got.Records[0]["message_key"] != "a:e:s" || got.Records[0]["severity"] != "1" || got.Records[0]["source"] != "McHarbor" {
		t.Fatalf("record = %v", got.Records[0])
	}
	ev := fire("a:e:s")
	ev.State = incident.StateResolved
	if err := c.Resolve(context.Background(), cfg, ref, ev); err != nil {
		t.Fatal(err)
	}
	if got.Records[0]["severity"] != "0" || got.Records[0]["message_key"] != "a:e:s" {
		t.Fatalf("resolve must send severity 0 on the same key, got %v", got.Records[0])
	}
}

func TestEventModeHashesUnsafeKeys(t *testing.T) {
	var key string
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got struct {
			Records []map[string]string `json:"records"`
		}
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Error(err)
		}
		key = got.Records[0]["message_key"]
		write(t, w, `{}`)
	}), map[string]string{"mode": "event"})
	ref, err := c.Open(context.Background(), cfg, fire("a,b^c"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(key, ",^") || ref.ExternalID != "em:"+key {
		t.Fatalf("message_key %q ref %q", key, ref.ExternalID)
	}
}

func TestSendOpensAOneOffIncident(t *testing.T) {
	var queries []string
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			queries = append(queries, r.URL.Query().Get("sysparm_query"))
			write(t, w, `{"result":[]}`)
			return
		}
		var b map[string]string
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &b); err != nil {
			t.Error(err)
		}
		write(t, w, `{"result":{"sys_id":"s","number":"INC9","state":"1","correlation_id":"`+b["correlation_id"]+`"}}`)
	}), nil)
	msg := plugin.NotificationMessage{Title: "Backup done", Message: "ok", Level: "info"}
	for range 2 {
		if err := c.Send(context.Background(), cfg, msg); err != nil {
			t.Fatal(err)
		}
	}
	if len(queries) != 2 || queries[0] == queries[1] {
		t.Fatalf("each notification needs its own correlation key: %v", queries)
	}
}
