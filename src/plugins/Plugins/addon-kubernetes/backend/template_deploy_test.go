// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func goldenSpec(t *testing.T) TemplateSpec {
	t.Helper()
	spec, err := normalizeTemplate(TemplateSpec{
		Name: "notes", Namespace: "apps", Image: "ghcr.io/example/notes:1.4.2", Port: 8080,
		Env: []TemplateEnvVar{{Name: "LOG_LEVEL", Value: "info"}}, StorageSize: "5Gi", MountPath: "/var/lib/notes",
	})
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

var goldenRoot = &RootBinding{ClusterID: "c1", Root: "/srv/mcharbor", Node: "worker-1", Hostname: "worker-1.lan"}

// goldenFile reads a golden manifest with the line endings a Windows checkout may have added
// taken out, because the golden is about the manifest and not about the working tree.
func goldenFile(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(raw), "\r\n", "\n")
}

// TestTemplateWithoutRootIsByteIdenticalToTheGolden: with no root the template renders exactly the
// manifest recorded before the data root existed, a plain claim on the default StorageClass.
func TestTemplateWithoutRootIsByteIdenticalToTheGolden(t *testing.T) {
	got, err := describeTemplate(goldenSpec(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := goldenFile(t, "template_deployment_default.golden.yaml"); got.Manifest != want {
		t.Fatalf("the no-root manifest differs from the golden:\n--- got\n%s\n--- want\n%s", got.Manifest, want)
	}
	if got.Storage != "default" || got.DataPath != "" || got.Node != "" {
		t.Errorf("a no-root preview reports storage %q path %q node %q", got.Storage, got.DataPath, got.Node)
	}
	for _, banned := range []string{"PersistentVolume\n", "hostPath", "nodeAffinity", "storageClassName", "volumeName"} {
		if strings.Contains(got.Manifest, banned) {
			t.Errorf("the no-root manifest mentions %q", banned)
		}
	}
}

// TestTemplateWithRootBindsAHostPathVolumeToTheNode: the volume sits under <root>/k8s/<ns>/<claim>,
// is pinned to the validated node's hostname label, is retained, and the claim is bound to it.
func TestTemplateWithRootBindsAHostPathVolumeToTheNode(t *testing.T) {
	got, err := describeTemplate(goldenSpec(t), goldenRoot)
	if err != nil {
		t.Fatal(err)
	}
	if want := goldenFile(t, "template_deployment_dataroot.golden.yaml"); got.Manifest != want {
		t.Fatalf("the data-root manifest differs from the golden:\n--- got\n%s\n--- want\n%s", got.Manifest, want)
	}
	if got.Storage != "dataRoot" || got.DataPath != "/srv/mcharbor/k8s/apps/notes-data" || got.Node != "worker-1" {
		t.Errorf("preview = storage %q path %q node %q", got.Storage, got.DataPath, got.Node)
	}
	if len(got.Objects) != 3 || got.Objects[0] != "PersistentVolume/"+volumeName("apps", "notes-data") {
		t.Errorf("objects = %v", got.Objects)
	}
}

// TestTemplateObjectsConvertStrictly: every generated body maps onto its Kubernetes type with no
// unknown field, so a misspelt key cannot be silently dropped by the API server.
func TestTemplateObjectsConvertStrictly(t *testing.T) {
	for name, root := range map[string]*RootBinding{"default": nil, "dataRoot": goldenRoot} {
		for _, o := range buildTemplate(goldenSpec(t), root) {
			if _, err := toTyped(o); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
	bad := templateObject{Kind: "PersistentVolumeClaim", Name: "x", Body: map[string]any{
		"apiVersion": "v1", "kind": "PersistentVolumeClaim", "metadata": map[string]any{"name": "x"},
		"spec": map[string]any{"storageclass": "typo"},
	}}
	if _, err := toTyped(bad); err == nil {
		t.Error("an unknown field was accepted, so the strict conversion guards nothing")
	}
}

// TestVolumeNamesDoNotCollide: ns a-b with claim c and ns a with claim b-c are different volumes.
func TestVolumeNamesDoNotCollide(t *testing.T) {
	if volumeName("a-b", "c") == volumeName("a", "b-c") {
		t.Error("two different claims share a PersistentVolume name")
	}
	if len(volumeName(strings.Repeat("n", 63), strings.Repeat("c", 63))) > 253 {
		t.Error("a volume name can pass the 253 character limit")
	}
}

func TestNormalizeTemplate(t *testing.T) {
	ok := TemplateSpec{Name: "notes", Namespace: "apps", Image: "nginx:1.27", StorageSize: "1Gi", MountPath: "/data"}
	tests := []struct {
		name   string
		mutate func(*TemplateSpec)
		bad    bool
	}{
		{"valid", func(*TemplateSpec) {}, false},
		{"upper-case name", func(s *TemplateSpec) { s.Name = "Notes" }, true},
		{"name too long for its claim", func(s *TemplateSpec) { s.Name = strings.Repeat("a", 55) }, true},
		{"longest name", func(s *TemplateSpec) { s.Name = strings.Repeat("a", 54) }, false},
		{"system namespace", func(s *TemplateSpec) { s.Namespace = "kube-system" }, true},
		{"image with a space", func(s *TemplateSpec) { s.Image = "nginx latest" }, true},
		{"image option", func(s *TemplateSpec) { s.Image = "--privileged" }, true},
		{"negative port", func(s *TemplateSpec) { s.Port = -1 }, true},
		{"port too high", func(s *TemplateSpec) { s.Port = 70000 }, true},
		{"zero size", func(s *TemplateSpec) { s.StorageSize = "0" }, true},
		{"size not a quantity", func(s *TemplateSpec) { s.StorageSize = "lots" }, true},
		{"relative mount", func(s *TemplateSpec) { s.MountPath = "data" }, true},
		{"root mount", func(s *TemplateSpec) { s.MountPath = "/" }, true},
		{"climbing mount", func(s *TemplateSpec) { s.MountPath = "/data/../etc" }, true},
		{"proc mount", func(s *TemplateSpec) { s.MountPath = "/proc/x" }, true},
		{"bad env name", func(s *TemplateSpec) { s.Env = []TemplateEnvVar{{Name: "1A", Value: "x"}} }, true},
		{"duplicate env", func(s *TemplateSpec) { s.Env = []TemplateEnvVar{{Name: "A"}, {Name: "A"}} }, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			spec := ok
			tc.mutate(&spec)
			_, err := normalizeTemplate(spec)
			if tc.bad != (err != nil) {
				t.Fatalf("error = %v, want refusal %v", err, tc.bad)
			}
			if err != nil && !errors.Is(err, errTemplateInvalid) {
				t.Errorf("error %v does not wrap errTemplateInvalid", err)
			}
		})
	}
}

func namespaceObject(name string) *corev1.Namespace {
	return &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}}
}

func TestDeployTemplateCreatesTheSet(t *testing.T) {
	cs := fake.NewClientset(namespaceObject("apps"))
	out, err := deployTemplate(context.Background(), cs, goldenSpec(t), goldenRoot)
	if err != nil {
		t.Fatal(err)
	}
	if out.Manifest != "" || len(out.Objects) != 3 {
		t.Errorf("result = %+v", out)
	}
	ctx := context.Background()
	pv, err := cs.CoreV1().PersistentVolumes().Get(ctx, volumeName("apps", "notes-data"), metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if pv.Spec.HostPath == nil || pv.Spec.HostPath.Path != "/srv/mcharbor/k8s/apps/notes-data" {
		t.Errorf("hostPath = %+v", pv.Spec.HostPath)
	}
	req := pv.Spec.NodeAffinity.Required.NodeSelectorTerms[0].MatchExpressions[0]
	if req.Key != hostnameLabel || req.Values[0] != "worker-1.lan" {
		t.Errorf("node affinity = %+v", req)
	}
	pvc, err := cs.CoreV1().PersistentVolumeClaims("apps").Get(ctx, "notes-data", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if pvc.Spec.VolumeName != pv.Name || pvc.Spec.StorageClassName == nil || *pvc.Spec.StorageClassName != "" {
		t.Errorf("the claim is not bound to the volume: %+v", pvc.Spec)
	}
	if _, err := cs.AppsV1().Deployments("apps").Get(ctx, "notes", metav1.GetOptions{}); err != nil {
		t.Error(err)
	}
}

func TestDeployTemplateWithoutRootCreatesNoVolume(t *testing.T) {
	cs := fake.NewClientset(namespaceObject("apps"))
	if _, err := deployTemplate(context.Background(), cs, goldenSpec(t), nil); err != nil {
		t.Fatal(err)
	}
	pvs, _ := cs.CoreV1().PersistentVolumes().List(context.Background(), metav1.ListOptions{})
	if len(pvs.Items) != 0 {
		t.Errorf("a no-root deploy created %d volumes", len(pvs.Items))
	}
	pvc, _ := cs.CoreV1().PersistentVolumeClaims("apps").Get(context.Background(), "notes-data", metav1.GetOptions{})
	if pvc.Spec.StorageClassName != nil || pvc.Spec.VolumeName != "" {
		t.Errorf("a no-root claim names a class or a volume: %+v", pvc.Spec)
	}
}

func TestDeployTemplateRefusals(t *testing.T) {
	t.Run("missing namespace", func(t *testing.T) {
		_, err := deployTemplate(context.Background(), fake.NewClientset(), goldenSpec(t), nil)
		if !errors.Is(err, errTemplateNoNamespace) {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("existing deployment is never touched", func(t *testing.T) {
		cs := fake.NewClientset(namespaceObject("apps"))
		if _, err := deployTemplate(context.Background(), cs, goldenSpec(t), nil); err != nil {
			t.Fatal(err)
		}
		before := len(cs.Actions())
		_, err := deployTemplate(context.Background(), cs, goldenSpec(t), nil)
		if !errors.Is(err, errTemplateExists) {
			t.Fatalf("error = %v", err)
		}
		for _, a := range cs.Actions()[before:] {
			if a.GetVerb() != "get" {
				t.Errorf("a refused deploy still did %s %s", a.GetVerb(), a.GetResource().Resource)
			}
		}
	})
}

// TestDeployTemplateRollsBack: when the Deployment cannot be created, the volume and the claim
// this call made are removed again.
func TestDeployTemplateRollsBack(t *testing.T) {
	cs := fake.NewClientset(namespaceObject("apps"))
	cs.PrependReactor("create", "deployments", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(corev1GroupResource(), "notes", errors.New("denied"))
	})
	_, err := deployTemplate(context.Background(), cs, goldenSpec(t), goldenRoot)
	if err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("error = %v", err)
	}
	ctx := context.Background()
	pvs, _ := cs.CoreV1().PersistentVolumes().List(ctx, metav1.ListOptions{})
	pvcs, _ := cs.CoreV1().PersistentVolumeClaims("apps").List(ctx, metav1.ListOptions{})
	if len(pvs.Items) != 0 || len(pvcs.Items) != 0 {
		t.Errorf("rollback left %d volumes and %d claims", len(pvs.Items), len(pvcs.Items))
	}
}

func corev1GroupResource() schema.GroupResource {
	return schema.GroupResource{Group: "apps", Resource: "deployments"}
}
