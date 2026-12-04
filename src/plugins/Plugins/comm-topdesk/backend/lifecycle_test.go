// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

var fire = incident.Event{DedupKey: "a1:e1:c1", State: incident.StateFiring, Severity: incident.SeverityCritical,
	Title: strings.Repeat("Ünïcödé CPU high on web ", 6), Message: "load <b>99</b>\nsecond line", EnvironmentName: "prod"}

func TestOpenIsIdempotent(t *testing.T) {
	var posts atomic.Int32
	cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/tas/api/incidents":
			if q := r.URL.Query().Get("query"); q != `externalNumber=="`+ExternalNumber(fire.DedupKey)+`";closed==false` {
				t.Errorf("query = %q", q)
			}
			writeJSON(t, w, http.StatusPartialContent, []tdIncident{{ID: "u-1", Number: "I 2609 001"}})
		case r.Method == http.MethodPost:
			posts.Add(1)
			w.WriteHeader(http.StatusCreated)
		}
	}, nil)
	ref, err := cl.Open(context.Background(), cfg, fire)
	if err != nil || ref.ExternalID != "u-1" || ref.Number != "I 2609 001" {
		t.Fatalf("ref=%+v err=%v", ref, err)
	}
	if posts.Load() != 0 {
		t.Fatalf("found incident must not be re-created, posts=%d", posts.Load())
	}
	if !strings.HasSuffix(ref.URL, "/tas/secure/incident?action=show&unid=u-1") {
		t.Errorf("deep link = %s", ref.URL)
	}
}

func TestOpenCreatesWithHashedExternalNumber(t *testing.T) {
	var got map[string]any
	cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		got = readJSON(t, r)
		writeJSON(t, w, http.StatusCreated, tdIncident{ID: "u-2", Number: "I 2609 002"})
	}, map[string]string{
		"caller_email": "noc@example.org", "default_assignment_group": "6a1e2d3c-0000-4000-8000-0123456789ab",
		"severity_map": `{"critical":{"impact":"Organisation","urgency":"High","priority":""}}`,
	})
	if _, err := cl.Open(context.Background(), cfg, fire); err != nil {
		t.Fatal(err)
	}
	ext, _ := got["externalNumber"].(string)
	brief, _ := got["briefDescription"].(string)
	if len(ext) != 60 || !strings.HasPrefix(ext, "mch-") {
		t.Errorf("externalNumber %q", ext)
	}
	if utf8.RuneCountInString(brief) > 80 || !utf8.ValidString(brief) {
		t.Errorf("briefDescription %d runes", utf8.RuneCountInString(brief))
	}
	if req, _ := got["request"].(string); !strings.Contains(req, "&lt;b&gt;99&lt;/b&gt;<br>second line") {
		t.Errorf("request not escaped: %v", got["request"])
	}
	if lk, _ := got["callerLookup"].(map[string]any); lk["email"] != "noc@example.org" {
		t.Errorf("callerLookup %v", got["callerLookup"])
	}
	if _, has := got["priority"]; has {
		t.Error("empty priority name must be omitted")
	}
	if im, _ := got["impact"].(map[string]any); im["name"] != "Organisation" {
		t.Errorf("impact %v", got["impact"])
	}
	if og, _ := got["operatorGroup"].(map[string]any); og["id"] != "6a1e2d3c-0000-4000-8000-0123456789ab" {
		t.Errorf("operatorGroup %v", got["operatorGroup"])
	}
	if _, has := got["caller"]; has {
		t.Error("a registered caller must not also send an unregistered one")
	}
}

func TestOpenUnregisteredCaller(t *testing.T) {
	var got map[string]any
	cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		got = readJSON(t, r)
		writeJSON(t, w, http.StatusCreated, tdIncident{ID: "u-2"})
	}, nil)
	if _, err := cl.Open(context.Background(), cfg, fire); err != nil {
		t.Fatal(err)
	}
	if c, _ := got["caller"].(map[string]any); c["dynamicName"] != "McHarbor" {
		t.Errorf("caller %v", got["caller"])
	}
}

func TestOpenCreate404IsOperatorError(t *testing.T) {
	cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}, nil)
	_, err := cl.Open(context.Background(), cfg, fire)
	if errors.Is(err, incident.ErrNotFound) || !errors.Is(err, incident.ErrOperatorMessage) {
		t.Fatalf("create 404 must be an operator error, got %v", err)
	}
}

func TestOpenFallsBackWhenFIQLRejectsExternalNumber(t *testing.T) {
	var posts atomic.Int32
	cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.Contains(r.URL.Query().Get("query"), "externalNumber"):
			w.WriteHeader(http.StatusBadRequest)
		case r.Method == http.MethodGet:
			writeJSON(t, w, http.StatusOK, []tdIncident{
				{ID: "other", ExternalNumber: "mch-other"}, {ID: "u-9", Number: "I 9", ExternalNumber: ExternalNumber(fire.DedupKey)},
			})
		case r.Method == http.MethodPost:
			posts.Add(1)
		}
	}, nil)
	ref, err := cl.Open(context.Background(), cfg, fire)
	if err != nil || ref.ExternalID != "u-9" || posts.Load() != 0 {
		t.Fatalf("ref=%+v err=%v posts=%d", ref, err, posts.Load())
	}
}

func TestOpenReopensWithinWindow(t *testing.T) {
	var patched map[string]any
	closed := time.Now().Add(-10 * time.Minute).UTC().Format(time.RFC3339)
	cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.Contains(r.URL.Query().Get("query"), "closed==false"):
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet:
			writeJSON(t, w, http.StatusOK, []tdIncident{{ID: "u-3", Number: "I 3", Closed: true, ClosedDate: closed}})
		case r.Method == http.MethodPatch && r.URL.Path == "/tas/api/incidents/id/u-3":
			patched = readJSON(t, r)
			writeJSON(t, w, http.StatusOK, tdIncident{ID: "u-3", Number: "I 3"})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}, map[string]string{"reopen_window_minutes": "30", "reopen_status": "In progress"})
	ref, err := cl.Open(context.Background(), cfg, fire)
	if err != nil || ref.ExternalID != "u-3" || patched["closed"] != false {
		t.Fatalf("ref=%+v patched=%v err=%v", ref, patched, err)
	}
	if ps, _ := patched["processingStatus"].(map[string]any); ps["name"] != "In progress" {
		t.Errorf("processingStatus %v", patched["processingStatus"])
	}
}

func TestOpenDoesNotReopenOutsideWindow(t *testing.T) {
	var posts atomic.Int32
	closed := time.Now().Add(-3 * time.Hour).UTC().Format(time.RFC3339)
	cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.Contains(r.URL.Query().Get("query"), "closed==false"):
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet:
			writeJSON(t, w, http.StatusOK, []tdIncident{{ID: "u-3", Closed: true, ClosedDate: closed}})
		case r.Method == http.MethodPost:
			posts.Add(1)
			writeJSON(t, w, http.StatusCreated, tdIncident{ID: "u-4"})
		default:
			t.Errorf("unexpected %s", r.Method)
		}
	}, map[string]string{"reopen_window_minutes": "30"})
	ref, err := cl.Open(context.Background(), cfg, fire)
	if err != nil || ref.ExternalID != "u-4" || posts.Load() != 1 {
		t.Fatalf("ref=%+v err=%v posts=%d", ref, err, posts.Load())
	}
}

func TestOpenRejectsInvalidEvent(t *testing.T) {
	cl, cfg := newTestClient(t, func(http.ResponseWriter, *http.Request) { t.Error("no call expected") }, nil)
	if _, err := cl.Open(context.Background(), cfg, incident.Event{}); !errors.Is(err, incident.ErrInvalidEvent) {
		t.Fatalf("err=%v", err)
	}
}

func TestUpdateAppendsEscapedAction(t *testing.T) {
	var body map[string]any
	cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/tas/api/incidents/id/u-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		body = readJSON(t, r)
	}, nil)
	err := cl.Update(context.Background(), cfg, incident.Ref{ExternalID: "u-1"}, fire)
	action, _ := body["action"].(string)
	if err != nil || body["actionInvisibleForCaller"] != true || !strings.Contains(action, "&lt;b&gt;") || strings.Contains(action, "<b>") {
		t.Fatalf("body=%v err=%v", body, err)
	}
}

func TestUpdate404Disambiguates(t *testing.T) {
	for _, gone := range []bool{true, false} {
		cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet && !gone {
				writeJSON(t, w, http.StatusOK, tdIncident{ID: "u-1"})
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}, nil)
		err := cl.Update(context.Background(), cfg, incident.Ref{ExternalID: "u-1"}, fire)
		if gone != errors.Is(err, incident.ErrNotFound) {
			t.Errorf("gone=%v err=%v", gone, err)
		}
		if !gone && !errors.Is(err, incident.ErrOperatorMessage) {
			t.Errorf("a 404 on a live incident is an operator error, got %v", err)
		}
	}
}

func TestResolveSetsClosureFields(t *testing.T) {
	var body map[string]any
	cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { body = readJSON(t, r) },
		map[string]string{"closure_code": "Solved automatically", "resolved_status": "Closed"})
	res := fire
	res.State = incident.StateResolved
	if err := cl.Resolve(context.Background(), cfg, incident.Ref{ExternalID: "u-1"}, res); err != nil {
		t.Fatal(err)
	}
	cc, _ := body["closureCode"].(map[string]any)
	ps, _ := body["processingStatus"].(map[string]any)
	if body["closed"] != true || body["completed"] != true || cc["name"] != "Solved automatically" || ps["name"] != "Closed" {
		t.Fatalf("body=%v", body)
	}
}

func TestResolveAlreadyClosedIsSuccess(t *testing.T) {
	cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPatch {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		writeJSON(t, w, http.StatusOK, tdIncident{ID: "u-1", Closed: true})
	}, nil)
	if err := cl.Resolve(context.Background(), cfg, incident.Ref{ExternalID: "u-1"}, fire); err != nil {
		t.Fatalf("already-closed resolve must succeed: %v", err)
	}
}

func TestResolveRejectedWhileOpenStaysAnError(t *testing.T) {
	cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPatch {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		writeJSON(t, w, http.StatusOK, tdIncident{ID: "u-1"})
	}, nil)
	if err := cl.Resolve(context.Background(), cfg, incident.Ref{ExternalID: "u-1"}, fire); !errors.Is(err, incident.ErrOperatorMessage) {
		t.Fatalf("err=%v", err)
	}
}

func TestSendDedupsWithinTheMinute(t *testing.T) {
	var posts atomic.Int32
	var ext string
	cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		posts.Add(1)
		ext, _ = readJSON(t, r)["externalNumber"].(string)
		writeJSON(t, w, http.StatusCreated, tdIncident{ID: "u-5"})
	}, nil)
	cl.now = func() time.Time { return time.Date(2026, 12, 4, 10, 0, 30, 0, time.UTC) }
	if err := cl.Send(context.Background(), cfg, notice("Backup failed", "disk full")); err != nil {
		t.Fatal(err)
	}
	first := ext
	cl.now = func() time.Time { return time.Date(2026, 12, 4, 10, 0, 59, 0, time.UTC) }
	if err := cl.Send(context.Background(), cfg, notice("Backup failed", "disk full")); err != nil {
		t.Fatal(err)
	}
	if ext != first {
		t.Errorf("same message in the same minute must hash to one externalNumber: %s vs %s", first, ext)
	}
	cl.now = func() time.Time { return time.Date(2026, 12, 4, 10, 1, 0, 0, time.UTC) }
	if err := cl.Send(context.Background(), cfg, notice("Backup failed", "disk full")); err != nil {
		t.Fatal(err)
	}
	if ext == first {
		t.Error("the next minute is a new notification")
	}
	if err := cl.Send(context.Background(), cfg, notice("", " ")); !errors.Is(err, incident.ErrOperatorMessage) {
		t.Errorf("empty notification: %v", err)
	}
}

func notice(title, msg string) plugin.NotificationMessage {
	return plugin.NotificationMessage{Title: title, Message: msg, Level: "error"}
}
