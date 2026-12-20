// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/yaml"

	"github.com/therealmcsparrow/mcharbor/core/auth"
)

// recordingApplier records each apply instead of reaching a cluster.
type recordingApplier struct {
	calls []string
	fail  error
}

func (a *recordingApplier) ApplyStack(_ context.Context, clusterID, namespace string, objs []unstructured.Unstructured) error {
	a.calls = append(a.calls, clusterID+"|"+namespace+"|"+strings.Join(objectNames(objs), ","))
	return a.fail
}

const importManifest = "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg\n---\napiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\n"

// stackImportPlugin is a plugin with one cluster, the imported-stack table and a recording applier.
func stackImportPlugin(t *testing.T) (*KubernetesPlugin, *recordingApplier, string) {
	t.Helper()
	store := legacyStore(t)
	ctx := context.Background()
	if err := store.ensureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	cluster, err := store.create(ctx, ClusterInput{Name: strp("lab"), Kubeconfig: strp("apiVersion: v1")})
	if err != nil {
		t.Fatal(err)
	}
	imports := &stackImportStore{db: store.db}
	if err := imports.ensureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	applier := &recordingApplier{}
	return &KubernetesPlugin{store: store, stackImports: imports, stackApply: applier}, applier, cluster.ID
}

func asUser(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "u1"}))
}

func postImport(p *KubernetesPlugin, body stackImportRequest) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(body)
	req := asUser(httptest.NewRequest(http.MethodPost, "/api/kubernetes/stacks/import?env=env1", strings.NewReader(string(raw))))
	rec := httptest.NewRecorder()
	p.handleStackImport(rec, req)
	return rec
}

// TestStackImportRecordsWithoutApplying: the import route stores the manifests for the chosen
// cluster and namespace, answers with the record's id, and never reaches the applier.
func TestStackImportRecordsWithoutApplying(t *testing.T) {
	p, applier, cluster := stackImportPlugin(t)
	rec := postImport(p, stackImportRequest{Name: "shop", Content: importManifest, Namespace: "shop", Target: cluster, Origin: "Imported from portainer"})
	if rec.Code != http.StatusOK {
		t.Fatalf("import answered %d: %s", rec.Code, rec.Body.String())
	}
	var reply struct {
		Data map[string]string `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil || reply.Data["ref"] == "" {
		t.Fatalf("reply %s (%v)", rec.Body.String(), err)
	}
	if len(applier.calls) != 0 {
		t.Fatalf("an import must not apply anything: %v", applier.calls)
	}
	list, err := p.stackImports.list(context.Background(), cluster)
	if err != nil || len(list) != 1 || list[0].Namespace != "shop" || strings.Join(list[0].Objects, ",") != "ConfigMap/cfg,Deployment/web" ||
		list[0].EnvironmentID != "env1" || list[0].CreatedBy != "u1" {
		t.Fatalf("list %+v (%v)", list, err)
	}
}

// TestStackImportRefusals: an unknown cluster, a bad namespace, an object in another namespace,
// an empty manifest and a second import of the same name are refused, each with its own status.
func TestStackImportRefusals(t *testing.T) {
	p, _, cluster := stackImportPlugin(t)
	cases := map[string]struct {
		body stackImportRequest
		want int
	}{
		"unknown cluster":   {stackImportRequest{Name: "a", Content: importManifest, Namespace: "shop", Target: "nope"}, http.StatusNotFound},
		"bad namespace":     {stackImportRequest{Name: "a", Content: importManifest, Namespace: "Shop!", Target: cluster}, http.StatusBadRequest},
		"foreign namespace": {stackImportRequest{Name: "a", Content: "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: c\n  namespace: kube-system\n", Namespace: "shop", Target: cluster}, http.StatusBadRequest},
		"empty manifest":    {stackImportRequest{Name: "a", Content: "---\n", Namespace: "shop", Target: cluster}, http.StatusBadRequest},
	}
	for name, c := range cases {
		if rec := postImport(p, c.body); rec.Code != c.want {
			t.Errorf("%s: answered %d, want %d: %s", name, rec.Code, c.want, rec.Body.String())
		}
	}
	ok := stackImportRequest{Name: "shop", Content: importManifest, Namespace: "shop", Target: cluster}
	if rec := postImport(p, ok); rec.Code != http.StatusOK {
		t.Fatalf("first import: %d", rec.Code)
	}
	if rec := postImport(p, ok); rec.Code != http.StatusConflict {
		t.Fatalf("a second import of the same name answered %d, want 409", rec.Code)
	}
}

// TestStackImportApplyIsExplicitAndKeepsAFailure: apply hands the stored objects to the applier for
// the stored cluster and namespace and forgets the record; a failed apply keeps it.
func TestStackImportApplyIsExplicitAndKeepsAFailure(t *testing.T) {
	p, applier, cluster := stackImportPlugin(t)
	ctx := context.Background()
	si, err := p.stackImports.create(ctx, StackImport{ClusterID: cluster, Namespace: "shop", Name: "shop"}, importManifest)
	if err != nil {
		t.Fatal(err)
	}
	apply := func() int {
		req := asUser(httptest.NewRequest(http.MethodPost, "/api/kubernetes/stack-imports/"+si.ID+"/apply", nil))
		rctx := chi.NewRouteContext()
		rctx.URLParams.Add("id", si.ID)
		req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
		rec := httptest.NewRecorder()
		p.handleStackImportApply(rec, req)
		return rec.Code
	}
	applier.fail = errors.New("the API server refused")
	if code := apply(); code != http.StatusBadGateway {
		t.Fatalf("a failed apply answered %d", code)
	}
	if _, _, err := p.stackImports.get(ctx, si.ID); err != nil {
		t.Fatalf("a failed apply must keep the record: %v", err)
	}
	applier.fail = nil
	if code := apply(); code != http.StatusOK {
		t.Fatalf("apply answered %d", code)
	}
	if len(applier.calls) != 2 || applier.calls[1] != cluster+"|shop|ConfigMap/cfg,Deployment/web" {
		t.Fatalf("applier calls %v", applier.calls)
	}
	if _, _, err := p.stackImports.get(ctx, si.ID); !errors.Is(err, errStackImportNotFound) {
		t.Fatalf("an applied record must be gone: %v", err)
	}
}

// TestPlanStackApplyPutsNamespacedObjectsInTheStackNamespace: a namespaced object without a
// namespace lands in the stack's, a cluster-scoped one stays cluster-scoped, an unknown kind stops.
func TestPlanStackApplyPutsNamespacedObjectsInTheStackNamespace(t *testing.T) {
	mapper := meta.NewDefaultRESTMapper(nil)
	mapper.Add(schema.GroupVersionKind{Version: "v1", Kind: "ConfigMap"}, meta.RESTScopeNamespace)
	mapper.Add(schema.GroupVersionKind{Group: "rbac.authorization.k8s.io", Version: "v1", Kind: "ClusterRole"}, meta.RESTScopeRoot)
	objs, err := parseStackManifest(importManifest+"---\napiVersion: rbac.authorization.k8s.io/v1\nkind: ClusterRole\nmetadata:\n  name: r\n", "shop")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := planStackApply(mapper, "shop", objs); err == nil || !strings.Contains(err.Error(), "Deployment web") {
		t.Fatalf("an unserved kind must stop the plan, got %v", err)
	}
	mapper.Add(schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"}, meta.RESTScopeNamespace)
	plan, err := planStackApply(mapper, "shop", objs)
	if err != nil {
		t.Fatal(err)
	}
	if plan[0].Namespace != "shop" || plan[0].Object.GetNamespace() != "shop" || plan[2].Namespace != "" || plan[2].Resource.Resource != "clusterroles" {
		t.Fatalf("plan %+v", plan)
	}
	if objs[0].GetNamespace() != "" {
		t.Fatal("planning must not change the parsed objects")
	}
}

// TestStackImportCapabilityIsDeclaredAndGated: the manifest declares the stack-import for
// Kubernetes with its import route and the cluster list as targets, and every imported-stack route
// is gated. The host's own validator runs on this manifest in core/plugincaps (this module does
// not link it).
func TestStackImportCapabilityIsDeclaredAndGated(t *testing.T) {
	var doc struct {
		Contributes struct {
			Capabilities []struct {
				Kind        string            `json:"kind"`
				SubjectType string            `json:"subject_type"`
				I18nNS      string            `json:"i18n_ns"`
				LabelKey    string            `json:"label_key"`
				Routes      map[string]string `json:"routes"`
			} `json:"capabilities"`
		} `json:"contributes"`
	}
	if err := yaml.Unmarshal(mustReadManifestText(t), &doc); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range doc.Contributes.Capabilities {
		if c.Kind == "stack-import" {
			found = true
			if c.SubjectType != "kubernetes" || c.I18nNS != "kubernetes" || c.LabelKey != "stackImport.label" ||
				c.Routes["import"] != "/api/kubernetes/stacks/import" || c.Routes["targets"] != "/api/kubernetes/clusters" {
				t.Fatalf("stack-import: %+v", c)
			}
		}
	}
	if !found {
		t.Fatal("no stack-import capability declared")
	}
	m := readManifest(t)
	gates := map[string]string{}
	for _, r := range m.Contribs.Routes {
		gates[r.Method+" "+r.Path] = r.Requires
	}
	for route, key := range map[string]string{
		"POST /api/kubernetes/stacks/import":            permStacksManage,
		"GET /api/kubernetes/stack-imports":             "kubernetes.view",
		"POST /api/kubernetes/stack-imports/{id}/apply": permStacksManage,
		"DELETE /api/kubernetes/stack-imports/{id}":     permStacksManage,
	} {
		if gates[route] != key {
			t.Errorf("%s is gated by %q, want %q", route, gates[route], key)
		}
	}
}
