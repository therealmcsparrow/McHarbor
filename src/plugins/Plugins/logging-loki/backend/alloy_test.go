// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const testCA = "-----BEGIN CERTIFICATE-----\nMIIBtest\n-----END CERTIFICATE-----\n"

func target() shipperTarget {
	return shipperTarget{EnvironmentID: "enva", EnvName: "Prod \"A\"", PushURL: "https://logs.example.com:3100/loki/api/v1/push",
		PushToken: pushTokA, CAPEM: testCA}
}

// TestDockerAlloyReadsThroughTheProxyOnly: Alloy talks to the socket proxy over TCP, never the
// raw socket, stamps every stream with its environment, and pushes over TLS to the pinned gateway.
func TestDockerAlloyReadsThroughTheProxyOnly(t *testing.T) {
	cfg, err := renderDockerAlloy(target())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cfg, "unix://") || strings.Contains(cfg, "docker.sock") {
		t.Fatalf("Alloy must not reach the raw socket:\n%s", cfg)
	}
	if strings.Count(cfg, `host = "`+socketProxyHost+`"`) != 2 {
		t.Errorf("both Docker components must use the proxy:\n%s", cfg)
	}
	if !strings.Contains(cfg, `labels = {mcharbor_environment = "enva"}`) {
		t.Errorf("streams must carry the environment label:\n%s", cfg)
	}
	if strings.Contains(cfg, "tenant_id") {
		t.Error("the gateway sets the tenant from the token, never the shipper")
	}
	if !strings.Contains(cfg, `ca_pem = "-----BEGIN CERTIFICATE-----\nMIIBtest`) || !strings.Contains(cfg, "https://") {
		t.Errorf("the shipper must push over TLS trusting the pinned certificate:\n%s", cfg)
	}
	bad := target()
	bad.CAPEM = ""
	if _, err := renderDockerAlloy(bad); !errors.Is(err, ErrInvalidInput) {
		t.Error("a shipper without the pinned certificate must be refused")
	}
}

// TestSocketProxyIsAPathAllowList: the proxy serves only the GET paths Alloy reads; archive,
// export, exec, images and every write are refused, and the socket is mounted read-only.
func TestSocketProxyIsAPathAllowList(t *testing.T) {
	spec := socketProxySpec()
	if len(spec.Mounts) != 1 || !spec.Mounts[0].ReadOnly || spec.Mounts[0].Target != "/var/run/docker.sock" {
		t.Fatalf("mounts = %+v", spec.Mounts)
	}
	if len(spec.Networks) != 1 || spec.Networks[0] != netShipInternal || spec.HostPort != 0 || spec.Image != gatewayImage {
		t.Errorf("the proxy must be the pinned nginx on the internal network only: %+v", spec)
	}
	conf := renderSocketProxy()
	if !strings.Contains(conf, "limit_except GET {\n                deny all;") || !strings.Contains(conf, "location / {\n            return 403;") {
		t.Fatalf("proxy config:\n%s", conf)
	}
	re := mustCompileNginx(t, socketProxyPaths)
	for path, want := range map[string]bool{
		"/_ping": true, "/v1.47/version": true, "/v1.47/containers/json": true, "/containers/abc123/json": true,
		"/v1.47/containers/abc123/logs": true, "/networks": true,
		"/v1.47/containers/abc123/archive": false, "/containers/abc123/export": false, "/containers/abc123/exec": false,
		"/containers/create": false, "/images/json": false, "/v1.47/containers/abc/../../images/json": false,
		"/volumes": false, "/info": false, "/events": false, "/secrets": false,
	} {
		if got := re.MatchString(path); got != want {
			t.Errorf("proxy allows %s = %v, want %v", path, got, want)
		}
	}
}

// TestKubernetesManifestShape: the push token appears only in the Secret, the image is pinned,
// /var/log is read-only, RBAC is read-only, and every object carries the managed label.
func TestKubernetesManifestShape(t *testing.T) {
	m, err := renderKubernetesManifest(target(), alloyImage)
	if err != nil {
		t.Fatal(err)
	}
	dec := yaml.NewDecoder(bytes.NewReader([]byte(m)))
	kinds := map[string]map[string]any{}
	for {
		var doc map[string]any
		if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatalf("manifest is not YAML: %v", err)
		}
		kind := doc["kind"].(string)
		kinds[kind] = doc
		labels := doc["metadata"].(map[string]any)["labels"].(map[string]any)
		if labels["app.kubernetes.io/managed-by"] != "mcharbor" {
			t.Errorf("%s lacks the managed label", kind)
		}
		body, err := yaml.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if kind != "Secret" && strings.Contains(string(body), pushTokA) {
			t.Errorf("the push token leaked into the %s", kind)
		}
	}
	for _, k := range []string{"Namespace", "ServiceAccount", "ClusterRole", "ClusterRoleBinding", "Secret", "DaemonSet"} {
		if kinds[k] == nil {
			t.Errorf("manifest lacks a %s", k)
		}
	}
	if !strings.Contains(kinds["Secret"]["stringData"].(map[string]any)["config.alloy"].(string), pushTokA) {
		t.Error("the Secret must carry the shipper's config with its token")
	}
	for _, rule := range kinds["ClusterRole"]["rules"].([]any) {
		for _, verb := range rule.(map[string]any)["verbs"].([]any) {
			if verb != "get" && verb != "list" && verb != "watch" {
				t.Errorf("ClusterRole grants %v", verb)
			}
		}
	}
	if !strings.Contains(m, "image: "+alloyImage) || !strings.Contains(alloyImage, "@sha256:") {
		t.Error("the DaemonSet must run the digest-pinned Alloy image")
	}
	if !strings.Contains(m, "mountPath: /var/log\n") || !strings.Contains(m, "readOnly: true") {
		t.Errorf("the DaemonSet must mount /var/log read-only:\n%s", m)
	}
}

// TestReadTenants: a single-tenant connected Loki is read without a tenant header.
func TestReadTenants(t *testing.T) {
	if tenantFor(Store{Mode: ModeConnect, TenantMode: TenantSingle}, "enva") != "" {
		t.Error("single tenant mode must not send X-Scope-OrgID")
	}
	if tenantFor(Store{Mode: ModeConnect, TenantMode: TenantPerEnvironment}, "enva") != "enva" {
		t.Error("per-environment mode must send the environment")
	}
	if tenantFor(Store{Mode: ModeDeploy}, "enva") != "enva" {
		t.Error("deploy mode reads as the environment's tenant")
	}
}

// TestStoreURLRules: the gateway address must be https; a connected Loki may be plain http only
// on a private address literal; McHarbor itself and cloud metadata are refused.
func TestStoreURLRules(t *testing.T) {
	for _, bad := range []string{"http://10.0.0.5:3100", "ftp://x", "https://127.0.0.1:3100", "https://[::1]:3100", "https://169.254.169.254/", "https://u:p@host", "https://host?x=1", "https://0.0.0.0", "https://host/loki"} {
		if _, err := checkStoreURL(bad); !errors.Is(err, ErrDestination) {
			t.Errorf("gateway %s: want refused, got %v", bad, err)
		}
	}
	for _, good := range []string{"https://10.0.0.5:3100", "https://loki.example.com/", "https://nas.lan:3100"} {
		if _, err := checkStoreURL(good); err != nil {
			t.Errorf("gateway %s: %v", good, err)
		}
	}
	for _, bad := range []string{"http://loki.example.com", "http://8.8.8.8:3100", "http://127.0.0.1:3100", "https://loki.example.com/prefix"} {
		if _, err := checkUpstreamURL(bad); !errors.Is(err, ErrDestination) {
			t.Errorf("upstream %s: want refused, got %v", bad, err)
		}
	}
	for _, good := range []string{"http://192.168.1.20:3100", "http://10.1.2.3", "https://loki.example.com"} {
		if _, err := checkUpstreamURL(good); err != nil {
			t.Errorf("upstream %s: %v", good, err)
		}
	}
}

// TestFilesGoIntoTheirOwnDirectory: a copy carries only the dedicated directory and the file,
// extracted at its parent, so /etc and the image's own directories are never re-owned.
func TestFilesGoIntoTheirOwnDirectory(t *testing.T) {
	buf, dest, err := fileArchive(fileSpec{Path: gatewayConfPath, Body: []byte("x"), UID: nginxUID, Mode: 0o600})
	if err != nil {
		t.Fatal(err)
	}
	if dest != "/etc/nginx" {
		t.Fatalf("extracted at %s, want /etc/nginx", dest)
	}
	tr := tar.NewReader(buf)
	var names []string
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		names = append(names, h.Name)
		if h.Uid != nginxUID {
			t.Errorf("%s owned by %d", h.Name, h.Uid)
		}
	}
	if strings.Join(names, ",") != "mcharbor/,mcharbor/nginx.conf" {
		t.Fatalf("archive entries = %v", names)
	}
	for _, bad := range []string{"/etc/nginx.conf", "/nginx.conf", "relative/x.conf"} {
		if _, _, err := fileArchive(fileSpec{Path: bad}); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: want refused, got %v", bad, err)
		}
	}
}

// TestSocketProxyStripsContainerEnvironment: an inspect response passes through the njs filter that
// deletes Config.Env, the filter file ships with the proxy, and no other path is filtered.
func TestSocketProxyStripsContainerEnvironment(t *testing.T) {
	conf := renderSocketProxy()
	inspect := strings.Index(conf, "location ~ "+socketProxyInspectPath)
	general := strings.Index(conf, "location ~ "+socketProxyPaths)
	if inspect < 0 || general < 0 || inspect > general {
		t.Fatalf("the filtered inspect location must come before the general allow-list:\n%s", conf)
	}
	for _, want := range []string{"load_module modules/ngx_http_js_module.so;", "js_body_filter strip.stripEnv", "js_header_filter strip.dropLength", "js_import strip from strip-env.js;"} {
		if !strings.Contains(conf, want) {
			t.Errorf("proxy config lacks %q", want)
		}
	}
	if strings.Count(conf, "js_body_filter") != 1 {
		t.Error("only the inspect location may be filtered")
	}
	if !strings.Contains(socketProxyStripJS, "delete doc.Config.Env") {
		t.Error("the filter does not delete Config.Env")
	}
	found := false
	for _, f := range socketProxySpec().Files {
		if f.Path == socketProxyStripPath && string(f.Body) == socketProxyStripJS {
			found = true
		}
	}
	if !found {
		t.Error("the proxy container is not given the filter file")
	}
	if !mustCompileNginx(t, socketProxyInspectPath).MatchString("/v1.47/containers/abc/json") || mustCompileNginx(t, socketProxyInspectPath).MatchString("/containers/json") {
		t.Error("the inspect path must match one container's json and not the list")
	}
}
