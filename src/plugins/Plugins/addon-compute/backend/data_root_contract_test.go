// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"
)

// The host's side of the delegate participant wire, copied verbatim from
// src/backend/modules/dataroot/plugin_participants.go. A plugin cannot import the host's
// module, so the copy is the contract: a renamed tag on either side fails this file.

type hostPluginEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Code    string          `json:"code"`
	Error   string          `json:"error"`
}

type hostDelegateApply struct {
	MoveID   string `json:"moveId"`
	ItemID   string `json:"itemId"`
	FromRoot string `json:"fromRoot"`
	ToRoot   string `json:"toRoot"`
}

type hostDelegateStatus struct {
	State    string `json:"state"`
	Message  string `json:"message,omitempty"`
	Progress int    `json:"progress,omitempty"`
}

// The host's states, from the same file.
var hostDelegateStates = []string{"pending", "running", "done", "failed"}

// The host's compute_purge slot, copied from src/backend/core/agent/protocol.go.
type hostComputePurge struct {
	Path      string   `json:"path"`
	Plan      bool     `json:"plan,omitempty"`
	Items     []string `json:"items,omitempty"`
	Entries   int64    `json:"entries,omitempty"`
	Removed   int64    `json:"removed,omitempty"`
	Refusal   string   `json:"refusal,omitempty"`
	Detail    []string `json:"detail,omitempty"`
	Completed bool     `json:"completed,omitempty"`
}

// callAsHost serves one request the way callPlugin builds it: ?env= plus the route's own
// query, a JSON body, and an envelope it decodes into the host's own structs.
func callAsHost(t *testing.T, h *Handler, method, path string, query url.Values, body any, into *hostDelegateStatus) (int, hostPluginEnvelope) {
	t.Helper()
	var raw []byte
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
	}
	req := withTestUser(httptest.NewRequest(method, path+"?"+query.Encode(), bytes.NewReader(raw)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	switch method {
	case http.MethodPost:
		h.HandleDataRootApply(rec, req)
	default:
		h.HandleDataRootStatus(rec, req)
	}
	var env hostPluginEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("%s %s answered an envelope the host cannot read: %v\n%s", method, path, err, rec.Body.String())
	}
	if into != nil && len(env.Data) > 0 && string(env.Data) != "null" {
		if err := json.Unmarshal(env.Data, into); err != nil {
			t.Fatalf("%s %s data does not decode into the host's DelegateStatus: %v", method, path, err)
		}
	}
	return rec.Code, env
}

func hostStatusQuery(env, moveID, itemID string) url.Values {
	return url.Values{"env": {env}, "moveId": {moveID}, "itemId": {itemID}}
}

func TestDelegateWireMatchesTheHost(t *testing.T) {
	rpc := newRootsRPC()
	rpc.echoKeepSource = true
	svc := rootsService(t, rpc)
	announce(svc, "env1", "/srv/data", "m1")
	h := moverHandler(svc)

	// Before any apply the host must read pending, which is what makes it apply.
	var st hostDelegateStatus
	code, env := callAsHost(t, h, http.MethodGet, "/api/compute/data-root/status", hostStatusQuery("env1", "m1", "i1"), nil, &st)
	if code != http.StatusOK || !env.Success || st.State != "pending" {
		t.Fatalf("status before apply: %d %+v %+v", code, env, st)
	}

	apply := hostDelegateApply{MoveID: "m1", ItemID: "i1", FromRoot: "/srv/old", ToRoot: "/srv/data"}
	code, env = callAsHost(t, h, http.MethodPost, "/api/compute/data-root/apply", url.Values{"env": {"env1"}}, apply, &st)
	if code != http.StatusOK || !env.Success {
		t.Fatalf("apply with the host's body: %d %+v", code, env)
	}
	if !slices.Contains(hostDelegateStates, st.State) {
		t.Fatalf("apply answered state %q, outside the host's vocabulary", st.State)
	}
	waitDataRootState(t, svc, "env1", moveSwitched)
	if got := svc.DataRootMoveStatus(context.Background(), "env1"); got.DataRoot != "/srv/data" || got.MoveID != "m1" {
		t.Fatalf("toRoot/moveId not read from the host's body: %+v", got)
	}

	// The host re-applies on pending and after a restart: the same move must not start twice.
	code, env = callAsHost(t, h, http.MethodPost, "/api/compute/data-root/apply", url.Values{"env": {"env1"}}, apply, &st)
	if code != http.StatusOK || !env.Success || st.State != "running" {
		t.Fatalf("second apply of the same move: %d %+v %+v", code, env, st)
	}
	moves := 0
	for _, m := range rpc.migrates {
		if !m.Plan {
			moves++
		}
	}
	if moves != 1 {
		t.Fatalf("the same move relocated %d times", moves)
	}

	code, _ = callAsHost(t, h, http.MethodGet, "/api/compute/data-root/status", hostStatusQuery("env1", "m1", "i1"), nil, &st)
	if code != http.StatusOK || st.State != "running" || st.Message == "" {
		t.Fatalf("status in the health window: %d %+v", code, st)
	}
	// Another move id is not this record: pending, so the host applies it.
	callAsHost(t, h, http.MethodGet, "/api/compute/data-root/status", hostStatusQuery("env1", "other", "i9"), nil, &st)
	if st.State != "pending" {
		t.Fatalf("status of an unknown move = %+v, want pending", st)
	}

	now := time.Now()
	svc.DriveDataRootMoves(context.Background(), now)
	svc.DriveDataRootMoves(context.Background(), now.Add(dataRootHealthWindow))
	callAsHost(t, h, http.MethodGet, "/api/compute/data-root/status", hostStatusQuery("env1", "m1", "i1"), nil, &st)
	if st.State != "done" || st.Progress != 100 {
		t.Fatalf("status after the health window = %+v, want done", st)
	}
}

func TestDelegateWireReportsARefusalTheHostFails(t *testing.T) {
	svc := rootsService(t, newRootsRPC())
	announce(svc, "env1", "/srv/data", "m1")
	h := moverHandler(svc)
	apply := hostDelegateApply{MoveID: "m1", ItemID: "i1", ToRoot: "/srv/data"}
	var st hostDelegateStatus
	code, env := callAsHost(t, h, http.MethodPost, "/api/compute/data-root/apply", url.Values{"env": {"env1"}}, apply, &st)
	// runDelegate fails the item on any 4xx from apply.
	if code < 400 || code >= 500 || env.Success || env.Code != codeKeepSourceUnsupported {
		t.Fatalf("apply against an agent that would delete the source: %d %+v", code, env)
	}
	callAsHost(t, h, http.MethodGet, "/api/compute/data-root/status", hostStatusQuery("env1", "m1", "i1"), nil, &st)
	if st.State != "failed" || st.Message != "dataRoot.move.reason.keep_source_unsupported" {
		t.Fatalf("status of a refused move = %+v", st)
	}
}

func TestPurgeWireMatchesTheHost(t *testing.T) {
	body, err := json.Marshal(agentComputePayload{Purge: &agentPurge{Path: "/var/lib/mcharbor/compute/vm", Plan: true}})
	if err != nil {
		t.Fatal(err)
	}
	var slot struct {
		Purge *hostComputePurge `json:"purge"`
	}
	if err := json.Unmarshal(body, &slot); err != nil || slot.Purge == nil ||
		slot.Purge.Path != "/var/lib/mcharbor/compute/vm" || !slot.Purge.Plan {
		t.Fatalf("request as the host reads it: %s -> %+v (%v)", body, slot.Purge, err)
	}

	reply, err := json.Marshal(map[string]any{"purge": hostComputePurge{
		Path: "/a", Items: []string{"x"}, Entries: 3, Removed: 2, Refusal: "purge_in_use",
		Detail: []string{"qemu 41"}, Completed: true,
	}})
	if err != nil {
		t.Fatal(err)
	}
	var back agentComputePayload
	if err := json.Unmarshal(reply, &back); err != nil || back.Purge == nil {
		t.Fatalf("reply: %v", err)
	}
	got := *back.Purge
	if got.Path != "/a" || got.Refusal != "purge_in_use" || len(got.Detail) != 1 || !got.Completed ||
		got.Removed != 2 || got.Entries != 3 || len(got.Items) != 1 {
		t.Fatalf("reply as the plugin reads it: %+v", got)
	}
}
