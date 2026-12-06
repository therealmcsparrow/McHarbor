// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"
)

// fakeQuadletHost is an agent host's quadlet directory and systemd, in memory.
type fakeQuadletHost struct {
	mu    sync.Mutex
	files map[string]string
	ops   []string
	// refuse answers every operation with this agent error code.
	refuse string
	// hostUnits are services the host already has; a write that would shadow one is
	// refused unless it carries allowShadow, as the agent does.
	hostUnits       map[string]bool
	lastAllowShadow bool
	// states, when set, is each unit's ActiveState: stop and start move it, and a stop
	// reports deactivating for stopLag list calls first, as systemd does.
	states  map[string]string
	stopLag int
	lagLeft map[string]int
}

func (h *fakeQuadletHost) serve(req podmanWire) (podmanWire, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ops = append(h.ops, strings.TrimSpace(req.Operation+" "+req.Name))
	if h.refuse != "" {
		return podmanWire{ErrorCode: h.refuse, Error: "the agent said " + h.refuse}, errors.New("agent refused the quadlet_request: the agent said " + h.refuse)
	}
	switch req.Operation {
	case "list":
		var names []string
		for n := range h.files {
			names = append(names, n)
		}
		sort.Strings(names)
		out := podmanWire{Success: true, Units: []quadletWireUnit{}}
		for _, n := range names {
			out.Units = append(out.Units, quadletWireUnit{Name: n, Service: strings.TrimSuffix(n, ".container") + ".service", Size: int64(len(h.files[n])), ActiveState: h.stateOf(n)})
		}
		return out, nil
	case "read":
		c, ok := h.files[req.Name]
		if !ok {
			return podmanWire{ErrorCode: "not_found", Error: "quadlet does not exist"}, errors.New("agent refused the quadlet_request: quadlet does not exist")
		}
		return podmanWire{Success: true, Content: c}, nil
	case "write":
		h.lastAllowShadow = req.AllowShadow
		if h.hostUnits[quadletUnitService(req.Name)] && !req.AllowShadow {
			return podmanWire{ErrorCode: "shadows_host_unit", Error: "already exists"}, errors.New("agent refused the quadlet_request: already exists")
		}
		h.files[req.Name] = req.Content
	case "stop", "start":
		if h.states != nil {
			if req.Operation == "start" {
				h.states[req.Name] = "active"
				break
			}
			h.states[req.Name] = "inactive"
			if h.lagLeft == nil {
				h.lagLeft = map[string]int{}
			}
			h.lagLeft[req.Name] = h.stopLag
		}
	case "remove":
		if _, ok := h.files[req.Name]; !ok {
			return podmanWire{ErrorCode: "not_found", Error: "gone"}, errors.New("agent refused the quadlet_request: gone")
		}
		delete(h.files, req.Name)
	}
	return podmanWire{Success: true}, nil
}

// stateOf is a unit's ActiveState; the caller holds h.mu.
func (h *fakeQuadletHost) stateOf(name string) string {
	if h.states == nil {
		return "active"
	}
	if h.lagLeft[name] > 0 {
		h.lagLeft[name]--
		return "deactivating"
	}
	if s, ok := h.states[name]; ok {
		return s
	}
	return "active"
}

func (h *fakeQuadletHost) seen() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.ops...)
}

type recordingAudit struct {
	mu     sync.Mutex
	events []string
}

func (a *recordingAudit) Emit(event string, fields map[string]any) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, event+"|"+fields["entity_id"].(string)+"|"+fields["severity"].(string))
	return nil
}

func newQuadletRig(t *testing.T, files map[string]string) (*rig, *fakeQuadletHost, *recordingAudit) {
	t.Helper()
	host := &fakeQuadletHost{files: files}
	rpc := &fakeRPC{lib: &fakeLibpod{}, quadlets: host.serve}
	r := newAgentRig(t, rpc)
	audits := &recordingAudit{}
	r.handler.audits = audits
	return r, host, audits
}

func putBody(t *testing.T, content string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]string{"content": content})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestQuadletsOnASocketEnvironmentSayTheyNeedAnAgent(t *testing.T) {
	r := newRig(t, &fakeLibpod{}, nil)
	code, body := r.do(t, http.MethodGet, "/api/podman/quadlets?env=e1", "")
	data := body["data"].(map[string]any)
	if code != http.StatusOK || data["available"] != false || data["reason"] != "podman.quadlets_need_agent" {
		t.Fatalf("got %d %v", code, body)
	}
	code, body = r.do(t, http.MethodPut, "/api/podman/quadlets/web.container?env=e1", putBody(t, plainContainer))
	if code != http.StatusConflict || body["code"] != "podman.quadlets_need_agent" {
		t.Fatalf("write on a socket env: %d %v", code, body)
	}
}

func TestQuadletListAndRead(t *testing.T) {
	r, _, _ := newQuadletRig(t, map[string]string{"web.container": plainContainer})
	code, body := r.do(t, http.MethodGet, "/api/podman/quadlets?env=e1", "")
	data := body["data"].(map[string]any)
	units := data["units"].([]any)
	if code != http.StatusOK || data["available"] != true || len(units) != 1 {
		t.Fatalf("list: %d %v", code, body)
	}
	u := units[0].(map[string]any)
	if u["name"] != "web.container" || u["kind"] != "container" || u["service"] != "web.service" || u["activeState"] != "active" {
		t.Fatalf("unit %v", u)
	}
	code, body = r.do(t, http.MethodGet, "/api/podman/quadlets/web.container?env=e1", "")
	if code != http.StatusOK || body["data"].(map[string]any)["content"] != plainContainer {
		t.Fatalf("read: %d %v", code, body)
	}
	code, body = r.do(t, http.MethodGet, "/api/podman/quadlets/none.container?env=e1", "")
	if code != http.StatusNotFound || body["code"] != "podman.quadlet_not_found" {
		t.Fatalf("read missing: %d %v", code, body)
	}
}

func TestQuadletWriteReloadsAndAudits(t *testing.T) {
	r, host, audits := newQuadletRig(t, map[string]string{})
	code, body := r.do(t, http.MethodPut, "/api/podman/quadlets/web.container?env=e1", putBody(t, plainContainer))
	if code != http.StatusOK {
		t.Fatalf("write: %d %v", code, body)
	}
	if got := strings.Join(host.seen(), "|"); got != "write web.container|reload" {
		t.Fatalf("agent ops %q", got)
	}
	if host.files["web.container"] != plainContainer {
		t.Fatal("content not written verbatim")
	}
	if len(audits.events) != 1 || audits.events[0] != "plugin.podman.quadlet.written|web.container|warning" {
		t.Fatalf("audit %v", audits.events)
	}
}

// A unit that reaches the host is refused before the agent is asked anything, unless the
// caller holds the global host_self.manage, exactly like a kube play.
func TestQuadletWriteKeepsTheHostAccessGuard(t *testing.T) {
	r, host, audits := newQuadletRig(t, map[string]string{})
	perms := &fakePerms{}
	r.handler.perms = perms
	unit := "[Container]\nImage=x\nPodmanArgs=--privileged\nVolume=/:/host\n"
	code, body := r.do(t, http.MethodPut, "/api/podman/quadlets/root.container?env=e1", putBody(t, unit))
	if code != http.StatusForbidden || body["code"] != "podman.quadlet_host_access_required" {
		t.Fatalf("want 403, got %d %v", code, body)
	}
	if len(host.seen()) != 0 {
		t.Fatalf("the agent was asked %v", host.seen())
	}
	if len(audits.events) != 1 || !strings.HasPrefix(audits.events[0], "plugin.podman.quadlet.refused") {
		t.Fatalf("audit %v", audits.events)
	}
	if !strings.Contains(perms.asked[0], "||host_self.manage") {
		t.Fatalf("asked %v, want the global host_self.manage", perms.asked)
	}

	perms.allow = map[string]bool{"host_self.manage": true}
	if code, body := r.do(t, http.MethodPut, "/api/podman/quadlets/root.container?env=e1", putBody(t, unit)); code != http.StatusOK {
		t.Fatalf("with host_self.manage: %d %v", code, body)
	}
}

func TestQuadletWriteRefusesBadInputBeforeTheAgent(t *testing.T) {
	r, host, _ := newQuadletRig(t, map[string]string{})
	cases := []struct {
		path, body, code string
	}{
		{"/api/podman/quadlets/web.service?env=e1", putBody(t, plainContainer), "podman.invalid_quadlet_name"},
		{"/api/podman/quadlets/..%2Fweb.container?env=e1", putBody(t, plainContainer), "podman.invalid_quadlet_name"},
		{"/api/podman/quadlets/web.container?env=e1", putBody(t, "Image=x\n"), "podman.invalid_quadlet"},
		{"/api/podman/quadlets/web.container?env=e1", "{", "podman.invalid_body"},
	}
	for _, tc := range cases {
		code, body := r.do(t, http.MethodPut, tc.path, tc.body)
		if code != http.StatusBadRequest || body["code"] != tc.code {
			t.Errorf("%s: %d %v, want 400 %s", tc.path, code, body, tc.code)
		}
	}
	if len(host.seen()) != 0 {
		t.Fatalf("the agent was asked %v", host.seen())
	}
}

func TestQuadletRemoveStopsRemovesAndReloads(t *testing.T) {
	r, host, audits := newQuadletRig(t, map[string]string{"web.container": plainContainer})
	code, body := r.do(t, http.MethodDelete, "/api/podman/quadlets/web.container?env=e1", "")
	if code != http.StatusOK {
		t.Fatalf("remove: %d %v", code, body)
	}
	if got := strings.Join(host.seen(), "|"); got != "stop web.container|remove web.container|reload" {
		t.Fatalf("agent ops %q", got)
	}
	if len(audits.events) != 1 || audits.events[0] != "plugin.podman.quadlet.removed|web.container|warning" {
		t.Fatalf("audit %v", audits.events)
	}
	code, body = r.do(t, http.MethodDelete, "/api/podman/quadlets/web.container?env=e1", "")
	if code != http.StatusNotFound || body["code"] != "podman.quadlet_not_found" {
		t.Fatalf("second remove: %d %v", code, body)
	}
}

func TestQuadletActions(t *testing.T) {
	r, host, audits := newQuadletRig(t, map[string]string{"web.container": plainContainer})
	for _, action := range []string{"start", "stop"} {
		if code, body := r.do(t, http.MethodPost, "/api/podman/quadlets/web.container/"+action+"?env=e1", ""); code != http.StatusOK {
			t.Fatalf("%s: %d %v", action, code, body)
		}
	}
	code, body := r.do(t, http.MethodPost, "/api/podman/quadlets/web.container/enable?env=e1", "")
	if code != http.StatusBadRequest || body["code"] != "podman.invalid_action" {
		t.Fatalf("enable: %d %v", code, body)
	}
	if got := strings.Join(host.seen(), "|"); got != "start web.container|stop web.container" {
		t.Fatalf("agent ops %q", got)
	}
	if len(audits.events) != 2 || audits.events[1] != "plugin.podman.quadlet.stop|web.container|warning" {
		t.Fatalf("audit %v", audits.events)
	}
}

func TestQuadletAgentRefusals(t *testing.T) {
	cases := []struct {
		refuse string
		list   string
		status int
		code   string
	}{
		{"unsupported", "podman.quadlets_unsupported", http.StatusConflict, "podman.quadlets_unsupported"},
		{"failed", "", http.StatusBadGateway, "podman.quadlet_failed"},
	}
	for _, tc := range cases {
		r, host, _ := newQuadletRig(t, map[string]string{})
		host.refuse = tc.refuse
		code, body := r.do(t, http.MethodGet, "/api/podman/quadlets?env=e1", "")
		if tc.list != "" {
			if code != http.StatusOK || body["data"].(map[string]any)["reason"] != tc.list {
				t.Errorf("%s list: %d %v", tc.refuse, code, body)
			}
		}
		code, body = r.do(t, http.MethodPost, "/api/podman/quadlets/web.container/start?env=e1", "")
		if code != tc.status || body["code"] != tc.code {
			t.Errorf("%s start: %d %v, want %d %s", tc.refuse, code, body, tc.status, tc.code)
		}
	}
	r := newAgentRig(t, &fakeRPC{err: &codedErr{"agent_outdated", "quadlet_request needs agent 2026.12.01 build 999912312359 or newer"}})
	code, body := r.do(t, http.MethodGet, "/api/podman/quadlets?env=e1", "")
	if code != http.StatusOK || body["data"].(map[string]any)["reason"] != "podman.agent_outdated" {
		t.Errorf("outdated list: %d %v", code, body)
	}
}

// Reading a unit reveals its Environment lines, so each read leaves a warning row naming it.
func TestQuadletReadIsAuditedAtWarning(t *testing.T) {
	r, _, audits := newQuadletRig(t, map[string]string{"web.container": plainContainer})
	if code, body := r.do(t, http.MethodGet, "/api/podman/quadlets/web.container?env=e1", ""); code != http.StatusOK {
		t.Fatalf("read: %d %v", code, body)
	}
	if len(audits.events) != 1 || audits.events[0] != "plugin.podman.quadlet.read|web.container|warning" {
		t.Fatalf("audit %v", audits.events)
	}
	if code, _ := r.do(t, http.MethodGet, "/api/podman/quadlets/none.container?env=e1", ""); code != http.StatusNotFound || len(audits.events) != 1 {
		t.Fatalf("a failed read wrote an audit row: %v", audits.events)
	}
}

// A [Unit] dependency on another quadlet in the directory needs no host_self.manage; one on
// a host unit does, and the directory is listed only when a dependency names another unit.
func TestQuadletWriteChecksDependenciesAgainstTheDirectory(t *testing.T) {
	r, host, _ := newQuadletRig(t, map[string]string{"db.container": "[Container]\nImage=postgres\n"})
	r.handler.perms = &fakePerms{}
	ok := "[Unit]\nRequires=db.service\n[Container]\nImage=x\n"
	if code, body := r.do(t, http.MethodPut, "/api/podman/quadlets/web.container?env=e1", putBody(t, ok)); code != http.StatusOK {
		t.Fatalf("sibling dependency: %d %v", code, body)
	}
	if got := strings.Join(host.seen(), "|"); got != "list|write web.container|reload" {
		t.Fatalf("agent ops %q", got)
	}
	bad := "[Unit]\nWants=debug-shell.service\n[Container]\nImage=x\n"
	code, body := r.do(t, http.MethodPut, "/api/podman/quadlets/evil.container?env=e1", putBody(t, bad))
	if code != http.StatusForbidden || body["code"] != "podman.quadlet_host_access_required" {
		t.Fatalf("host dependency: %d %v", code, body)
	}
	if _, written := host.files["evil.container"]; written {
		t.Fatal("a unit depending on a host unit was written")
	}
}

func TestQuadletWriteFailsClosedWhenTheDirectoryCannotBeListed(t *testing.T) {
	r, host, _ := newQuadletRig(t, map[string]string{})
	host.refuse = "failed"
	code, body := r.do(t, http.MethodPut, "/api/podman/quadlets/web.container?env=e1",
		putBody(t, "[Unit]\nWants=db.service\n[Container]\nImage=x\n"))
	if code != http.StatusBadGateway || body["code"] != "podman.quadlet_failed" {
		t.Fatalf("got %d %v", code, body)
	}
	if got := strings.Join(host.seen(), "|"); got != "list" {
		t.Fatalf("agent ops %q", got)
	}
}

// A quadlet named after a unit the host cannot do without is refused before the agent is
// asked, whatever the caller holds: replacing sshd or the agent cuts the host off.
func TestQuadletWriteRefusesACriticalUnitName(t *testing.T) {
	r, host, _ := newQuadletRig(t, map[string]string{})
	r.handler.perms = &fakePerms{allow: map[string]bool{"host_self.manage": true}}
	for _, name := range []string{"sshd.container", "ssh.kube", "dbus.container", "systemd-journald.container",
		"mcharbor-agent.container", "getty.container", "NetworkManager.container", "SSHD.container"} {
		code, body := r.do(t, http.MethodPut, "/api/podman/quadlets/"+name+"?env=e1", putBody(t, plainContainer))
		if code != http.StatusBadRequest || body["code"] != "podman.quadlet_reserved_name" {
			t.Errorf("%s: %d %v", name, code, body)
		}
	}
	if len(host.seen()) != 0 {
		t.Fatalf("the agent was asked %v", host.seen())
	}
	// A pod's service carries -pod, so sshd.pod makes sshd-pod.service and shadows nothing.
	if code, body := r.do(t, http.MethodPut, "/api/podman/quadlets/sshd.pod?env=e1", putBody(t, "[Pod]\nPodName=x\n")); code != http.StatusOK {
		t.Fatalf("sshd.pod: %d %v", code, body)
	}
}

// The agent refuses a write whose service already exists on the host; the plugin tells it
// whether the caller holds host_self.manage and maps the refusal to its own code.
func TestQuadletWriteMapsTheAgentShadowRefusal(t *testing.T) {
	r, host, audits := newQuadletRig(t, map[string]string{})
	host.hostUnits = map[string]bool{"backup.service": true}
	perms := &fakePerms{}
	r.handler.perms = perms
	code, body := r.do(t, http.MethodPut, "/api/podman/quadlets/backup.container?env=e1", putBody(t, plainContainer))
	if code != http.StatusForbidden || body["code"] != "podman.quadlet_shadows_host_unit" {
		t.Fatalf("want 403, got %d %v", code, body)
	}
	if _, written := host.files["backup.container"]; written {
		t.Fatal("a unit shadowing a host unit was written")
	}
	if len(audits.events) != 1 || !strings.HasPrefix(audits.events[0], "plugin.podman.quadlet.refused") {
		t.Fatalf("audit %v", audits.events)
	}
	perms.allow = map[string]bool{"host_self.manage": true}
	if code, body := r.do(t, http.MethodPut, "/api/podman/quadlets/backup.container?env=e1", putBody(t, plainContainer)); code != http.StatusOK {
		t.Fatalf("with host_self.manage: %d %v", code, body)
	}
	if !host.lastAllowShadow {
		t.Fatal("the write did not tell the agent the caller holds host_self.manage")
	}
}

// Pod= joins the container to a pod someone else wrote; that pod is read and guarded too.
func TestQuadletWriteGuardsThePodItJoins(t *testing.T) {
	files := map[string]string{
		"hostnet.pod": "[Pod]\nNetwork=host\n",
		"safe.pod":    "[Pod]\nPodName=safe\n",
		"broken.pod":  "Network=host\n",
	}
	r, host, _ := newQuadletRig(t, files)
	perms := &fakePerms{}
	r.handler.perms = perms
	unit := func(pod string) string { return putBody(t, "[Container]\nImage=x\nPod="+pod+"\n") }

	if code, body := r.do(t, http.MethodPut, "/api/podman/quadlets/a.container?env=e1", unit("safe.pod")); code != http.StatusOK {
		t.Fatalf("safe pod: %d %v", code, body)
	}
	if got := strings.Join(host.seen(), "|"); got != "read safe.pod|write a.container|reload" {
		t.Fatalf("agent ops %q", got)
	}
	code, body := r.do(t, http.MethodPut, "/api/podman/quadlets/b.container?env=e1", unit("hostnet.pod"))
	if code != http.StatusForbidden || body["code"] != "podman.quadlet_host_access_required" ||
		!strings.Contains(body["error"].(string), "Container.Pod") {
		t.Fatalf("host-network pod: %d %v", code, body)
	}
	for _, pod := range []string{"missing.pod", "broken.pod"} {
		code, body := r.do(t, http.MethodPut, "/api/podman/quadlets/c.container?env=e1", unit(pod))
		if code != http.StatusBadRequest || body["code"] != "podman.quadlet_pod_unusable" {
			t.Errorf("%s: %d %v", pod, code, body)
		}
	}
	for _, name := range []string{"b.container", "c.container"} {
		if _, written := host.files[name]; written {
			t.Fatalf("%s was written", name)
		}
	}
	perms.allow = map[string]bool{"host_self.manage": true}
	if code, body := r.do(t, http.MethodPut, "/api/podman/quadlets/b.container?env=e1", unit("hostnet.pod")); code != http.StatusOK {
		t.Fatalf("host-network pod with host_self.manage: %d %v", code, body)
	}
	if code, body := r.do(t, http.MethodPut, "/api/podman/quadlets/c.container?env=e1", unit("missing.pod")); code != http.StatusBadRequest {
		t.Fatalf("a missing pod is refused even with host_self.manage: %d %v", code, body)
	}
}

// An agent that cannot read the pod leaves the guard blind, so the write stops there.
func TestQuadletWriteFailsClosedWhenThePodCannotBeRead(t *testing.T) {
	r, host, _ := newQuadletRig(t, map[string]string{"p.pod": "[Pod]\n"})
	host.refuse = "failed"
	code, body := r.do(t, http.MethodPut, "/api/podman/quadlets/web.container?env=e1",
		putBody(t, "[Container]\nImage=x\nPod=p.pod\n"))
	if code != http.StatusBadGateway || body["code"] != "podman.quadlet_failed" {
		t.Fatalf("got %d %v", code, body)
	}
	if got := strings.Join(host.seen(), "|"); got != "read p.pod" {
		t.Fatalf("agent ops %q", got)
	}
}
