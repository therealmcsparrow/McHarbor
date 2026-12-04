// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func probeHandler(t *testing.T, dict, choice string, metaStatus int, hits *[]string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("Test must be read-only, got %s %s", r.Method, r.URL.Path)
		}
		*hits = append(*hits, r.URL.Path)
		switch r.URL.Path {
		case "/api/now/table/incident", "/api/now/table/em_event":
			write(t, w, `{"result":[]}`)
		case "/api/now/table/sys_dictionary":
			if metaStatus != 0 {
				w.WriteHeader(metaStatus)
				return
			}
			write(t, w, dict)
		case "/api/now/table/sys_choice":
			if metaStatus != 0 {
				w.WriteHeader(metaStatus)
				return
			}
			write(t, w, choice)
		}
	}
}

func TestTestDetectsShortCorrelationField(t *testing.T) {
	var hits []string
	c, cfg := newTestClient(t, probeHandler(t, `{"result":[{"max_length":"40"}]}`, `{"result":[{"value":"Solution provided"}]}`, 0, &hits), nil)
	err := c.Test(context.Background(), cfg)
	if !errors.Is(err, incident.ErrOperatorMessage) || !strings.Contains(err.Error(), "correlation_id") || !strings.Contains(err.Error(), "40") {
		t.Fatalf("want operator message naming correlation_id and 40, got %v", err)
	}
}

func TestTestUnknownCloseCode(t *testing.T) {
	var hits []string
	c, cfg := newTestClient(t, probeHandler(t, `{"result":[{"max_length":"100"}]}`, `{"result":[]}`, 0, &hits), map[string]string{"close_code": "Bogus"})
	err := c.Test(context.Background(), cfg)
	if !errors.Is(err, incident.ErrOperatorMessage) || !strings.Contains(err.Error(), `close_code "Bogus"`) {
		t.Fatalf("want operator message naming close_code \"Bogus\", got %v", err)
	}
}

func TestTestIgnoresMetadata403(t *testing.T) {
	var hits []string
	c, cfg := newTestClient(t, probeHandler(t, ``, ``, http.StatusForbidden, &hits), nil)
	if err := c.Test(context.Background(), cfg); err != nil {
		t.Fatalf("an integration user without dictionary access must still pass: %v", err)
	}
}

func TestTestPassesAndNeverWrites(t *testing.T) {
	var hits []string
	c, cfg := newTestClient(t, probeHandler(t, `{"result":[{"max_length":"100"}]}`, `{"result":[{"value":"Solution provided"}]}`, 0, &hits), nil)
	if err := c.Test(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	if len(hits) != 3 {
		t.Fatalf("incident, dictionary and choice reads expected, got %v", hits)
	}
}

func TestTestIncidentReadFailureSurfaces(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}), nil)
	if err := c.Test(context.Background(), cfg); !errors.Is(err, incident.ErrOperatorMessage) {
		t.Fatalf("want credentials error, got %v", err)
	}
}

func TestTestEventModeNeedsIntegrationRole(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/now/table/em_event" {
			t.Errorf("event mode must only probe em_event, got %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusForbidden)
	}), map[string]string{"mode": "event"})
	err := c.Test(context.Background(), cfg)
	if !errors.Is(err, incident.ErrOperatorMessage) || !strings.Contains(err.Error(), "evt_mgmt_integration") {
		t.Fatalf("want a message naming evt_mgmt_integration, got %v", err)
	}
}
