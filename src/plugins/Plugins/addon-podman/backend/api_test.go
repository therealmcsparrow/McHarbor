// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestListPodsReadsTheLibpodReport(t *testing.T) {
	r := newRig(t, &fakeLibpod{}, nil)
	code, body := r.do(t, http.MethodGet, "/api/podman/pods?env=e1", "")
	if code != http.StatusOK {
		t.Fatalf("status %d: %v", code, body)
	}
	pods := body["data"].([]any)
	if len(pods) != 1 {
		t.Fatalf("want 1 pod, got %v", pods)
	}
	p := pods[0].(map[string]any)
	if p["id"] != "p1" || p["name"] != "web" || p["status"] != "Degraded" || p["containerCount"] != float64(2) || p["runningCount"] != float64(1) {
		t.Fatalf("pod mapped wrongly: %v", p)
	}
	if p["environmentId"] != "e1" {
		t.Fatalf("environmentId missing: %v", p)
	}
}

func TestInspectPodReturnsContainers(t *testing.T) {
	r := newRig(t, &fakeLibpod{}, nil)
	code, body := r.do(t, http.MethodGet, "/api/podman/pods/web?env=e1", "")
	if code != http.StatusOK {
		t.Fatalf("status %d: %v", code, body)
	}
	d := body["data"].(map[string]any)
	if d["state"] != "Degraded" || len(d["containers"].([]any)) != 2 || d["infraContainerId"] != "c1" {
		t.Fatalf("inspect mapped wrongly: %v", d)
	}
}

// A Docker daemon answers 404 on every libpod path; the plugin must say so in
// its own words and never forward a mutation to it.
func TestDockerEnvironmentIsRefusedAsNotPodman(t *testing.T) {
	lib := &fakeLibpod{docker: true}
	r := newRig(t, lib, nil)
	code, body := r.do(t, http.MethodPost, "/api/podman/pods/web/stop?env=e1", "")
	if code != http.StatusConflict || body["code"] != "podman.not_podman" {
		t.Fatalf("want 409 podman.not_podman, got %d %v", code, body)
	}
	for _, c := range lib.seen() {
		if !strings.HasSuffix(c.Path, "/_ping") {
			t.Fatalf("a non-ping request reached a Docker daemon: %+v", c)
		}
	}
	code, body = r.do(t, http.MethodGet, "/api/podman/status?env=e1", "")
	if code != http.StatusOK {
		t.Fatalf("status route: %d %v", code, body)
	}
	st := body["data"].(map[string]any)
	if st["podman"] != false || st["reason"] != "podman.not_podman" {
		t.Fatalf("status must report not-podman: %v", st)
	}
}

func TestStatusReportsPodmanAPIVersion(t *testing.T) {
	r := newRig(t, &fakeLibpod{}, nil)
	_, body := r.do(t, http.MethodGet, "/api/podman/status?env=e1", "")
	st := body["data"].(map[string]any)
	if st["podman"] != true || st["apiVersion"] != "5.2.0" {
		t.Fatalf("status: %v", st)
	}
}

func TestAgentEnvironmentIsRefusedBeforeAnyDial(t *testing.T) {
	r := newRig(t, &fakeLibpod{}, errResolver{err: ErrAgentTransport})
	code, body := r.do(t, http.MethodGet, "/api/podman/pods?env=e1", "")
	if code != http.StatusConflict || body["code"] != "podman.agent_unsupported" {
		t.Fatalf("want 409 podman.agent_unsupported, got %d %v", code, body)
	}
	_, body = r.do(t, http.MethodGet, "/api/podman/status?env=e1", "")
	if st := body["data"].(map[string]any); st["podman"] != false || st["reason"] != "podman.agent_unsupported" {
		t.Fatalf("status must carry the agent reason: %v", st)
	}
}

func TestEnvironmentIsRequired(t *testing.T) {
	r := newRig(t, &fakeLibpod{}, nil)
	code, body := r.do(t, http.MethodGet, "/api/podman/pods", "")
	if code != http.StatusBadRequest || body["code"] != "podman.environment_required" {
		t.Fatalf("got %d %v", code, body)
	}
}

func TestPodActionsReachLibpod(t *testing.T) {
	for _, action := range []string{"start", "stop", "restart", "pause", "unpause", "kill"} {
		lib := &fakeLibpod{}
		r := newRig(t, lib, nil)
		code, body := r.do(t, http.MethodPost, "/api/podman/pods/web/"+action+"?env=e1", "")
		if code != http.StatusOK {
			t.Fatalf("%s: %d %v", action, code, body)
		}
		m := lib.mutations()
		if len(m) != 1 || m[0].Path != "/v4.0.0/libpod/pods/web/"+action {
			t.Fatalf("%s: upstream calls %+v", action, m)
		}
	}
}

func TestInvalidInputNeverReachesLibpod(t *testing.T) {
	cases := []struct{ method, path, body, code string }{
		{http.MethodPost, "/api/podman/pods/web/rm?env=e1", "", "podman.invalid_action"},
		{http.MethodPost, "/api/podman/pods/..%2Fcontainers/stop?env=e1", "", "podman.invalid_pod"},
		{http.MethodDelete, "/api/podman/pods/-x?env=e1", "", "podman.invalid_pod"},
		{http.MethodGet, "/api/podman/kube/generate/a%20b?env=e1", "", "podman.invalid_pod"},
		{http.MethodPost, "/api/podman/kube/play?env=e1", `{"yaml":"   "}`, "podman.invalid_yaml"},
		{http.MethodPost, "/api/podman/kube/down?env=e1", `{"yaml":"` + strings.Repeat("a", maxKubeYAML+1) + `"}`, "podman.invalid_yaml"},
		{http.MethodPost, "/api/podman/kube/play?env=e1", `not json`, "podman.invalid_body"},
	}
	for _, c := range cases {
		lib := &fakeLibpod{}
		r := newRig(t, lib, nil)
		code, body := r.do(t, c.method, c.path, c.body)
		if code != http.StatusBadRequest || body["code"] != c.code {
			t.Errorf("%s %s: want 400 %s, got %d %v", c.method, c.path, c.code, code, body)
		}
		if n := len(lib.seen()); n != 0 {
			t.Errorf("%s %s: %d upstream requests for invalid input", c.method, c.path, n)
		}
	}
}

func TestRemovePodForwardsForceAndMapsNotFound(t *testing.T) {
	lib := &fakeLibpod{}
	r := newRig(t, lib, nil)
	if code, body := r.do(t, http.MethodDelete, "/api/podman/pods/web?env=e1&force=true", ""); code != http.StatusOK {
		t.Fatalf("remove: %d %v", code, body)
	}
	m := lib.mutations()
	if len(m) != 1 || m[0].Method != http.MethodDelete || m[0].Path != "/v4.0.0/libpod/pods/web" || m[0].Query != "force=true" {
		t.Fatalf("upstream: %+v", m)
	}

	gone := &fakeLibpod{status: map[string]int{"DELETE /v4.0.0/libpod/pods/web": http.StatusNotFound}}
	r = newRig(t, gone, nil)
	code, body := r.do(t, http.MethodDelete, "/api/podman/pods/web?env=e1", "")
	if code != http.StatusNotFound || body["code"] != "podman.pod_not_found" {
		t.Fatalf("want 404 podman.pod_not_found, got %d %v", code, body)
	}
	if !strings.Contains(body["error"].(string), "pod does not exist") {
		t.Fatalf("message lost: %v", body)
	}
}

func TestLibpodRefusalKeepsItsMessage(t *testing.T) {
	lib := &fakeLibpod{status: map[string]int{"POST /v4.0.0/libpod/pods/web/start": http.StatusInternalServerError}}
	r := newRig(t, lib, nil)
	code, body := r.do(t, http.MethodPost, "/api/podman/pods/web/start?env=e1", "")
	if code != http.StatusBadGateway || body["code"] != "podman.action_failed" {
		t.Fatalf("got %d %v", code, body)
	}
}

func TestKubePlaySendsTheYAMLVerbatim(t *testing.T) {
	lib := &fakeLibpod{}
	r := newRig(t, lib, nil)
	yaml := "apiVersion: v1\nkind: Pod\nmetadata:\n  name: web\n"
	raw, err := json.Marshal(map[string]any{"yaml": yaml, "replace": true})
	if err != nil {
		t.Fatal(err)
	}
	code, body := r.do(t, http.MethodPost, "/api/podman/kube/play?env=e1", string(raw))
	if code != http.StatusOK {
		t.Fatalf("play: %d %v", code, body)
	}
	m := lib.mutations()
	if len(m) != 1 || m[0].Path != "/v4.0.0/libpod/play/kube" || m[0].Body != yaml || !strings.Contains(m[0].Query, "replace=true") {
		t.Fatalf("upstream: %+v", m)
	}
	d := body["data"].(map[string]any)
	if d["pods"].([]any)[0] != "p9" || d["volumes"].([]any)[0] != "data" {
		t.Fatalf("report: %v", d)
	}
}

func TestKubeDownTearsDownWithDelete(t *testing.T) {
	lib := &fakeLibpod{}
	r := newRig(t, lib, nil)
	code, body := r.do(t, http.MethodPost, "/api/podman/kube/down?env=e1", `{"yaml":"kind: Pod\nmetadata:\n  name: web\n","force":true}`)
	if code != http.StatusOK {
		t.Fatalf("down: %d %v", code, body)
	}
	m := lib.mutations()
	if len(m) != 1 || m[0].Method != http.MethodDelete || m[0].Path != "/v4.0.0/libpod/play/kube" || m[0].Query != "force=true" {
		t.Fatalf("upstream: %+v", m)
	}
	if d := body["data"].(map[string]any); d["pods"].([]any)[0] != "p9" {
		t.Fatalf("report: %v", d)
	}
}

func TestKubeGenerateReturnsYAML(t *testing.T) {
	lib := &fakeLibpod{}
	r := newRig(t, lib, nil)
	code, body := r.do(t, http.MethodGet, "/api/podman/kube/generate/web?env=e1", "")
	if code != http.StatusOK {
		t.Fatalf("generate: %d %v", code, body)
	}
	if !strings.Contains(body["data"].(map[string]any)["yaml"].(string), "kind: Pod") {
		t.Fatalf("yaml: %v", body)
	}
	last := lib.seen()[len(lib.seen())-1]
	if last.Query != "names=web" {
		t.Fatalf("generate query: %+v", last)
	}
}
