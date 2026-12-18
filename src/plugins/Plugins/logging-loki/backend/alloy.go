// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// socketProxyHost is the socket proxy's address on the shipper's internal network. Alloy
// reaches Docker only through it (Alloy docs: discovery.docker and loki.source.docker take a
// tcp:// host).
const socketProxyHost = "tcp://mcharbor-loki-socket-proxy:2375"

// shipperTarget is where and as whom one environment's shipper pushes. In both modes that is
// McHarbor's own gateway, over TLS with its pinned certificate, with the environment's push
// token: the gateway sets the tenant from the token, and a connected Loki's credential stays in
// the gateway. A push token can only push, so nothing a shipper holds can read logs.
type shipperTarget struct {
	EnvironmentID string
	EnvName       string
	PushURL       string
	PushToken     string
	CAPEM         string
}

// pushURL is the gateway URL with Loki's push path; the gateway is always https.
func pushURL(storeURL string) (string, error) {
	u, err := url.Parse(strings.TrimRight(storeURL, "/"))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%w: store URL", ErrInvalidInput)
	}
	return u.String() + "/loki/api/v1/push", nil
}

// alloyString quotes a value for Alloy's configuration syntax, whose strings take Go escapes.
func alloyString(s string) string { return strconv.Quote(s) }

// alloyWrite renders the loki.write component both shippers share.
func alloyWrite(t shipperTarget) (string, error) {
	if !validEnvID(t.EnvironmentID) || t.PushURL == "" || !reToken.MatchString(t.PushToken) || t.CAPEM == "" {
		return "", fmt.Errorf("%w: shipper target", ErrInvalidInput)
	}
	var b strings.Builder
	b.WriteString("loki.write \"store\" {\n  endpoint {\n")
	b.WriteString("    url = " + alloyString(t.PushURL) + "\n")
	b.WriteString("    authorization {\n      type = \"Bearer\"\n      credentials = " + alloyString(t.PushToken) + "\n    }\n")
	b.WriteString("    tls_config {\n      ca_pem = " + alloyString(t.CAPEM) + "\n    }\n")
	b.WriteString("  }\n}\n")
	return b.String(), nil
}

// renderDockerAlloy is the Docker shipper: discover containers through the read-only socket
// proxy, label each stream with its container, Compose stack and service, and stamp every line
// with the environment label the queries match on.
func renderDockerAlloy(t shipperTarget) (string, error) {
	write, err := alloyWrite(t)
	if err != nil {
		return "", err
	}
	host := alloyString(socketProxyHost)
	return `discovery.docker "containers" {
  host = ` + host + `
  refresh_interval = "30s"
}

discovery.relabel "containers" {
  targets = []
  rule {
    source_labels = ["__meta_docker_container_name"]
    regex = "/(.*)"
    target_label = "container"
  }
  rule {
    source_labels = ["__meta_docker_container_label_com_docker_compose_project"]
    target_label = "stack"
  }
  rule {
    source_labels = ["__meta_docker_container_label_com_docker_compose_service"]
    target_label = "service"
  }
}

loki.source.docker "containers" {
  host = ` + host + `
  targets = discovery.docker.containers.targets
  relabel_rules = discovery.relabel.containers.rules
  labels = {` + envLabel + ` = ` + alloyString(t.EnvironmentID) + `}
  forward_to = [loki.write.store.receiver]
}

` + write, nil
}

// renderKubernetesAlloy is the pod-log shipper's configuration: each DaemonSet pod tails the
// files of the pods on its own node, the classic Alloy pattern for /var/log/pods.
func renderKubernetesAlloy(t shipperTarget) (string, error) {
	write, err := alloyWrite(t)
	if err != nil {
		return "", err
	}
	return `discovery.kubernetes "pods" {
  role = "pod"
}

discovery.relabel "pods" {
  targets = discovery.kubernetes.pods.targets
  rule {
    source_labels = ["__meta_kubernetes_pod_node_name"]
    regex = sys.env("NODE_NAME")
    action = "keep"
  }
  rule {
    source_labels = ["__meta_kubernetes_namespace"]
    target_label = "namespace"
  }
  rule {
    source_labels = ["__meta_kubernetes_pod_name"]
    target_label = "pod"
  }
  rule {
    source_labels = ["__meta_kubernetes_pod_container_name"]
    target_label = "container"
  }
  rule {
    source_labels = ["__meta_kubernetes_pod_uid", "__meta_kubernetes_pod_container_name"]
    separator = "/"
    target_label = "__path__"
    replacement = "/var/log/pods/*$1/*.log"
  }
}

local.file_match "pods" {
  path_targets = discovery.relabel.pods.output
}

loki.source.file "pods" {
  targets = local.file_match.pods.targets
  forward_to = [loki.process.pods.receiver]
}

loki.process "pods" {
  stage.cri {}
  stage.static_labels {
    values = {
      cluster = ` + alloyString(t.EnvName) + `,
      ` + envLabel + ` = ` + alloyString(t.EnvironmentID) + `,
    }
  }
  forward_to = [loki.write.store.receiver]
}

` + write, nil
}

// k8s object names the manifest uses; all carry managedLabels so the applier can tell them
// from objects it must not touch.
const (
	k8sNamespace = "mcharbor-loki"
	k8sName      = "mcharbor-alloy"
)

func managedLabels() map[string]string {
	return map[string]string{"app.kubernetes.io/managed-by": "mcharbor", "app.kubernetes.io/name": k8sName}
}

// renderKubernetesManifest is the pod-log shipper for one cluster: a namespace, a service
// account allowed to read pods, nodes and namespaces, the Alloy configuration (with the push
// token) as a Secret, and a DaemonSet that mounts /var/log read-only. Built from maps and
// marshalled, so no value is spliced into YAML text.
func renderKubernetesManifest(t shipperTarget, alloyImage string) (string, error) {
	cfg, err := renderKubernetesAlloy(t)
	if err != nil {
		return "", err
	}
	meta := func(name string, namespaced bool) map[string]any {
		m := map[string]any{"name": name, "labels": managedLabels()}
		if namespaced {
			m["namespace"] = k8sNamespace
		}
		return m
	}
	docs := []map[string]any{
		{"apiVersion": "v1", "kind": "Namespace", "metadata": meta(k8sNamespace, false)},
		{"apiVersion": "v1", "kind": "ServiceAccount", "metadata": meta(k8sName, true)},
		{
			"apiVersion": "rbac.authorization.k8s.io/v1", "kind": "ClusterRole", "metadata": meta(k8sName, false),
			"rules": []map[string]any{{"apiGroups": []string{""}, "resources": []string{"pods", "nodes", "namespaces"}, "verbs": []string{"get", "list", "watch"}}},
		},
		{
			"apiVersion": "rbac.authorization.k8s.io/v1", "kind": "ClusterRoleBinding", "metadata": meta(k8sName, false),
			"roleRef":  map[string]any{"apiGroup": "rbac.authorization.k8s.io", "kind": "ClusterRole", "name": k8sName},
			"subjects": []map[string]any{{"kind": "ServiceAccount", "name": k8sName, "namespace": k8sNamespace}},
		},
		{
			"apiVersion": "v1", "kind": "Secret", "metadata": meta(k8sName+"-config", true), "type": "Opaque",
			"stringData": map[string]string{"config.alloy": cfg},
		},
		{
			"apiVersion": "apps/v1", "kind": "DaemonSet", "metadata": meta(k8sName, true),
			"spec": map[string]any{
				"selector": map[string]any{"matchLabels": map[string]string{"app.kubernetes.io/name": k8sName}},
				"template": map[string]any{
					"metadata": map[string]any{"labels": managedLabels()},
					"spec": map[string]any{
						"securityContext":    map[string]any{"seccompProfile": map[string]string{"type": "RuntimeDefault"}},
						"serviceAccountName": k8sName,
						"tolerations":        []map[string]string{{"operator": "Exists"}},
						"containers": []map[string]any{{
							"name":  "alloy",
							"image": alloyImage,
							"args":  []string{"run", "--storage.path=/var/lib/alloy/data", "/etc/alloy/config.alloy"},
							"env": []map[string]any{{
								"name": "NODE_NAME", "valueFrom": map[string]any{"fieldRef": map[string]string{"fieldPath": "spec.nodeName"}},
							}},
							"securityContext": map[string]any{
								"runAsUser": 0, "allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true,
								"capabilities": map[string]any{"drop": []string{"ALL"}},
							},
							"volumeMounts": []map[string]any{
								{"name": "config", "mountPath": "/etc/alloy", "readOnly": true},
								{"name": "varlog", "mountPath": "/var/log", "readOnly": true},
								{"name": "data", "mountPath": "/var/lib/alloy/data"},
							},
						}},
						"volumes": []map[string]any{
							{"name": "config", "secret": map[string]any{"secretName": k8sName + "-config"}},
							{"name": "varlog", "hostPath": map[string]any{"path": "/var/log", "type": "Directory"}},
							{"name": "data", "emptyDir": map[string]any{}},
						},
					},
				},
			},
		},
	}
	var b strings.Builder
	for i, d := range docs {
		out, err := yaml.Marshal(d)
		if err != nil {
			return "", fmt.Errorf("encoding the manifest: %w", err)
		}
		if i > 0 {
			b.WriteString("---\n")
		}
		b.Write(out)
	}
	return b.String(), nil
}
