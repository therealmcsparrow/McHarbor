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
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func fire(key string) incident.Event {
	return incident.Event{DedupKey: key, State: incident.StateFiring, Severity: incident.SeverityCritical,
		Title: "Queue <backlog>", Message: `depth 10k <script>alert(1)</script>`, EnvironmentName: "prod", Link: "https://mch.example/alerts"}
}

func readJSON(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		t.Errorf("read body: %v", err)
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Errorf("decode body: %v", err)
	}
	return m
}

func TestOpenFindsExistingByTag(t *testing.T) {
	posted := false
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posted = true
			return
		}
		want := `"tag:'` + token("a:e:s") + `' AND (status:2 OR status:3)"`
		if got := r.URL.Query().Get("query"); got != want {
			t.Errorf("query = %s, want %s", got, want)
		}
		write(t, w, `{"tickets":[{"id":731,"status":2}],"total":1}`)
	}, nil)
	ref, err := c.Open(context.Background(), cfg, fire("a:e:s"))
	if err != nil || ref.ExternalID != "731" || posted {
		t.Fatalf("ref=%+v err=%v posted=%v", ref, err, posted)
	}
	if ref.URL != cfgMust(t, cfg).BaseURL+"/a/tickets/731" {
		t.Fatalf("url = %s", ref.URL)
	}
}

func TestOpenQueryCoversAckStatusAndCustomField(t *testing.T) {
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		want := `"mcharbor_key:'` + token("k") + `' AND (status:2 OR status:3 OR status:6 OR status:7)"`
		if got := r.URL.Query().Get("query"); got != want {
			t.Errorf("query = %s, want %s", got, want)
		}
		write(t, w, `{"tickets":[{"id":5}]}`)
	}, map[string]string{"correlation_mode": "custom_field", "correlation_field": "mcharbor_key", "ack_status_ids": "7,6"})
	if _, err := c.Open(context.Background(), cfg, fire("k")); err != nil {
		t.Fatal(err)
	}
}

func TestOpenFilterErrorNeverCreates(t *testing.T) {
	posted := false
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posted = true
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		write(t, w, `{"description":"Validation failed","errors":[{"field":"query","message":"tag is not a valid filter field","code":"invalid_value"}]}`)
	}, nil)
	_, err := c.Open(context.Background(), cfg, fire("k"))
	if posted || !errors.Is(err, incident.ErrOperatorMessage) || !strings.Contains(err.Error(), "correlation_mode") {
		t.Fatalf("posted=%v err=%v", posted, err)
	}
}

func TestOpenAuthErrorKeepsKeyAdvice(t *testing.T) {
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusUnauthorized) }, nil)
	_, err := c.Open(context.Background(), cfg, fire("k"))
	if err == nil || strings.Contains(err.Error(), "correlation_mode") {
		t.Fatalf("a 401 must not advise switching correlation: %v", err)
	}
}

func TestDescriptionEscapesHTML(t *testing.T) {
	var body map[string]any
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			write(t, w, `{"tickets":[]}`)
			return
		}
		body = readJSON(t, r)
		w.WriteHeader(http.StatusCreated)
		write(t, w, `{"ticket":{"id":732,"status":2}}`)
	}, nil)
	if _, err := c.Open(context.Background(), cfg, fire("a:e:s")); err != nil {
		t.Fatal(err)
	}
	d := body["description"].(string)
	if strings.Contains(d, "<script>") || !strings.Contains(d, "&lt;script&gt;") {
		t.Fatalf("description not escaped: %s", d)
	}
	tags := body["tags"].([]any)
	if len(tags) != 2 || tags[0] != "mcharbor" || tags[1] != token("a:e:s") {
		t.Fatalf("tags = %v", tags)
	}
	if body["priority"].(float64) != 4 || body["urgency"].(float64) != 3 || body["impact"].(float64) != 3 || body["group_id"].(float64) != 42 {
		t.Fatalf("mapping = %v", body)
	}
	if body["email"] != "mcharbor@acme.test" || body["status"].(float64) != 2 || body["source"].(float64) != 2 {
		t.Fatalf("required fields = %v", body)
	}
}

func TestDescriptionDropsNonHTTPSLink(t *testing.T) {
	ev := fire("k")
	ev.Link = "javascript:alert(1)"
	if strings.Contains(render(ev), "<a ") {
		t.Fatal("non-https link rendered")
	}
	ev.Link = "http://plain.example/x"
	if strings.Contains(render(ev), "<a ") {
		t.Fatal("http link rendered")
	}
	ev.Link = `https://mch.example/a"onmouseover="x`
	if strings.Contains(render(ev), `"onmouseover`) {
		t.Fatal("link attribute injection")
	}
}

func TestCustomFieldModeSendsTokenField(t *testing.T) {
	var body map[string]any
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			write(t, w, `{"tickets":[]}`)
			return
		}
		body = readJSON(t, r)
		write(t, w, `{"ticket":{"id":9}}`)
	}, map[string]string{"correlation_mode": "custom_field", "correlation_field": "mcharbor_key"})
	if _, err := c.Open(context.Background(), cfg, fire("k")); err != nil {
		t.Fatal(err)
	}
	cf := body["custom_fields"].(map[string]any)
	if cf["mcharbor_key"] != token("k") {
		t.Fatalf("custom_fields = %v", cf)
	}
}

func TestOpenReopensInsideWindow(t *testing.T) {
	var put map[string]any
	notes := 0
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.Contains(r.URL.Query().Get("query"), "status:4"):
			if !strings.Contains(r.URL.Query().Get("query"), "updated_at:>'2026-12-03'") {
				t.Errorf("window query = %s", r.URL.Query().Get("query"))
			}
			write(t, w, `{"tickets":[{"id":88,"status":4,"updated_at":"2026-12-04T11:50:00Z"},{"id":89,"status":4,"updated_at":"2026-12-04T09:00:00Z"}]}`)
		case r.Method == http.MethodGet:
			write(t, w, `{"tickets":[]}`)
		case r.Method == http.MethodPut:
			put = readJSON(t, r)
			write(t, w, `{"ticket":{"id":88}}`)
		case strings.HasSuffix(r.URL.Path, "/notes"):
			notes++
			w.WriteHeader(http.StatusCreated)
			write(t, w, `{"conversation":{}}`)
		default:
			t.Errorf("unexpected %s %s: must not create", r.Method, r.URL.Path)
		}
	}, map[string]string{"reopen_window_minutes": "30"})
	c.now = func() time.Time { return now }
	ref, err := c.Open(context.Background(), cfg, fire("k"))
	if err != nil || ref.ExternalID != "88" || put["status"].(float64) != 2 || notes != 1 {
		t.Fatalf("ref=%+v err=%v put=%v notes=%d", ref, err, put, notes)
	}
}

func TestOpenCreatesWhenResolvedOutsideWindow(t *testing.T) {
	created := false
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.Contains(r.URL.Query().Get("query"), "status:4"):
			write(t, w, `{"tickets":[{"id":89,"status":4,"updated_at":"2026-12-04T09:00:00Z"}]}`)
		case r.Method == http.MethodGet:
			write(t, w, `{"tickets":[]}`)
		case r.Method == http.MethodPost:
			created = true
			write(t, w, `{"ticket":{"id":90}}`)
		}
	}, map[string]string{"reopen_window_minutes": "30"})
	c.now = func() time.Time { return time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC) }
	ref, err := c.Open(context.Background(), cfg, fire("k"))
	if err != nil || !created || ref.ExternalID != "90" {
		t.Fatalf("ref=%+v err=%v created=%v", ref, err, created)
	}
}

func TestUpdateAddsPrivateNote(t *testing.T) {
	var body map[string]any
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v2/tickets/731/notes" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		body = readJSON(t, r)
		w.WriteHeader(http.StatusCreated)
		write(t, w, `{}`)
	}, nil)
	if err := c.Update(context.Background(), cfg, incident.Ref{ExternalID: "731"}, fire("k")); err != nil {
		t.Fatal(err)
	}
	if body["private"] != true || strings.Contains(body["body"].(string), "<script>") {
		t.Fatalf("body = %v", body)
	}
}

func TestInvalidTicketIDRejected(t *testing.T) {
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { t.Error("no request expected") }, nil)
	if err := c.Update(context.Background(), cfg, incident.Ref{ExternalID: "../x"}, fire("k")); err == nil {
		t.Fatal("want error")
	}
}

func TestResolveMergesResolveFields(t *testing.T) {
	var body map[string]any
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			body = readJSON(t, r)
		}
		write(t, w, `{"ticket":{"id":731,"status":4}}`)
	}, map[string]string{"resolve_fields": `{"custom_fields":{"resolution_code":"Monitoring"}}`})
	if err := c.Resolve(context.Background(), cfg, incident.Ref{ExternalID: "731"}, fire("k")); err != nil {
		t.Fatal(err)
	}
	if body["status"].(float64) != 4 || body["custom_fields"].(map[string]any)["resolution_code"] != "Monitoring" {
		t.Fatalf("body = %v", body)
	}
	if _, ok := body["tags"]; ok {
		t.Fatal("PUT must never send tags; it would replace them")
	}
}

func TestResolveValidationErrorListsFields(t *testing.T) {
	var order []string
	c, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		order = append(order, r.Method)
		if r.Method == http.MethodPut {
			w.WriteHeader(http.StatusBadRequest)
			write(t, w, `{"description":"Validation failed","errors":[{"field":"custom_fields.resolution_code","message":"It should not be blank as this is a mandatory field"}]}`)
			return
		}
		w.WriteHeader(http.StatusCreated)
		write(t, w, `{}`)
	}, nil)
	err := c.Resolve(context.Background(), cfg, incident.Ref{ExternalID: "731"}, fire("k"))
	if !errors.Is(err, incident.ErrOperatorMessage) || !strings.Contains(err.Error(), "custom_fields.resolution_code") {
		t.Fatalf("err = %v", err)
	}
	if len(order) != 2 || order[0] != http.MethodPost {
		t.Fatalf("the note must be written before the PUT, got %v", order)
	}
}

func TestMapStatus(t *testing.T) {
	cfg := cfgMust(t, map[string]string{"instance_url": "https://a.freshservice.com", "api_key": "k", "requester_email": "a@b.test", "ack_status_ids": "6", "cancel_status_ids": "9"})
	cases := map[int]incident.RemoteState{
		2: incident.RemoteOpen, 3: incident.RemoteAcknowledged, 4: incident.RemoteResolved, 5: incident.RemoteClosed,
		6: incident.RemoteAcknowledged, 9: incident.RemoteCancelled, 12: incident.RemoteAcknowledged,
	}
	for id, want := range cases {
		if got := mapStatus(cfg, id); got != want {
			t.Errorf("status %d = %s, want %s", id, got, want)
		}
	}
}

func TestTokenIsFixedWidthLowerHex(t *testing.T) {
	tk := token(strings.Repeat("x", 255))
	if len(tk) != 20 || !strings.HasPrefix(tk, "mchk") || strings.ToLower(tk) != tk {
		t.Fatalf("token = %s", tk)
	}
}
