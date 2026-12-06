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
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
)

// The shapes below are copied from the host's caller, src/backend/modules/dataroot/
// plugin_participants.go (pluginEnvelope, pluginWorkload, pluginWorkloadBody and the health
// answer). The host cannot be imported here, so a drift on either side fails this test instead
// of a move.
type hostEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Code    string          `json:"code"`
	Error   string          `json:"error"`
}

type hostWorkload struct {
	Ref     string   `json:"ref"`
	Name    string   `json:"name"`
	Paths   []string `json:"paths"`
	Movable bool     `json:"movable"`
	Reason  string   `json:"reason,omitempty"`
}

type hostWorkloadBody struct {
	Ref       string   `json:"ref"`
	Name      string   `json:"name"`
	Paths     []string `json:"paths"`
	OldPrefix string   `json:"oldPrefix,omitempty"`
	NewPrefix string   `json:"newPrefix,omitempty"`
}

// hostCall builds the request the way callPlugin does: the declared path, ?env= plus the
// route's own query, a JSON body, and the requester as the authenticated user.
func hostCall(t *testing.T, r *rig, method, path string, query url.Values, body any) hostEnvelope {
	t.Helper()
	q := url.Values{}
	for k, v := range query {
		q[k] = v
	}
	q.Set("env", "e1")
	var raw []byte
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path+"?"+q.Encode(), bytes.NewReader(raw))
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "op"}))
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	r.mux.ServeHTTP(rec, req)
	var env hostEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || rec.Code >= http.StatusBadRequest || !env.Success {
		t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
	}
	return env
}

func TestDataRootRoutesSpeakTheHostsWireFormat(t *testing.T) {
	lib := podLib()
	r := newRig(t, lib, nil)
	r.handler.perms = moveGrants()
	seedSpec(t, withSpecs(t, r), "web", "p1", kubeWithHostPath("web", "/srv/data/web/app/data"))

	env := hostCall(t, r, http.MethodGet, dataRootPath, url.Values{"root": {"/srv/data"}}, nil)
	var listed []hostWorkload
	if err := json.Unmarshal(env.Data, &listed); err != nil {
		t.Fatalf("the host cannot read the list: %v (%s)", err, env.Data)
	}
	if len(listed) == 0 || listed[0].Ref != "pod:web" || listed[0].Name != "web" || !listed[0].Movable || len(listed[0].Paths) != 1 {
		t.Fatalf("listed %+v", listed)
	}

	w := listed[0]
	body := hostWorkloadBody{Ref: w.Ref, Name: w.Name, Paths: w.Paths}
	hostCall(t, r, http.MethodPost, dataRootPath+"/stop", nil, body)
	repoint := body
	repoint.OldPrefix, repoint.NewPrefix = "/srv/data", "/mnt/new"
	hostCall(t, r, http.MethodPost, dataRootPath+"/repoint", nil, repoint)
	hostCall(t, r, http.MethodPost, dataRootPath+"/start", nil, body)

	lib.podState["web2"] = "Running"
	env = hostCall(t, r, http.MethodGet, dataRootPath+"/health", url.Values{"ref": {"pod:web2"}}, nil)
	var answer struct {
		Healthy bool `json:"healthy"`
	}
	if err := json.Unmarshal(env.Data, &answer); err != nil || !answer.Healthy {
		t.Fatalf("health %s: %v", env.Data, err)
	}

	empty := newRig(t, &fakeLibpod{docker: true}, nil)
	empty.handler.perms = moveGrants()
	env = hostCall(t, empty, http.MethodGet, dataRootPath, url.Values{"root": {"/srv/data"}}, nil)
	if string(env.Data) != "[]" {
		t.Fatalf("an empty list must be [], got %s", env.Data)
	}
}
