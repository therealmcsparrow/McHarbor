// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"strings"
	"testing"
)

// shipperManifest is the shape the log store generates: what the applier exists to accept.
const shipperManifest = `apiVersion: v1
kind: Namespace
metadata: {name: mcharbor-loki, labels: {app.kubernetes.io/managed-by: mcharbor}}
---
apiVersion: v1
kind: ServiceAccount
metadata: {name: mcharbor-alloy, namespace: mcharbor-loki, labels: {app.kubernetes.io/managed-by: mcharbor}}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata: {name: mcharbor-alloy, labels: {app.kubernetes.io/managed-by: mcharbor}}
rules:
  - {apiGroups: [""], resources: [pods, nodes, namespaces], verbs: [get, list, watch]}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata: {name: mcharbor-alloy, labels: {app.kubernetes.io/managed-by: mcharbor}}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: ClusterRole, name: mcharbor-alloy}
subjects:
  - {kind: ServiceAccount, name: mcharbor-alloy, namespace: mcharbor-loki}
---
apiVersion: v1
kind: Secret
metadata: {name: mcharbor-alloy-config, namespace: mcharbor-loki, labels: {app.kubernetes.io/managed-by: mcharbor}}
stringData: {config.alloy: "x"}
---
apiVersion: apps/v1
kind: DaemonSet
metadata: {name: mcharbor-alloy, namespace: mcharbor-loki, labels: {app.kubernetes.io/managed-by: mcharbor}}
spec:
  template:
    spec:
      containers:
        - name: alloy
          image: grafana/alloy:v1.17.0@sha256:41c41849989b7e054ccbadc17938ee1e5592fe26bfbc56ef3ffc109c0b0b2739
          securityContext: {allowPrivilegeEscalation: false, capabilities: {drop: [ALL]}}
          volumeMounts: [{name: varlog, mountPath: /var/log, readOnly: true}]
      volumes: [{name: varlog, hostPath: {path: /var/log}}]
`

func TestManifestApplierAcceptsTheShipper(t *testing.T) {
	objs, err := parseManifest(shipperManifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkManifest(objs); err != nil {
		t.Fatalf("the shipper manifest must be accepted: %v", err)
	}
	if got := objs[5].path(); got != "/apis/apps/v1/namespaces/mcharbor-loki/daemonsets/mcharbor-alloy" {
		t.Errorf("DaemonSet path = %s", got)
	}
	if got := objs[0].path(); got != "/api/v1/namespaces/mcharbor-loki" {
		t.Errorf("Namespace path = %s", got)
	}
}

// TestManifestApplierRefusesEscalation: each mutation of the accepted manifest is something
// kubernetes.apply must never let through.
func TestManifestApplierRefusesEscalation(t *testing.T) {
	cases := map[string][2]string{
		"another kind":             {"kind: DaemonSet\nmetadata: {name: mcharbor-alloy,", "kind: Deployment\nmetadata: {name: mcharbor-alloy,"},
		"unlabelled object":        {"kind: Secret\nmetadata: {name: mcharbor-alloy-config, namespace: mcharbor-loki, labels: {app.kubernetes.io/managed-by: mcharbor}}", "kind: Secret\nmetadata: {name: mcharbor-alloy-config, namespace: mcharbor-loki}"},
		"write verb":               {"verbs: [get, list, watch]", "verbs: [get, list, create]"},
		"secrets cluster-wide":     {"resources: [pods, nodes, namespaces]", "resources: [pods, secrets]"},
		"another API group":        {`apiGroups: [""]`, `apiGroups: ["*"]`},
		"bind a foreign role":      {"kind: ClusterRole, name: mcharbor-alloy}", "kind: ClusterRole, name: cluster-admin}"},
		"bind a foreign account":   {"subjects:\n  - {kind: ServiceAccount, name: mcharbor-alloy, namespace: mcharbor-loki}", "subjects:\n  - {kind: ServiceAccount, name: default, namespace: kube-system}"},
		"object in kube-system":    {"name: mcharbor-alloy-config, namespace: mcharbor-loki", "name: mcharbor-alloy-config, namespace: kube-system"},
		"privileged container":     {"{allowPrivilegeEscalation: false,", "{allowPrivilegeEscalation: false, privileged: true,"},
		"escalation left default":  {"{allowPrivilegeEscalation: false, capabilities", "{capabilities"},
		"writable host path":       {"mountPath: /var/log, readOnly: true}", "mountPath: /var/log}"},
		"unpinned image":           {"grafana/alloy:v1.17.0@sha256:41c41849989b7e054ccbadc17938ee1e5592fe26bfbc56ef3ffc109c0b0b2739", "grafana/alloy:latest"},
		"host network":             {"    spec:\n      containers:", "    spec:\n      hostNetwork: true\n      containers:"},
		"added capability":         {"drop: [ALL]", "drop: [ALL], add: [SYS_ADMIN]"},
		"capabilities not dropped": {"drop: [ALL]", "drop: [NET_RAW]"},
		"no capabilities at all":   {", capabilities: {drop: [ALL]}}", "}"},
		"another image":            {"image: grafana/alloy:v1.17.0@", "image: evil/alloy:v1.17.0@"},
		"alloy by tag only":        {"image: grafana/alloy:v1.17.0@sha256:41c41849989b7e054ccbadc17938ee1e5592fe26bfbc56ef3ffc109c0b0b2739", "image: grafana/alloy:v1.17.0"},
		"another alloy digest":     {"@sha256:41c41849989b7e054ccbadc17938ee1e5592fe26bfbc56ef3ffc109c0b0b2739", "@sha256:0000000000000000000000000000000000000000000000000000000000000000"},
		"apparmor annotation":      {"  template:\n    spec:", "  template:\n    metadata: {annotations: {container.apparmor.security.beta.kubernetes.io/alloy: unconfined}}\n    spec:"},
		"seccomp annotation":       {"  template:\n    spec:", "  template:\n    metadata: {annotations: {seccomp.security.alpha.kubernetes.io/pod: unconfined}}\n    spec:"},
		"template metadata extra":  {"  template:\n    spec:", "  template:\n    metadata: {namespace: kube-system}\n    spec:"},
		"aggregate-to label":       {"metadata: {name: mcharbor-alloy, labels: {app.kubernetes.io/managed-by: mcharbor}}\nrules", "metadata: {name: mcharbor-alloy, labels: {app.kubernetes.io/managed-by: mcharbor, rbac.authorization.k8s.io/aggregate-to-admin: 'true'}}\nrules"},
		"aggregation rule":         {"metadata: {name: mcharbor-alloy, labels: {app.kubernetes.io/managed-by: mcharbor}}\nrules", "metadata: {name: mcharbor-alloy, labels: {app.kubernetes.io/managed-by: mcharbor}}\naggregationRule: {clusterRoleSelectors: []}\nrules"},
		"cluster-scoped namespace": {"metadata: {name: mcharbor-alloy, labels: {app.kubernetes.io/managed-by: mcharbor}}\nrules", "metadata: {name: mcharbor-alloy, namespace: mcharbor-x, labels: {app.kubernetes.io/managed-by: mcharbor}}\nrules"},
		"host root path":           {"hostPath: {path: /var/log}", "hostPath: {path: /}"},
		"kubelet path":             {"hostPath: {path: /var/log}", "hostPath: {path: /var/lib/kubelet}"},
		"log path prefix trick":    {"hostPath: {path: /var/log}", "hostPath: {path: /var/log/../../etc}"},
		"nodeName pin":             {"    spec:\n      containers:", "    spec:\n      nodeName: node-1\n      containers:"},
		"pod sysctls":              {"    spec:\n      containers:", "    spec:\n      securityContext: {sysctls: [{name: kernel.x, value: '1'}]}\n      containers:"},
		"pod seccomp unconfined":   {"    spec:\n      containers:", "    spec:\n      securityContext: {seccompProfile: {type: Unconfined}}\n      containers:"},
		"apparmor unconfined":      {"{allowPrivilegeEscalation: false,", "{allowPrivilegeEscalation: false, appArmorProfile: {type: Unconfined},"},
		"nfs volume":               {"volumes: [{name: varlog, hostPath: {path: /var/log}}]", "volumes: [{name: varlog, hostPath: {path: /var/log}}, {name: n, nfs: {server: x, path: /}}]"},
		"projected configMap":      {"volumes: [{name: varlog, hostPath: {path: /var/log}}]", "volumes: [{name: varlog, hostPath: {path: /var/log}}, {name: p, projected: {sources: [{configMap: {name: x}}]}}]"},
		"host port":                {"drop: [ALL]}}\n", "drop: [ALL]}}\n          ports: [{containerPort: 1, hostPort: 1}]\n"},
		"foreign service account":  {"    spec:\n      containers:", "    spec:\n      serviceAccountName: default\n      containers:"},
		"name outside mcharbor":    {"kind: Secret\nmetadata: {name: mcharbor-alloy-config,", "kind: Secret\nmetadata: {name: alloy-config,"},
		"namespace outside":        {"kind: Namespace\nmetadata: {name: mcharbor-loki,", "kind: Namespace\nmetadata: {name: logging,"},
		"run as group privileged":  {"{allowPrivilegeEscalation: false,", "{allowPrivilegeEscalation: false, seLinuxOptions: {type: spc_t},"},
		"hostPath extra field":     {"hostPath: {path: /var/log}", "hostPath: {path: /var/log, other: x}"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(shipperManifest, c[0]) {
				t.Fatalf("fixture lacks %q", c[0])
			}
			objs, err := parseManifest(strings.Replace(shipperManifest, c[0], c[1], 1))
			if err == nil {
				err = checkManifest(objs)
			}
			if !errors.Is(err, errManifestRefused) {
				t.Fatalf("want refused, got %v", err)
			}
		})
	}
}

func TestManifestApplierBoundsSize(t *testing.T) {
	if _, err := parseManifest(strings.Repeat("a", maxManifestBytes+1)); !errors.Is(err, errManifestRefused) {
		t.Fatal("an oversized manifest must be refused")
	}
	many := strings.Repeat("apiVersion: v1\nkind: Namespace\nmetadata: {name: x}\n---\n", maxManifestObjects+1)
	if _, err := parseManifest(many); !errors.Is(err, errManifestRefused) {
		t.Fatal("more objects than the cap must be refused")
	}
	if _, err := parseManifest("   \n---\n"); !errors.Is(err, errManifestRefused) {
		t.Fatal("an empty manifest must be refused")
	}
}
