// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/yaml"
)

// The deployment template is the one place McHarbor itself generates a volume on a cluster: a
// single-container Deployment, one replica, and a PersistentVolumeClaim for its data. With a
// data root set the claim is bound to a hostPath PersistentVolume under
// <root>/k8s/<namespace>/<claim>, pinned by node affinity to the node the root was validated on.
// Without one the claim is a plain request on the cluster's default StorageClass.
//
// The objects are created through the typed client, one at a time, and not through the
// manifest applier: that allow-list is for manifests another plugin hands in, and it stays as it is.

const (
	// templateKindDeployment names the template in the route and the audit row.
	templateKindDeployment = "deployment"
	// templateLabel marks every object the template creates, next to the managed-by label.
	templateLabel = "mcharbor.io/template"
	// maxTemplateEnv bounds the environment a template may carry.
	maxTemplateEnv = 50
	// maxEnvValueLen bounds one environment value.
	maxEnvValueLen = 4096
	// claimSuffix is appended to the workload name to name its claim; names are cut to fit it.
	claimSuffix = "-data"
	// dataVolumeName is the Pod's volume name for the claim.
	dataVolumeName = "data"
	// templateCreateTimeout bounds the whole create, including a rollback.
	templateCreateTimeout = 45 * time.Second
)

// Errors the template ends in, each answered with its own code by the handler.
var (
	errTemplateInvalid     = errors.New("template refused")
	errTemplateNoNamespace = errors.New("namespace does not exist")
	errTemplateExists      = errors.New("an object of that name already exists")
)

var (
	reTemplateName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,52}[a-z0-9])?$`)
	reEnvName      = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,252}$`)
	reMountPath    = regexp.MustCompile(`^/[A-Za-z0-9._@+/-]*$`)
	// deniedMounts are paths inside the container no data volume may cover.
	deniedMounts = []string{"/proc", "/sys", "/dev", "/run/secrets"}
)

// TemplateEnvVar is one plain environment variable; a template carries no secret references.
type TemplateEnvVar struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// TemplateSpec is what an operator fills in for the deployment template.
type TemplateSpec struct {
	Name        string           `json:"name"`
	Namespace   string           `json:"namespace"`
	Image       string           `json:"image"`
	Port        int              `json:"port,omitempty"`
	Env         []TemplateEnvVar `json:"env,omitempty"`
	StorageSize string           `json:"storageSize"`
	MountPath   string           `json:"mountPath"`
}

// templateObject is one object of the generated set.
type templateObject struct {
	Kind      string
	Name      string
	Namespace string
	Body      map[string]any
}

// TemplateResult is what a preview or a create reports.
type TemplateResult struct {
	Manifest string   `json:"manifest,omitempty"`
	Objects  []string `json:"objects"`
	Storage  string   `json:"storage"`
	DataPath string   `json:"dataPath,omitempty"`
	Node     string   `json:"node,omitempty"`
}

// claimName is the claim a workload's data lives in.
func claimName(workload string) string { return workload + claimSuffix }

// volumeName is the PersistentVolume of a claim. The hash keeps ns "a-b" with claim "c" apart from
// ns "a" with claim "b-c", which would otherwise join to the same name.
func volumeName(namespace, claim string) string {
	sum := sha256.Sum256([]byte(namespace + "/" + claim))
	return "mcharbor-" + namespace + "-" + claim + "-" + hex.EncodeToString(sum[:4])
}

func refusedTemplate(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errTemplateInvalid, fmt.Sprintf(format, args...))
}

// normalizeTemplate checks the spec and returns it with trimmed fields and a canonical size.
func normalizeTemplate(in TemplateSpec) (TemplateSpec, error) {
	s := in
	s.Name, s.Namespace = strings.TrimSpace(in.Name), strings.TrimSpace(in.Namespace)
	s.Image, s.MountPath = strings.TrimSpace(in.Image), strings.TrimSpace(in.MountPath)
	switch {
	case !reTemplateName.MatchString(s.Name):
		return s, refusedTemplate("name %q must be a lowercase DNS label of at most 54 characters", s.Name)
	case !reNamespace.MatchString(s.Namespace):
		return s, refusedTemplate("namespace %q is not a valid namespace name", s.Namespace)
	case systemNamespaces[s.Namespace]:
		return s, refusedTemplate("namespace %q is a system namespace", s.Namespace)
	case !reImageRef.MatchString(s.Image):
		return s, refusedTemplate("image %q is not a valid image reference", s.Image)
	case s.Port < 0 || s.Port > 65535:
		return s, refusedTemplate("port %d is out of range", s.Port)
	}
	if err := checkMountPath(s.MountPath); err != nil {
		return s, err
	}
	q, err := resource.ParseQuantity(strings.TrimSpace(in.StorageSize))
	if err != nil || q.Sign() <= 0 {
		return s, refusedTemplate("storage size %q must be a positive quantity such as 5Gi", in.StorageSize)
	}
	s.StorageSize = q.String()
	if len(in.Env) > maxTemplateEnv {
		return s, refusedTemplate("at most %d environment variables", maxTemplateEnv)
	}
	seen := map[string]bool{}
	s.Env = nil
	for _, e := range in.Env {
		name := strings.TrimSpace(e.Name)
		switch {
		case !reEnvName.MatchString(name):
			return s, refusedTemplate("environment variable name %q is not valid", name)
		case seen[name]:
			return s, refusedTemplate("environment variable %q is listed twice", name)
		case len(e.Value) > maxEnvValueLen:
			return s, refusedTemplate("environment variable %q is longer than %d bytes", name, maxEnvValueLen)
		}
		seen[name] = true
		s.Env = append(s.Env, TemplateEnvVar{Name: name, Value: e.Value})
	}
	return s, nil
}

// checkMountPath refuses a path that is not absolute, climbs, or covers a container system folder.
func checkMountPath(p string) error {
	if p == "" || !reMountPath.MatchString(p) {
		return refusedTemplate("mount path %q must be an absolute path of letters, digits and . _ @ + - /", p)
	}
	for _, part := range strings.Split(p, "/") {
		if part == ".." || part == "." {
			return refusedTemplate("mount path %q may not hold . or .. segments", p)
		}
	}
	clean := path.Clean(p)
	if clean == "/" {
		return refusedTemplate("mount path may not be /")
	}
	for _, denied := range deniedMounts {
		if underPath(clean, denied) {
			return refusedTemplate("mount path %q is inside %s", clean, denied)
		}
	}
	return nil
}

// buildTemplate returns the objects of the template. A nil root is the plain-claim shape;
// a root adds the PersistentVolume and binds the claim to it. Nothing else differs, and the
// nil-root output is held to a golden file by a test.
func buildTemplate(s TemplateSpec, root *RootBinding) []templateObject {
	claim := claimName(s.Name)
	labels := map[string]any{
		"app.kubernetes.io/name": s.Name, manifestManagedLabel: manifestManagedValue, templateLabel: templateKindDeployment,
	}
	var objs []templateObject
	pvc := map[string]any{
		"apiVersion": "v1", "kind": "PersistentVolumeClaim",
		"metadata": map[string]any{"name": claim, "namespace": s.Namespace, "labels": labels},
		"spec": map[string]any{
			"accessModes": []any{"ReadWriteOnce"},
			"resources":   map[string]any{"requests": map[string]any{"storage": s.StorageSize}},
		},
	}
	if root != nil {
		pv := volumeName(s.Namespace, claim)
		dataPath := path.Join(root.Root, "k8s", s.Namespace, claim)
		objs = append(objs, templateObject{Kind: "PersistentVolume", Name: pv, Body: map[string]any{
			"apiVersion": "v1", "kind": "PersistentVolume",
			"metadata": map[string]any{"name": pv, "labels": labels},
			"spec": map[string]any{
				"capacity":                      map[string]any{"storage": s.StorageSize},
				"accessModes":                   []any{"ReadWriteOnce"},
				"persistentVolumeReclaimPolicy": "Retain",
				"storageClassName":              "",
				"volumeMode":                    "Filesystem",
				"claimRef":                      map[string]any{"namespace": s.Namespace, "name": claim},
				"hostPath":                      map[string]any{"path": dataPath, "type": "DirectoryOrCreate"},
				"nodeAffinity": map[string]any{"required": map[string]any{"nodeSelectorTerms": []any{
					map[string]any{"matchExpressions": []any{
						map[string]any{"key": hostnameLabel, "operator": "In", "values": []any{root.Hostname}},
					}},
				}}},
			},
		}})
		spec := pvc["spec"].(map[string]any)
		spec["storageClassName"] = ""
		spec["volumeName"] = pv
	}
	objs = append(objs, templateObject{Kind: "PersistentVolumeClaim", Name: claim, Namespace: s.Namespace, Body: pvc})

	container := map[string]any{
		"name": "app", "image": s.Image,
		"volumeMounts": []any{map[string]any{"name": dataVolumeName, "mountPath": s.MountPath}},
		"securityContext": map[string]any{
			"allowPrivilegeEscalation": false,
			"capabilities":             map[string]any{"drop": []any{"ALL"}},
			"seccompProfile":           map[string]any{"type": "RuntimeDefault"},
		},
	}
	if s.Port > 0 {
		container["ports"] = []any{map[string]any{"containerPort": s.Port}}
	}
	if len(s.Env) > 0 {
		env := make([]any, 0, len(s.Env))
		for _, e := range s.Env {
			env = append(env, map[string]any{"name": e.Name, "value": e.Value})
		}
		container["env"] = env
	}
	podLabels := map[string]any{"app.kubernetes.io/name": s.Name, manifestManagedLabel: manifestManagedValue}
	objs = append(objs, templateObject{Kind: "Deployment", Name: s.Name, Namespace: s.Namespace, Body: map[string]any{
		"apiVersion": "apps/v1", "kind": "Deployment",
		"metadata": map[string]any{"name": s.Name, "namespace": s.Namespace, "labels": labels},
		"spec": map[string]any{
			"replicas": 1,
			"strategy": map[string]any{"type": "Recreate"},
			"selector": map[string]any{"matchLabels": map[string]any{"app.kubernetes.io/name": s.Name}},
			"template": map[string]any{
				"metadata": map[string]any{"labels": podLabels},
				"spec": map[string]any{
					"automountServiceAccountToken": false,
					"containers":                   []any{container},
					"volumes": []any{map[string]any{
						"name": dataVolumeName, "persistentVolumeClaim": map[string]any{"claimName": claim},
					}},
				},
			},
		},
	}})
	return objs
}

// renderTemplate is the objects as one multi-document YAML manifest, in creation order.
func renderTemplate(objs []templateObject) (string, error) {
	var b strings.Builder
	for i, o := range objs {
		doc, err := yaml.Marshal(o.Body)
		if err != nil {
			return "", fmt.Errorf("encoding %s %s: %w", o.Kind, o.Name, err)
		}
		if i > 0 {
			b.WriteString("---\n")
		}
		b.Write(doc)
	}
	return b.String(), nil
}

// describeTemplate is the preview: the manifest and where the data will live.
func describeTemplate(s TemplateSpec, root *RootBinding) (TemplateResult, error) {
	objs := buildTemplate(s, root)
	manifest, err := renderTemplate(objs)
	if err != nil {
		return TemplateResult{}, err
	}
	out := TemplateResult{Manifest: manifest, Storage: "default"}
	for _, o := range objs {
		out.Objects = append(out.Objects, objectRef(o))
	}
	if root != nil {
		out.Storage = "dataRoot"
		out.DataPath = path.Join(root.Root, "k8s", s.Namespace, claimName(s.Name))
		out.Node = root.Node
	}
	return out, nil
}

// objectRef is "Kind/namespace/name", or "Kind/name" for a cluster-scoped object.
func objectRef(o templateObject) string {
	if o.Namespace == "" {
		return o.Kind + "/" + o.Name
	}
	return o.Kind + "/" + o.Namespace + "/" + o.Name
}

// toTyped converts a body to its typed object, refusing a field the type does not know, so a typo in
// the builder fails here and in its tests rather than being dropped by the API server.
func toTyped(o templateObject) (runtime.Object, error) {
	var target runtime.Object
	switch o.Kind {
	case "PersistentVolume":
		target = &corev1.PersistentVolume{}
	case "PersistentVolumeClaim":
		target = &corev1.PersistentVolumeClaim{}
	case "Deployment":
		target = &appsv1.Deployment{}
	default:
		return nil, fmt.Errorf("template kind %q is not one the generator creates", o.Kind)
	}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructuredWithValidation(o.Body, target, true); err != nil {
		return nil, fmt.Errorf("converting %s %s: %w", o.Kind, o.Name, err)
	}
	return target, nil
}

// templateObjectExists reports whether the object is already on the cluster.
func templateObjectExists(ctx context.Context, cs kubernetes.Interface, o templateObject) (bool, error) {
	var err error
	switch o.Kind {
	case "PersistentVolume":
		_, err = cs.CoreV1().PersistentVolumes().Get(ctx, o.Name, metav1.GetOptions{})
	case "PersistentVolumeClaim":
		_, err = cs.CoreV1().PersistentVolumeClaims(o.Namespace).Get(ctx, o.Name, metav1.GetOptions{})
	default:
		_, err = cs.AppsV1().Deployments(o.Namespace).Get(ctx, o.Name, metav1.GetOptions{})
	}
	if apierrors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading %s: %w", objectRef(o), err)
	}
	return true, nil
}

// createTemplateObject makes one object.
func createTemplateObject(ctx context.Context, cs kubernetes.Interface, o templateObject) error {
	typed, err := toTyped(o)
	if err != nil {
		return err
	}
	switch obj := typed.(type) {
	case *corev1.PersistentVolume:
		_, err = cs.CoreV1().PersistentVolumes().Create(ctx, obj, metav1.CreateOptions{})
	case *corev1.PersistentVolumeClaim:
		_, err = cs.CoreV1().PersistentVolumeClaims(o.Namespace).Create(ctx, obj, metav1.CreateOptions{})
	case *appsv1.Deployment:
		_, err = cs.AppsV1().Deployments(o.Namespace).Create(ctx, obj, metav1.CreateOptions{})
	}
	if apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("%w: %s", errTemplateExists, objectRef(o))
	}
	if err != nil {
		return fmt.Errorf("creating %s: %w", objectRef(o), err)
	}
	return nil
}

// removeTemplateObject deletes one object this call created; an object already gone is fine.
func removeTemplateObject(ctx context.Context, cs kubernetes.Interface, o templateObject) error {
	var err error
	switch o.Kind {
	case "PersistentVolume":
		err = cs.CoreV1().PersistentVolumes().Delete(ctx, o.Name, metav1.DeleteOptions{})
	case "PersistentVolumeClaim":
		err = cs.CoreV1().PersistentVolumeClaims(o.Namespace).Delete(ctx, o.Name, metav1.DeleteOptions{})
	default:
		err = cs.AppsV1().Deployments(o.Namespace).Delete(ctx, o.Name, metav1.DeleteOptions{})
	}
	if err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("deleting %s: %w", objectRef(o), err)
	}
	return nil
}

// deployTemplate creates the objects in order. The namespace must exist and no object of the
// same name may, so a re-run never touches something that is not this call's. When a step fails,
// the objects this call already made are removed again; the node folder of a volume is left alone.
func deployTemplate(ctx context.Context, cs kubernetes.Interface, s TemplateSpec, root *RootBinding) (TemplateResult, error) {
	ctx, cancel := context.WithTimeout(ctx, templateCreateTimeout)
	defer cancel()
	if _, err := cs.CoreV1().Namespaces().Get(ctx, s.Namespace, metav1.GetOptions{}); err != nil {
		if apierrors.IsNotFound(err) {
			return TemplateResult{}, fmt.Errorf("%w: %s", errTemplateNoNamespace, s.Namespace)
		}
		return TemplateResult{}, fmt.Errorf("reading namespace %s: %w", s.Namespace, err)
	}
	result, err := describeTemplate(s, root)
	if err != nil {
		return TemplateResult{}, err
	}
	objs := buildTemplate(s, root)
	for _, o := range objs {
		found, err := templateObjectExists(ctx, cs, o)
		if err != nil {
			return TemplateResult{}, err
		}
		if found {
			return TemplateResult{}, fmt.Errorf("%w: %s", errTemplateExists, objectRef(o))
		}
	}
	var made []templateObject
	for _, o := range objs {
		if err := createTemplateObject(ctx, cs, o); err != nil {
			return TemplateResult{}, errors.Join(err, rollbackTemplate(ctx, cs, made))
		}
		made = append(made, o)
	}
	result.Manifest = ""
	return result, nil
}

// rollbackTemplate removes what a failed create already made, newest first, on a fresh context
// because the create's own may be the reason it failed.
func rollbackTemplate(ctx context.Context, cs kubernetes.Interface, made []templateObject) error {
	undo, stop := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer stop()
	var out error
	for i := len(made) - 1; i >= 0; i-- {
		out = errors.Join(out, removeTemplateObject(undo, cs, made[i]))
	}
	return out
}
