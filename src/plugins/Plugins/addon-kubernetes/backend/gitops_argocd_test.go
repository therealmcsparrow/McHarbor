// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// tlsArgo serves h over TLS and returns the server and its certificate as PEM.
func tlsArgo(t *testing.T, h http.HandlerFunc) (*httptest.Server, string) {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}))
	return srv, ca
}

func mustArgo(t *testing.T, conn argoConnection) *argoAPI {
	t.Helper()
	api, err := newArgoAPI(conn)
	if err != nil {
		t.Fatalf("newArgoAPI: %v", err)
	}
	return api
}

func manifestJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// TestArgoDiffOverVerifiedTLS: the token goes only in the header, the diff names the field
// that differs, a Secret is reported without its values, and a hook is skipped. The
// fixture carries no `diff` field, which is not relied on (fact F6).
func TestArgoDiffOverVerifiedTLS(t *testing.T) {
	const token = "tok-123"
	deployTarget := map[string]any{"apiVersion": "apps/v1", "kind": "Deployment",
		"metadata": map[string]any{"name": "api", "namespace": "web"},
		"spec":     map[string]any{"replicas": 3, "template": map[string]any{"spec": map[string]any{"containers": []any{map[string]any{"image": "api:2"}}}}}}
	deployLive := map[string]any{"apiVersion": "apps/v1", "kind": "Deployment",
		"metadata": map[string]any{"name": "api", "namespace": "web", "resourceVersion": "9", "uid": "x"},
		"spec":     map[string]any{"replicas": 2, "progressDeadlineSeconds": 600, "template": map[string]any{"spec": map[string]any{"containers": []any{map[string]any{"image": "api:2"}}}}},
		"status":   map[string]any{"readyReplicas": 2}}
	secretTarget := map[string]any{"kind": "Secret", "data": map[string]any{"password": "bmV3LXNlY3JldA=="}}
	secretLive := map[string]any{"kind": "Secret", "data": map[string]any{"password": "b2xkLXNlY3JldA=="}}

	srv, ca := tlsArgo(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/argo/api/v1/applications/shop/managed-resources" || r.URL.Query().Get("appNamespace") != "argocd" {
			http.NotFound(w, r)
			return
		}
		if strings.Contains(r.URL.String(), token) {
			t.Error("the token is in the URL")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{
			map[string]any{"group": "apps", "kind": "Deployment", "namespace": "web", "name": "api",
				"targetState": manifestJSON(t, deployTarget), "liveState": manifestJSON(t, deployLive), "modified": true},
			map[string]any{"group": "", "kind": "Secret", "namespace": "web", "name": "db",
				"targetState": manifestJSON(t, secretTarget), "liveState": manifestJSON(t, secretLive)},
			map[string]any{"group": "batch", "kind": "Job", "namespace": "web", "name": "migrate", "hook": true,
				"targetState": `{"kind":"Job"}`, "liveState": ""},
			map[string]any{"group": "", "kind": "Service", "namespace": "web", "name": "api",
				"targetState": `{"kind":"Service","spec":{"port":80}}`, "liveState": `{"kind":"Service","spec":{"port":80}}`},
		}})
	})

	api := mustArgo(t, argoConnection{serverURL: srv.URL + "/argo", token: token, caCert: ca})
	items, err := api.managedResources(context.Background(), "argocd", "shop")
	if err != nil {
		t.Fatalf("managed-resources: %v", err)
	}
	diff := diffManagedResources(items)
	if len(diff.Resources) != 2 {
		t.Fatalf("diff lists %d resources, want 2 (deployment, secret): %+v", len(diff.Resources), diff.Resources)
	}
	deploy, secret := diff.Resources[0], diff.Resources[1]
	if deploy.Kind != "Deployment" || len(deploy.Fields) != 1 || deploy.Fields[0].Path != "spec.replicas" ||
		deploy.Fields[0].Target != "3" || deploy.Fields[0].Live != "2" {
		t.Errorf("deployment diff = %+v", deploy)
	}
	if secret.Kind != "Secret" || !secret.Redacted || len(secret.Fields) != 0 {
		t.Errorf("secret diff = %+v, want redacted with no fields", secret)
	}
	out := manifestJSON(t, diff)
	for _, v := range []string{"bmV3LXNlY3JldA==", "b2xkLXNlY3JldA==", "password"} {
		if strings.Contains(out, v) {
			t.Errorf("the diff payload carries the Secret's %q", v)
		}
	}
}

// TestArgoAPIVerifiesTLS: without the server's CA the call fails; there is no skip-verify.
func TestArgoAPIVerifiesTLS(t *testing.T) {
	var hits atomic.Int32
	srv, _ := tlsArgo(t, func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		if _, err := io.WriteString(w, `{"items":[]}`); err != nil {
			t.Error(err)
		}
	})
	_, err := mustArgo(t, argoConnection{serverURL: srv.URL, token: "t"}).managedResources(context.Background(), "argocd", "shop")
	if !errors.Is(err, errArgoUnreachable) || !strings.Contains(err.Error(), "certificate") {
		t.Errorf("untrusted certificate = %v, want a certificate failure", err)
	}
	if hits.Load() != 0 {
		t.Error("a request completed over an unverified connection")
	}
}

// TestArgoAPIRefusesRedirects: a redirect is not followed, so the token never reaches a
// second host.
func TestArgoAPIRefusesRedirects(t *testing.T) {
	var elsewhere atomic.Int32
	other, _ := tlsArgo(t, func(http.ResponseWriter, *http.Request) { elsewhere.Add(1) })
	srv, ca := tlsArgo(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	})
	err := mustArgo(t, argoConnection{serverURL: srv.URL, token: "t", caCert: ca}).sync(context.Background(), "argocd", "shop", "", nil, false)
	if !errors.Is(err, errArgoUnreachable) {
		t.Errorf("redirect = %v, want errArgoUnreachable", err)
	}
	if elsewhere.Load() != 0 {
		t.Error("the redirect was followed")
	}
}

// TestArgoAPIRefusesMetadataAddress: the dial guard applies to the Argo CD client too.
func TestArgoAPIRefusesMetadataAddress(t *testing.T) {
	_, err := mustArgo(t, argoConnection{serverURL: "https://169.254.169.254", token: "t"}).managedResources(context.Background(), "argocd", "shop")
	if !errors.Is(err, errDestinationRefused) {
		t.Errorf("metadata address = %v, want errDestinationRefused", err)
	}
}

// TestArgoAPISyncRequestAndRefusal: the sync body is the ApplicationSyncRequest subset,
// and Argo CD's own refusal (another operation, a sync window) arrives with its message.
func TestArgoAPISyncRequestAndRefusal(t *testing.T) {
	var got argoSyncRequest
	srv, ca := tlsArgo(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/applications/shop/sync" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusBadRequest)
		if _, err := io.WriteString(w, `{"error":"x","code":9,"message":"another operation is already in progress\n"}`); err != nil {
			t.Error(err)
		}
	})
	err := mustArgo(t, argoConnection{serverURL: srv.URL, token: "t", caCert: ca}).sync(context.Background(), "team-a", "shop", "v1.4.0", nil, true)
	var refused *argoRefusedError
	if !errors.As(err, &refused) || refused.Message != "another operation is already in progress" {
		t.Fatalf("refusal = %v, want Argo CD's message", err)
	}
	if got.Name != "shop" || got.AppNamespace != "team-a" || got.Revision != "v1.4.0" || !got.Prune || len(got.Revisions) != 0 {
		t.Errorf("sync body = %+v", got)
	}

	for status, want := range map[int]error{http.StatusUnauthorized: errArgoUnauthorized, http.StatusForbidden: errArgoDenied} {
		srv, ca := tlsArgo(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
		if err := mustArgo(t, argoConnection{serverURL: srv.URL, token: "t", caCert: ca}).sync(context.Background(), "argocd", "shop", "", nil, false); !errors.Is(err, want) {
			t.Errorf("HTTP %d = %v, want %v", status, err, want)
		}
	}
}
