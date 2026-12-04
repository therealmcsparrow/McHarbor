// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// fakePerms grants the keys in allow, for every environment, and records each question.
type fakePerms struct {
	allow map[string]bool
	err   error
	asked []string
}

func (f *fakePerms) HasPermission(userID, envID, perm string) (bool, error) {
	f.asked = append(f.asked, userID+"|"+envID+"|"+perm)
	if f.err != nil {
		return false, f.err
	}
	return f.allow[perm], nil
}

func TestKubeHostAccessNamesEveryHostReachingField(t *testing.T) {
	cases := []struct {
		name, yaml, want string
	}{
		{"privileged", "kind: Pod\nspec:\n  containers:\n  - name: a\n    securityContext:\n      privileged: true\n", "spec.containers[0].securityContext.privileged"},
		{"privileged yaml 1.1 yes", "kind: Pod\nspec:\n  containers:\n  - name: a\n    securityContext:\n      privileged: yes\n", "spec.containers[0].securityContext.privileged"},
		{"privileged other case", "kind: Pod\nspec:\n  containers:\n  - name: a\n    securityContext:\n      Privileged: true\n", "spec.containers[0].securityContext.Privileged"},
		{"hostPath", "kind: Pod\nspec:\n  volumes:\n  - name: root\n    hostPath:\n      path: /\n", "spec.volumes[0].hostPath"},
		{"hostPID", "kind: Pod\nspec:\n  hostPID: true\n", "spec.hostPID"},
		{"hostNetwork", "kind: Pod\nspec:\n  hostNetwork: true\n", "spec.hostNetwork"},
		{"hostIPC", "kind: Pod\nspec:\n  hostIPC: true\n", "spec.hostIPC"},
		{"capabilities.add", "kind: Pod\nspec:\n  containers:\n  - name: a\n    securityContext:\n      capabilities:\n        add: [NET_ADMIN]\n", "spec.containers[0].securityContext.capabilities.add"},
		{"allowPrivilegeEscalation", "kind: Pod\nspec:\n  containers:\n  - name: a\n    securityContext:\n      allowPrivilegeEscalation: true\n", "spec.containers[0].securityContext.allowPrivilegeEscalation"},
		{"volumeDevices", "kind: Pod\nspec:\n  containers:\n  - name: a\n    volumeDevices:\n    - name: d\n      devicePath: /dev/xvda\n", "spec.containers[0].volumeDevices"},
		{"device limit", "kind: Pod\nspec:\n  containers:\n  - name: a\n    resources:\n      limits:\n        podman.io/device=/dev/kvm: 1\n", "spec.containers[0].resources.limits.podman.io/device=/dev/kvm"},
		{"seccomp unconfined", "kind: Pod\nspec:\n  securityContext:\n    seccompProfile:\n      type: Unconfined\n", "spec.securityContext.seccompProfile.type"},
		{"apparmor unconfined", "kind: Pod\nspec:\n  containers:\n  - name: a\n    securityContext:\n      appArmorProfile:\n        type: Unconfined\n", "spec.containers[0].securityContext.appArmorProfile.type"},
		{"selinux type", "kind: Pod\nspec:\n  securityContext:\n    seLinuxOptions:\n      type: spc_t\n", "spec.securityContext.seLinuxOptions.type"},
		{"procMount", "kind: Pod\nspec:\n  containers:\n  - name: a\n    securityContext:\n      procMount: Unmasked\n", "spec.containers[0].securityContext.procMount"},
		{"seccomp annotation", "kind: Pod\nmetadata:\n  annotations:\n    seccomp.security.alpha.kubernetes.io/pod: unconfined\nspec: {}\n", "metadata.annotations.seccomp.security.alpha.kubernetes.io/pod"},
		{"volumes-from annotation", "kind: Pod\nmetadata:\n  annotations:\n    io.podman.annotations.volumes-from/a: other\nspec: {}\n", "metadata.annotations.io.podman.annotations.volumes-from/a"},
		{"pvc device", "kind: PersistentVolumeClaim\nmetadata:\n  name: v\n  annotations:\n    volume.podman.io/device: /etc\n", "metadata.annotations.volume.podman.io/device"},
		{"deployment template", "kind: Deployment\nspec:\n  template:\n    spec:\n      hostNetwork: true\n", "spec.template.spec.hostNetwork"},
		{"second document", "kind: ConfigMap\ndata:\n  a: b\n---\nkind: Pod\nspec:\n  hostPID: true\n", "document 2: spec.hostPID"},
		{"alias", "x: &p\n  privileged: true\nkind: Pod\nspec:\n  containers:\n  - name: a\n    securityContext: *p\n", "spec.containers[0].securityContext.privileged"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := kubeHostAccess(c.yaml)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if !slices.Contains(got, c.want) {
				t.Fatalf("want %q among %v", c.want, got)
			}
		})
	}
}

func TestKubeHostAccessLeavesAnOrdinaryPodAlone(t *testing.T) {
	y := "apiVersion: v1\nkind: Pod\nmetadata:\n  name: web\n  annotations:\n    note: privileged\nspec:\n  hostname: web\n  containers:\n" +
		"  - name: app\n    image: nginx\n    securityContext:\n      privileged: false\n      allowPrivilegeEscalation: false\n" +
		"      capabilities:\n        drop: [ALL]\n      seccompProfile:\n        type: RuntimeDefault\n    ports:\n    - containerPort: 80\n      hostPort: 8080\n" +
		"  volumes:\n  - name: data\n    persistentVolumeClaim:\n      claimName: data\n---\nkind: ConfigMap\ndata:\n  hostPath: /\n  privileged: \"true\"\n"
	got, err := kubeHostAccess(y)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("an ordinary pod was flagged: %v", got)
	}
}

func TestKubeHostAccessRefusesUnparsableYAML(t *testing.T) {
	if _, err := kubeHostAccess("kind: Pod\nspec: [unclosed\n"); !errors.Is(err, ErrKubeUnparsable) {
		t.Fatalf("want ErrKubeUnparsable, got %v", err)
	}
}

const privilegedPod = "kind: Pod\nmetadata:\n  name: root\nspec:\n  hostPID: true\n  containers:\n  - name: a\n    image: alpine\n    securityContext:\n      privileged: true\n"

func playBody(t *testing.T, y string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"yaml": y})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// A host-reaching play is refused before any libpod call unless the caller holds the
// global host_self.manage, the key the host's own container create asks for.
func TestKubePlayRefusesHostAccessWithoutHostSelf(t *testing.T) {
	lib := &fakeLibpod{}
	r := newRig(t, lib, nil)
	perms := &fakePerms{allow: map[string]bool{"podman.kube.manage": true}}
	r.handler.perms = perms
	code, body := r.do(t, http.MethodPost, "/api/podman/kube/play?env=e1", playBody(t, privilegedPod))
	if code != http.StatusForbidden || body["code"] != "podman.host_access_required" {
		t.Fatalf("want 403 podman.host_access_required, got %d %v", code, body)
	}
	if n := len(lib.seen()); n != 0 {
		t.Fatalf("%d libpod requests for a refused play", n)
	}
	data, _ := body["data"].(map[string]any)
	if data["permission"] != "host_self.manage" {
		t.Fatalf("refusal must name the permission: %v", body)
	}
	reasons, _ := data["reasons"].([]any)
	if !slices.Contains(reasons, any("spec.containers[0].securityContext.privileged")) || !slices.Contains(reasons, any("spec.hostPID")) {
		t.Fatalf("refusal must name the fields: %v", reasons)
	}
	if msg, _ := body["error"].(string); !strings.Contains(msg, "spec.hostPID") {
		t.Fatalf("message must name the field: %q", msg)
	}
	if !slices.Contains(perms.asked, "u1||host_self.manage") {
		t.Fatalf("host_self.manage must be asked globally, asked %v", perms.asked)
	}
}

func TestKubePlayRefusesHostAccessWithNoRBACHandle(t *testing.T) {
	lib := &fakeLibpod{}
	r := newRig(t, lib, nil)
	code, body := r.do(t, http.MethodPost, "/api/podman/kube/play?env=e1", playBody(t, privilegedPod))
	if code != http.StatusForbidden || body["code"] != "podman.host_access_required" {
		t.Fatalf("want 403 without an RBAC handle, got %d %v", code, body)
	}
	if n := len(lib.seen()); n != 0 {
		t.Fatalf("%d libpod requests for a refused play", n)
	}
}

func TestKubePlayAllowsHostAccessWithHostSelf(t *testing.T) {
	lib := &fakeLibpod{}
	r := newRig(t, lib, nil)
	r.handler.perms = &fakePerms{allow: map[string]bool{"host_self.manage": true}}
	code, body := r.do(t, http.MethodPost, "/api/podman/kube/play?env=e1", playBody(t, privilegedPod))
	if code != http.StatusOK {
		t.Fatalf("holder of host_self.manage: %d %v", code, body)
	}
	if m := lib.mutations(); len(m) != 1 || m[0].Body != privilegedPod {
		t.Fatalf("upstream: %+v", m)
	}
}

func TestKubePlayRefusesUnparsableYAML(t *testing.T) {
	lib := &fakeLibpod{}
	r := newRig(t, lib, nil)
	code, body := r.do(t, http.MethodPost, "/api/podman/kube/play?env=e1", playBody(t, "kind: Pod\nspec: [unclosed\n"))
	if code != http.StatusBadRequest || body["code"] != "podman.yaml_unparsable" {
		t.Fatalf("want 400 podman.yaml_unparsable, got %d %v", code, body)
	}
	if n := len(lib.seen()); n != 0 {
		t.Fatalf("%d libpod requests for unparsable YAML", n)
	}
}

const generatedWithSecrets = "# Created with podman-5.2.0\napiVersion: v1\nkind: Pod\nmetadata:\n  name: web\nspec:\n  containers:\n" +
	"  - name: app\n    image: nginx\n    env:\n    - name: DB_PASSWORD\n      value: hunter2\n    - name: FROM_SECRET\n      valueFrom:\n        secretKeyRef:\n          name: s\n          key: k\n" +
	"---\napiVersion: v1\nkind: Secret\nmetadata:\n  name: s\ndata:\n  k: c2VjcmV0\nstringData:\n  token: plain-token\n" +
	"---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: c\ndata:\n  api_key: cfg-value\n"

func TestKubeGenerateRedactsValuesWithoutContainersManage(t *testing.T) {
	lib := &fakeLibpod{kubeYAML: generatedWithSecrets}
	r := newRig(t, lib, nil)
	perms := &fakePerms{allow: map[string]bool{"podman.pods.view": true}}
	r.handler.perms = perms
	code, body := r.do(t, http.MethodGet, "/api/podman/kube/generate/web?env=e1", "")
	if code != http.StatusOK {
		t.Fatalf("generate: %d %v", code, body)
	}
	y := body["data"].(map[string]any)["yaml"].(string)
	for _, secret := range []string{"hunter2", "c2VjcmV0", "plain-token", "cfg-value"} {
		if strings.Contains(y, secret) {
			t.Errorf("value %q reached a caller without containers.manage:\n%s", secret, y)
		}
	}
	for _, kept := range []string{"DB_PASSWORD", "secretKeyRef", "api_key", redactedMarker, "kind: Secret"} {
		if !strings.Contains(y, kept) {
			t.Errorf("redaction lost %q:\n%s", kept, y)
		}
	}
	if !slices.Contains(perms.asked, "u1|e1|containers.manage") {
		t.Fatalf("containers.manage must be asked on the environment, asked %v", perms.asked)
	}
	if body["data"].(map[string]any)["redacted"] != true {
		t.Fatalf("the response must say it was redacted: %v", body["data"])
	}
}

func TestKubeGenerateKeepsValuesForContainersManage(t *testing.T) {
	lib := &fakeLibpod{kubeYAML: generatedWithSecrets}
	r := newRig(t, lib, nil)
	r.handler.perms = &fakePerms{allow: map[string]bool{"containers.manage": true}}
	code, body := r.do(t, http.MethodGet, "/api/podman/kube/generate/web?env=e1", "")
	if code != http.StatusOK {
		t.Fatalf("generate: %d %v", code, body)
	}
	if y := body["data"].(map[string]any)["yaml"].(string); y != generatedWithSecrets {
		t.Fatalf("a holder of containers.manage gets Podman's YAML verbatim, got:\n%s", y)
	}
}

func TestKubeGenerateRedactsWhenTheCheckFails(t *testing.T) {
	lib := &fakeLibpod{kubeYAML: generatedWithSecrets}
	r := newRig(t, lib, nil)
	r.handler.perms = &fakePerms{err: errors.New("rbac down")}
	_, body := r.do(t, http.MethodGet, "/api/podman/kube/generate/web?env=e1", "")
	if y, _ := body["data"].(map[string]any)["yaml"].(string); strings.Contains(y, "hunter2") {
		t.Fatalf("a failed permission check revealed a value:\n%s", y)
	}
}

// The two host keys the plugin asks about must be declared, or the role editor and the
// plugin review never learn the plugin relies on them.
func TestManifestConsumesTheHostKeysItChecks(t *testing.T) {
	raw, err := os.ReadFile("../plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Consumes []string `yaml:"consumes_permissions"`
	}
	if err := yaml.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{permHostSelf, permRevealEnv} {
		if !slices.Contains(m.Consumes, key) {
			t.Errorf("consumes_permissions lacks %s: %v", key, m.Consumes)
		}
	}
}
