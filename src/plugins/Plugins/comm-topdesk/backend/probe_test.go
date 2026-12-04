// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func TestTestProbesPermissionsAndNames(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	var writes int
	cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		if r.Method != http.MethodGet {
			writes++
		}
		mu.Unlock()
		switch r.URL.Path {
		case "/tas/api/incidents/closure_codes":
			writeJSON(t, w, http.StatusOK, []tdName{{Name: "Solved"}})
		case "/tas/api/incidents":
			writeJSON(t, w, http.StatusPartialContent, []tdIncident{{ID: "x"}})
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}, map[string]string{"closure_code": "solved"})
	if err := cl.Test(context.Background(), cfg); err != nil {
		t.Fatalf("Test: %v", err)
	}
	if paths[0] != "/tas/api/incidents" {
		t.Fatalf("first probe = %s", paths[0])
	}
	cfg["closure_code"] = "Opgelost"
	err := cl.Test(context.Background(), cfg)
	if !errors.Is(err, incident.ErrOperatorMessage) || !strings.Contains(err.Error(), "closure code") || strings.Contains(err.Error(), "Solved") {
		t.Fatalf("unknown name must name the field and not leak the tenant list: %v", err)
	}
	if writes != 0 {
		t.Fatalf("Test must be read-only, saw %d writes", writes)
	}
}

func TestTestChecksSeverityNamesAndOperatorGroup(t *testing.T) {
	cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tas/api/incidents/impacts":
			writeJSON(t, w, http.StatusOK, []tdName{{Name: "Organisation"}})
		case "/tas/api/incidents/operatorgroups/lookup/6a1e2d3c-0000-4000-8000-0123456789ab":
			w.WriteHeader(http.StatusNotFound)
		default:
			writeJSON(t, w, http.StatusOK, []tdName{})
		}
	}, map[string]string{"severity_map": `{"critical":{"impact":"Department"}}`})
	err := cl.Test(context.Background(), cfg)
	if !errors.Is(err, incident.ErrOperatorMessage) || !strings.Contains(err.Error(), "impact") {
		t.Fatalf("unknown impact: %v", err)
	}
	cfg["severity_map"] = ""
	cfg["default_assignment_group"] = "6a1e2d3c-0000-4000-8000-0123456789ab"
	err = cl.Test(context.Background(), cfg)
	if !errors.Is(err, incident.ErrOperatorMessage) || !strings.Contains(err.Error(), "operator group") {
		t.Fatalf("missing operator group: %v", err)
	}
}

func TestTestRejectsBadCredentials(t *testing.T) {
	cl, cfg := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusUnauthorized) }, nil)
	if err := cl.Test(context.Background(), cfg); !errors.Is(err, incident.ErrOperatorMessage) {
		t.Fatalf("err=%v", err)
	}
}
