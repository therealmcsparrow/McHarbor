// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// moveGrants are the keys the operator running a move holds.
func moveGrants() *fakePerms {
	return &fakePerms{allow: map[string]bool{permDataRootMove: true, permHostSelf: true, permQuadletsManage: true}}
}

const twoPods = `[` +
	`{"Id":"p1","Name":"web","Status":"Running","Created":"2026-12-01T10:00:00Z","Containers":[]},` +
	`{"Id":"p2","Name":"other","Status":"Running","Created":"2026-12-01T10:00:00Z","Containers":[]},` +
	`{"Id":"p3","Name":"managed","Status":"Running","Created":"2026-12-01T10:00:00Z","Labels":{"PODMAN_SYSTEMD_UNIT":"managed-pod.service"},"Containers":[]},` +
	`{"Id":"p4","Name":"systemd-data","Status":"Running","Created":"2026-12-01T10:00:00Z","Containers":[]}` +
	`]`

func kubeWithHostPath(name, p string) string {
	return "apiVersion: v1\nkind: Pod\nmetadata:\n  name: " + name + "\nspec:\n  containers:\n  - name: app\n    image: x\n" +
		"    volumeMounts:\n    - mountPath: /data\n      name: v0\n  volumes:\n  - hostPath:\n      path: " + p +
		"\n      type: Directory\n    name: v0\n"
}

func podLib() *fakeLibpod {
	return &fakeLibpod{
		podsJSON: twoPods,
		kubeByName: map[string]string{
			"web":          kubeWithHostPath("web", "/srv/data/web/app/data"),
			"other":        kubeWithHostPath("other", "/srv/data2/other"),
			"managed":      kubeWithHostPath("managed", "/srv/data/managed/app"),
			"systemd-data": kubeWithHostPath("systemd-data", "/srv/data/data/app"),
		},
		podState: map[string]string{"up": "Running", "sick": "Degraded"},
	}
}

func workloads(t *testing.T, body map[string]any) []DataRootWorkload {
	t.Helper()
	raw, err := json.Marshal(body["data"])
	if err != nil {
		t.Fatal(err)
	}
	var out []DataRootWorkload
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDataRootRoutesNeedTheGlobalMoveKey(t *testing.T) {
	r := newRig(t, podLib(), nil)
	perms := &fakePerms{allow: map[string]bool{permHostSelf: true, permQuadletsManage: true}}
	r.handler.perms = perms
	for _, c := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/podman/data-root?env=e1&root=/srv/data", ""},
		{http.MethodPost, "/api/podman/data-root/stop?env=e1", `{"ref":"pod:web"}`},
		{http.MethodPost, "/api/podman/data-root/repoint?env=e1", `{"ref":"pod:web","oldPrefix":"/srv/data","newPrefix":"/mnt/new"}`},
		{http.MethodPost, "/api/podman/data-root/start?env=e1", `{"ref":"pod:web"}`},
		{http.MethodGet, "/api/podman/data-root/health?env=e1&ref=pod:web", ""},
	} {
		code, body := r.do(t, c.method, c.path, c.body)
		if code != http.StatusForbidden || body["code"] != "podman.data_root_forbidden" {
			t.Errorf("%s %s: %d %v", c.method, c.path, code, body)
		}
	}
	if len(r.lib.seen()) != 0 {
		t.Fatalf("a refused caller reached libpod: %v", r.lib.seen())
	}
	if !slices.Contains(perms.asked, "u1||"+permDataRootMove) {
		t.Fatalf("data_root.move must be asked globally: %v", perms.asked)
	}
}

func TestDataRootListsPodsWithAHostPathUnderTheRoot(t *testing.T) {
	r := newRig(t, podLib(), nil)
	r.handler.perms = moveGrants()
	store := withSpecs(t, r)
	seedSpec(t, store, "web", "p1", kubeWithHostPath("web", "/srv/data/web/app/data"))
	seedSpec(t, store, "systemd-data", "p4", kubeWithHostPath("systemd-data", "/srv/data/data/app"))
	code, body := r.do(t, http.MethodGet, "/api/podman/data-root?env=e1&root=/srv/data/", "")
	if code != http.StatusOK {
		t.Fatalf("%d %v", code, body)
	}
	got := workloads(t, body)
	// other sits under a sibling prefix; managed is run by systemd, which a kube replay would fight.
	want := []DataRootWorkload{
		{Kind: "pod", Ref: "pod:web", Name: "web", Paths: []string{"/srv/data/web/app/data"}, Movable: true},
		{Kind: "pod", Ref: "pod:systemd-data", Name: "systemd-data", Paths: []string{"/srv/data/data/app"}, Movable: true},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i].Ref != want[i].Ref || !slices.Equal(got[i].Paths, want[i].Paths) || got[i].Movable != want[i].Movable || got[i].Kind != want[i].Kind {
			t.Errorf("row %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestDataRootListOnADockerEnvironmentIsEmpty(t *testing.T) {
	r := newRig(t, &fakeLibpod{docker: true}, nil)
	r.handler.perms = moveGrants()
	code, body := r.do(t, http.MethodGet, "/api/podman/data-root?env=e1&root=/srv/data", "")
	if code != http.StatusOK || len(workloads(t, body)) != 0 {
		t.Fatalf("a move plan on a Docker environment must not fail here: %d %v", code, body)
	}
}

func TestDataRootListOnAnAgentAddsQuadletsAndLeavesTheirPodsToThem(t *testing.T) {
	host := &fakeQuadletHost{files: map[string]string{
		"web.container":   "[Container]\nImage=x\nVolume=/srv/data/web/app:/data\n",
		"odd.container":   "[Container]\nImage=x\nVolume=\"/srv/data/odd\":/data\n",
		"plain.container": plainContainer,
		"data.pod":        "[Pod]\nVolume=/srv/data/data/shared:/shared\n",
		"site.kube":       "[Kube]\nYaml=site.yaml\n",
	}}
	r := newAgentRig(t, &fakeRPC{lib: podLib(), quadlets: host.serve})
	r.handler.perms = moveGrants()
	code, body := r.do(t, http.MethodGet, "/api/podman/data-root?env=e1&root=/srv/data", "")
	if code != http.StatusOK {
		t.Fatalf("%d %v", code, body)
	}
	byRef := map[string]DataRootWorkload{}
	for _, w := range workloads(t, body) {
		byRef[w.Ref] = w
	}
	if _, ok := byRef["pod:systemd-data"]; ok {
		t.Fatalf("the pod data.pod makes belongs to the quadlet: %+v", byRef)
	}
	if w := byRef["quadlet:web.container"]; !w.Movable || w.Kind != "quadlet" || !slices.Equal(w.Paths, []string{"/srv/data/web/app"}) {
		t.Errorf("web.container: %+v", w)
	}
	if w := byRef["quadlet:data.pod"]; !w.Movable || !slices.Equal(w.Paths, []string{"/srv/data/data/shared"}) {
		t.Errorf("data.pod: %+v", w)
	}
	if w, ok := byRef["quadlet:odd.container"]; !ok || w.Movable || w.Reason != reasonMountUnsupported {
		t.Errorf("odd.container: %+v", w)
	}
	for _, ref := range []string{"quadlet:plain.container", "quadlet:site.kube"} {
		if _, ok := byRef[ref]; ok {
			t.Errorf("%s has nothing under the root and must not be listed", ref)
		}
	}
	if _, ok := byRef["pod:web"]; !ok {
		t.Errorf("pods are listed on an agent environment too: %+v", byRef)
	}
}

func TestDataRootRepointReplaysThePodWithRewrittenHostPaths(t *testing.T) {
	lib := podLib()
	r := newRig(t, lib, nil)
	r.handler.perms = moveGrants()
	seedSpec(t, withSpecs(t, r), "web", "p1", generatedKube)
	audits := &recordingAudit{}
	r.handler.audits = audits
	code, body := r.do(t, http.MethodPost, "/api/podman/data-root/repoint?env=e1",
		`{"ref":"pod:web","oldPrefix":"/srv/data","newPrefix":"/mnt/new"}`)
	if code != http.StatusOK {
		t.Fatalf("%d %v", code, body)
	}
	muts := lib.mutations()
	if len(muts) != 1 || muts[0].Path != "/v4.0.0/libpod/play/kube" || muts[0].Query != "replace=true&start=false" {
		t.Fatalf("mutations %+v", muts)
	}
	paths, err := kubeHostPaths(muts[0].Body)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"/mnt/new/web/app/data", "/srv/data2/other"}; !slices.Equal(paths, want) {
		t.Fatalf("replayed paths %v, want %v", paths, want)
	}
	if !slices.Contains(audits.events, "plugin.podman.data_root.repointed|pod:web|warning") {
		t.Fatalf("audit %v", audits.events)
	}
}

func TestDataRootRepointOfAPodStillNeedsHostSelf(t *testing.T) {
	lib := podLib()
	r := newRig(t, lib, nil)
	r.handler.perms = &fakePerms{allow: map[string]bool{permDataRootMove: true}}
	seedSpec(t, withSpecs(t, r), "web", "p1", kubeWithHostPath("web", "/srv/data/web/app/data"))
	code, body := r.do(t, http.MethodPost, "/api/podman/data-root/repoint?env=e1",
		`{"ref":"pod:web","oldPrefix":"/srv/data","newPrefix":"/mnt/new"}`)
	if code != http.StatusForbidden || body["code"] != "podman.host_access_required" {
		t.Fatalf("%d %v", code, body)
	}
	if len(lib.mutations()) != 0 {
		t.Fatalf("a refused repoint replayed the pod: %v", lib.mutations())
	}
}

func TestDataRootRepointWithNothingUnderTheOldPrefixChangesNothing(t *testing.T) {
	lib := podLib()
	r := newRig(t, lib, nil)
	r.handler.perms = moveGrants()
	seedSpec(t, withSpecs(t, r), "other", "p2", kubeWithHostPath("other", "/srv/data2/other"))
	code, body := r.do(t, http.MethodPost, "/api/podman/data-root/repoint?env=e1",
		`{"ref":"pod:other","oldPrefix":"/srv/data","newPrefix":"/mnt/new"}`)
	if code != http.StatusOK || len(lib.mutations()) != 0 {
		t.Fatalf("%d %v, mutations %v", code, body, lib.mutations())
	}
}

func TestDataRootRepointRewritesTheQuadletThroughItsGuard(t *testing.T) {
	r, host, audits := newQuadletRig(t, map[string]string{"web.container": rootedContainer})
	r.handler.perms = moveGrants()
	code, body := r.do(t, http.MethodPost, "/api/podman/data-root/repoint?env=e1",
		`{"ref":"quadlet:web.container","oldPrefix":"/srv/data","newPrefix":"/mnt/new"}`)
	if code != http.StatusOK {
		t.Fatalf("%d %v", code, body)
	}
	got := host.files["web.container"]
	if !strings.Contains(got, "Volume=/mnt/new/web/app/data:/data:ro") || !strings.Contains(got, "Volume=/srv/data2/other:/other") {
		t.Fatalf("unit after repoint:\n%s", got)
	}
	ops := host.seen()
	if !slices.Contains(ops, "write web.container") || ops[len(ops)-1] != "reload" {
		t.Fatalf("ops %v", ops)
	}
	if !host.lastAllowShadow {
		t.Fatal("a holder of host_self.manage writes with allowShadow, as the editor does")
	}
	if !slices.Contains(audits.events, "plugin.podman.data_root.repointed|quadlet:web.container|warning") {
		t.Fatalf("audit %v", audits.events)
	}
}

func TestDataRootRepointOfAQuadletStillNeedsHostSelf(t *testing.T) {
	r, host, _ := newQuadletRig(t, map[string]string{"web.container": rootedContainer})
	r.handler.perms = &fakePerms{allow: map[string]bool{permDataRootMove: true, permQuadletsManage: true}}
	code, body := r.do(t, http.MethodPost, "/api/podman/data-root/repoint?env=e1",
		`{"ref":"quadlet:web.container","oldPrefix":"/srv/data","newPrefix":"/mnt/new"}`)
	if code != http.StatusForbidden || body["code"] != "podman.quadlet_host_access_required" {
		t.Fatalf("%d %v", code, body)
	}
	if host.files["web.container"] != rootedContainer || slices.Contains(host.seen(), "write web.container") {
		t.Fatalf("a refused repoint wrote the unit: %v", host.seen())
	}
}

func TestDataRootRepointRefusesAQuadletItCannotRewrite(t *testing.T) {
	odd := "[Container]\nImage=x\nVolume=\"/srv/data/odd\":/data\n"
	r, host, _ := newQuadletRig(t, map[string]string{"odd.container": odd})
	r.handler.perms = moveGrants()
	code, body := r.do(t, http.MethodPost, "/api/podman/data-root/repoint?env=e1",
		`{"ref":"quadlet:odd.container","oldPrefix":"/srv/data","newPrefix":"/mnt/new"}`)
	if code != http.StatusConflict || body["code"] != "podman.data_root_unsupported" || host.files["odd.container"] != odd {
		t.Fatalf("%d %v", code, body)
	}
}

func TestDataRootQuadletStepsNeedTheQuadletKey(t *testing.T) {
	r, host, _ := newQuadletRig(t, map[string]string{"web.container": rootedContainer})
	r.handler.perms = &fakePerms{allow: map[string]bool{permDataRootMove: true, permHostSelf: true}}
	for _, path := range []string{"/api/podman/data-root/stop?env=e1", "/api/podman/data-root/start?env=e1"} {
		code, body := r.do(t, http.MethodPost, path, `{"ref":"quadlet:web.container"}`)
		if code != http.StatusForbidden || body["code"] != "podman.data_root_forbidden" {
			t.Errorf("%s: %d %v", path, code, body)
		}
	}
	if len(host.seen()) != 0 {
		t.Fatalf("ops %v", host.seen())
	}
}

func TestDataRootStopWaitsForTheQuadletServiceToStop(t *testing.T) {
	r, host, _ := newQuadletRig(t, map[string]string{"web.container": rootedContainer})
	host.states, host.stopLag = map[string]string{}, 2
	r.handler.perms = moveGrants()
	defer withQuadletStopPolling(time.Millisecond, time.Second)()
	code, body := r.do(t, http.MethodPost, "/api/podman/data-root/stop?env=e1", `{"ref":"quadlet:web.container"}`)
	if code != http.StatusOK {
		t.Fatalf("%d %v", code, body)
	}
	ops := host.seen()
	if ops[0] != "stop web.container" || len(ops) < 4 {
		t.Fatalf("stop must poll until the service is inactive: %v", ops)
	}
}

func TestDataRootStopGivesUpOnAServiceThatNeverStops(t *testing.T) {
	r, host, _ := newQuadletRig(t, map[string]string{"web.container": rootedContainer})
	host.states, host.stopLag = map[string]string{}, 1<<30
	r.handler.perms = moveGrants()
	defer withQuadletStopPolling(time.Millisecond, 20*time.Millisecond)()
	code, body := r.do(t, http.MethodPost, "/api/podman/data-root/stop?env=e1", `{"ref":"quadlet:web.container"}`)
	if code != http.StatusGatewayTimeout || body["code"] != "podman.data_root_stop_timeout" {
		t.Fatalf("%d %v", code, body)
	}
}

func TestDataRootStopAndStartAPod(t *testing.T) {
	lib := podLib()
	r := newRig(t, lib, nil)
	r.handler.perms = moveGrants()
	for _, action := range []string{"stop", "start"} {
		code, body := r.do(t, http.MethodPost, "/api/podman/data-root/"+action+"?env=e1", `{"ref":"pod:web"}`)
		if code != http.StatusOK {
			t.Fatalf("%s: %d %v", action, code, body)
		}
	}
	muts := lib.mutations()
	if len(muts) != 2 || muts[0].Path != "/v4.0.0/libpod/pods/web/stop" || muts[1].Path != "/v4.0.0/libpod/pods/web/start" {
		t.Fatalf("mutations %+v", muts)
	}
}

func TestDataRootHealth(t *testing.T) {
	lib := podLib()
	r := newRig(t, lib, nil)
	r.handler.perms = moveGrants()
	for ref, want := range map[string]bool{"pod:up": true, "pod:sick": false} {
		code, body := r.do(t, http.MethodGet, "/api/podman/data-root/health?env=e1&ref="+ref, "")
		if code != http.StatusOK || body["data"].(map[string]any)["healthy"] != want {
			t.Errorf("%s: %d %v", ref, code, body)
		}
	}
	q, host, _ := newQuadletRig(t, map[string]string{"web.container": rootedContainer, "down.container": rootedContainer})
	host.states = map[string]string{"web.container": "active", "down.container": "failed"}
	q.handler.perms = moveGrants()
	for ref, want := range map[string]bool{"quadlet:web.container": true, "quadlet:down.container": false} {
		code, body := q.do(t, http.MethodGet, "/api/podman/data-root/health?env=e1&ref="+ref, "")
		if code != http.StatusOK || body["data"].(map[string]any)["healthy"] != want {
			t.Errorf("%s: %d %v", ref, code, body)
		}
	}
}

func TestDataRootRefusesBadInputBeforeAnyCall(t *testing.T) {
	lib := podLib()
	r := newRig(t, lib, nil)
	r.handler.perms = moveGrants()
	for _, c := range []struct{ path, body, code string }{
		{"/api/podman/data-root/stop?env=e1", `{"ref":"vm:web"}`, "podman.data_root_ref_invalid"},
		{"/api/podman/data-root/stop?env=e1", `{"ref":"pod:../x"}`, "podman.data_root_ref_invalid"},
		{"/api/podman/data-root/repoint?env=e1", `{"ref":"pod:web","oldPrefix":"/","newPrefix":"/mnt"}`, "podman.data_root_prefix_invalid"},
		{"/api/podman/data-root/repoint?env=e1", `{"ref":"pod:web","oldPrefix":"srv","newPrefix":"/mnt"}`, "podman.data_root_prefix_invalid"},
		{"/api/podman/data-root/repoint?env=e1", `{"ref":"pod:web","oldPrefix":"/srv/data","newPrefix":"/srv/data/"}`, "podman.data_root_prefix_invalid"},
		{"/api/podman/data-root/repoint?env=e1", `not json`, "podman.invalid_body"},
	} {
		code, body := r.do(t, http.MethodPost, c.path, c.body)
		if code != http.StatusBadRequest || body["code"] != c.code {
			t.Errorf("%s %s: %d %v", c.path, c.body, code, body)
		}
	}
	code, body := r.do(t, http.MethodGet, "/api/podman/data-root?env=e1&root=relative", "")
	if code != http.StatusBadRequest || body["code"] != "podman.data_root_prefix_invalid" {
		t.Errorf("list with a relative root: %d %v", code, body)
	}
	if len(lib.seen()) != 0 {
		t.Fatalf("bad input reached libpod: %v", lib.seen())
	}
}

func TestDataRootListFallsBackToTheRootTheHostAnnounced(t *testing.T) {
	r := newRig(t, podLib(), nil)
	r.handler.perms = moveGrants()
	code, body := r.do(t, http.MethodGet, "/api/podman/data-root?env=e1", "")
	if code != http.StatusBadRequest || body["code"] != "podman.data_root_prefix_invalid" {
		t.Fatalf("no root and none announced: %d %v", code, body)
	}
	p := &PodmanPlugin{manifest: manifest, handler: r.handler}
	var handler func([]byte)
	err := p.SubscribeHooks(func(event string, h func([]byte)) error {
		if event != eventDataRootChanged {
			t.Fatalf("subscribed to %q", event)
		}
		handler = h
		return nil
	})
	if err != nil || handler == nil {
		t.Fatalf("subscribe: %v", err)
	}
	handler([]byte(`{"environmentId":"e1","dataRoot":"/srv/data","previousRoot":"","moveId":"","reason":"set","delegated":[]}`))
	handler([]byte(`not json`))
	code, body = r.do(t, http.MethodGet, "/api/podman/data-root?env=e1", "")
	if code != http.StatusOK || len(workloads(t, body)) != 2 {
		t.Fatalf("announced root: %d %v", code, body)
	}
	handler([]byte(`{"environmentId":"e1","dataRoot":"","previousRoot":"/srv/data","reason":"cleared","delegated":[]}`))
	if code, _ := r.do(t, http.MethodGet, "/api/podman/data-root?env=e1", ""); code != http.StatusBadRequest {
		t.Fatalf("a cleared root must be forgotten: %d", code)
	}
}

// withQuadletStopPolling shortens the stop wait for one test and returns its restore.
func withQuadletStopPolling(poll, wait time.Duration) func() {
	oldPoll, oldWait := quadletStopPoll, quadletStopWait
	quadletStopPoll, quadletStopWait = poll, wait
	return func() { quadletStopPoll, quadletStopWait = oldPoll, oldWait }
}
