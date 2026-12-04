// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cluster

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/middleware"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// TestMountContributesTheStandbyGate checks Mount puts the HA controller's standby gate at
// the node-state phase (it was a process-wide flag the router read), that it follows the
// controller's own state, and that no controller contributes nothing.
func TestMountContributesTheStandbyGate(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	app := router.NewAppDeps(&config.Config{}, nil, nil, nil, nil, nil, nil, nil, nil, logger)
	ha := &HAController{standby: &middleware.StandbyState{}, logger: logger}
	Mount(app, NewService(nil, nil, logger, nil), ha)

	gates := app.ProtectedGates()
	if len(gates) != 1 || gates[0].Name != "standby" || gates[0].Phase != router.PhaseNodeState {
		t.Fatalf("gates = %+v, want one standby gate at node-state", gates)
	}
	h := gates[0].Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	post := func() int {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/containers/x/stop", nil))
		return rec.Code
	}
	if post() != http.StatusOK {
		t.Fatal("an active node refused a write")
	}
	ha.standby.Mark(true)
	if post() != http.StatusServiceUnavailable {
		t.Fatal("a standby accepted a write")
	}

	bare := router.NewAppDeps(&config.Config{}, nil, nil, nil, nil, nil, nil, nil, nil, logger)
	Mount(bare, NewService(nil, nil, logger, nil), nil)
	if len(bare.ProtectedGates()) != 0 {
		t.Fatal("Mount without an HA controller contributed a gate")
	}
}
