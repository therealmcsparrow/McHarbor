// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
)

// The kubernetes-apply capability: the host hands this plugin a manifest another plugin generated
// (a log shipper, for one) and the cluster the requester picked. The route is gated on
// kubernetes.apply, and the manifest is held to a narrow shape so the key cannot be used to
// create arbitrary objects: an allow-listed kind set, every object labelled as McHarbor's,
// read-only RBAC bound only to its own service accounts, and workloads that cannot escalate.
const (
	codeManifestRefused  = "err.kubernetes.manifest_refused"
	codeManifestFailed   = "err.kubernetes.manifest_apply_failed"
	msgManifestApplied   = "msg.kubernetes.manifest_applied"
	maxManifestBytes     = 1 << 20
	maxManifestObjects   = 20
	applyTimeout         = 30 * time.Second
	manifestManagedLabel = "app.kubernetes.io/managed-by"
	manifestManagedValue = "mcharbor"
	manifestFieldManager = "mcharbor"
	// managedNamePrefix keeps every applied object and namespace inside McHarbor's own names, so
	// the key can never reach kube-system, a tenant namespace or a cluster role someone else uses.
	managedNamePrefix = "mcharbor-"
)

// errManifestRefused wraps every reason a manifest is not applied before the cluster is asked.
var errManifestRefused = errors.New("manifest refused")

// applyKind is where one allow-listed kind lives in the API.
type applyKind struct {
	apiVersion string
	resource   string
	namespaced bool
}

var applyKinds = map[string]applyKind{
	"Namespace":          {"v1", "namespaces", false},
	"ServiceAccount":     {"v1", "serviceaccounts", true},
	"Secret":             {"v1", "secrets", true},
	"ConfigMap":          {"v1", "configmaps", true},
	"ClusterRole":        {"rbac.authorization.k8s.io/v1", "clusterroles", false},
	"ClusterRoleBinding": {"rbac.authorization.k8s.io/v1", "clusterrolebindings", false},
	"DaemonSet":          {"apps/v1", "daemonsets", true},
}

// readOnlyResources are what a ClusterRole in an applied manifest may grant, and only to read.
var (
	readOnlyVerbs     = []string{"get", "list", "watch"}
	readOnlyResources = []string{"pods", "pods/log", "nodes", "namespaces"}
	// reAlloyImage is the one workload image the applier runs: the log shipper, only at the digest the
	// logging-loki plugin pins (its images.go alloyImage; a bump of that image changes this digest too).
	reAlloyImage = regexp.MustCompile(`^(docker\.io/)?grafana/alloy(:[A-Za-z0-9._-]+)?@sha256:41c41849989b7e054ccbadc17938ee1e5592fe26bfbc56ef3ffc109c0b0b2739$`)
	reDNSName    = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]{0,251}[a-z0-9])?$`)
)

// manifestObject is one parsed document of a manifest.
type manifestObject struct {
	Kind      string
	Name      string
	Namespace string
	Body      map[string]any
}

// path is the object's URL on the API server.
func (o manifestObject) path() string {
	k := applyKinds[o.Kind]
	base := "/api/" + k.apiVersion
	if strings.Contains(k.apiVersion, "/") {
		base = "/apis/" + k.apiVersion
	}
	if k.namespaced {
		base += "/namespaces/" + o.Namespace
	}
	return base + "/" + k.resource + "/" + o.Name
}

func refused(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errManifestRefused, fmt.Sprintf(format, args...))
}

// parseManifest decodes a multi-document YAML or JSON manifest into objects.
func parseManifest(raw string) ([]manifestObject, error) {
	if len(raw) > maxManifestBytes {
		return nil, refused("the manifest is larger than %d bytes", maxManifestBytes)
	}
	dec := utilyaml.NewYAMLOrJSONDecoder(strings.NewReader(raw), 4096)
	var out []manifestObject
	for {
		var doc map[string]any
		if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, refused("unreadable document: %v", err)
		}
		if len(doc) == 0 {
			continue
		}
		if len(out) == maxManifestObjects {
			return nil, refused("more than %d objects", maxManifestObjects)
		}
		kind, _ := doc["kind"].(string)
		meta, _ := doc["metadata"].(map[string]any)
		name, _ := meta["name"].(string)
		ns, _ := meta["namespace"].(string)
		out = append(out, manifestObject{Kind: kind, Name: name, Namespace: ns, Body: doc})
	}
	if len(out) == 0 {
		return nil, refused("the manifest has no objects")
	}
	return out, nil
}

// checkManifest holds every object to the applier's narrow shape. It needs nothing from the
// cluster; ownership of objects that already exist is checked when applying.
func checkManifest(objs []manifestObject) error {
	namespaces, roles, accounts := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, o := range objs {
		k, ok := applyKinds[o.Kind]
		if !ok {
			return refused("kind %q is not one the applier creates", o.Kind)
		}
		if apiVersion, _ := o.Body["apiVersion"].(string); apiVersion != k.apiVersion {
			return refused("%s %s: apiVersion must be %s", o.Kind, o.Name, k.apiVersion)
		}
		if !reDNSName.MatchString(o.Name) || !strings.HasPrefix(o.Name, managedNamePrefix) {
			return refused("%s: name %q must be a DNS name starting with %s", o.Kind, o.Name, managedNamePrefix)
		}
		if o.Namespace != "" && !strings.HasPrefix(o.Namespace, managedNamePrefix) {
			return refused("%s %s: namespace %q must start with %s", o.Kind, o.Name, o.Namespace, managedNamePrefix)
		}
		if k.namespaced != (o.Namespace != "") {
			return refused("%s %s: namespace is required exactly for namespaced kinds", o.Kind, o.Name)
		}
		if labels := nestedMap(o.Body, "metadata", "labels"); labels[manifestManagedLabel] != manifestManagedValue {
			return refused("%s %s lacks the label %s=%s", o.Kind, o.Name, manifestManagedLabel, manifestManagedValue)
		}
		switch o.Kind {
		case "Namespace":
			namespaces[o.Name] = true
		case "ClusterRole":
			roles[o.Name] = true
		case "ServiceAccount":
			accounts[o.Namespace+"/"+o.Name] = true
		}
	}
	for _, o := range objs {
		if applyKinds[o.Kind].namespaced && !namespaces[o.Namespace] {
			return refused("%s %s is in namespace %q, which the manifest does not create", o.Kind, o.Name, o.Namespace)
		}
		var err error
		switch o.Kind {
		case "ClusterRole":
			err = checkClusterRole(o)
		case "ClusterRoleBinding":
			err = checkBinding(o, roles, accounts)
		case "DaemonSet":
			err = checkDaemonSet(o, accounts)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func checkClusterRole(o manifestObject) error {
	if _, ok := o.Body["aggregationRule"]; ok {
		return refused("ClusterRole %s may not aggregate other roles", o.Name)
	}
	// An aggregate-to-* label would fold these rules into admin, edit or view everywhere.
	for k := range nestedMap(o.Body, "metadata", "labels") {
		if strings.Contains(k, "rbac.authorization.k8s.io/aggregate-to-") {
			return refused("ClusterRole %s may not carry the aggregation label %s", o.Name, k)
		}
	}
	rules, _ := o.Body["rules"].([]any)
	for _, raw := range rules {
		rule, _ := raw.(map[string]any)
		if rule["nonResourceURLs"] != nil || rule["resourceNames"] != nil {
			return refused("ClusterRole %s may only name resources", o.Name)
		}
		for _, g := range stringList(rule["apiGroups"]) {
			if g != "" {
				return refused("ClusterRole %s may only grant the core API group", o.Name)
			}
		}
		for _, r := range stringList(rule["resources"]) {
			if !slices.Contains(readOnlyResources, r) {
				return refused("ClusterRole %s may not grant %q", o.Name, r)
			}
		}
		for _, v := range stringList(rule["verbs"]) {
			if !slices.Contains(readOnlyVerbs, v) {
				return refused("ClusterRole %s may only read, not %q", o.Name, v)
			}
		}
	}
	return nil
}

func checkBinding(o manifestObject, roles, accounts map[string]bool) error {
	ref := nestedMap(o.Body, "roleRef")
	if ref["kind"] != "ClusterRole" || !roles[fmt.Sprint(ref["name"])] {
		return refused("ClusterRoleBinding %s may only bind a ClusterRole the manifest creates", o.Name)
	}
	subjects, _ := o.Body["subjects"].([]any)
	for _, raw := range subjects {
		s, _ := raw.(map[string]any)
		if s["kind"] != "ServiceAccount" || !accounts[fmt.Sprint(s["namespace"])+"/"+fmt.Sprint(s["name"])] {
			return refused("ClusterRoleBinding %s may only bind service accounts the manifest creates", o.Name)
		}
	}
	return nil
}

// The DaemonSet allow-lists. A field not named here is refused, so a later Kubernetes field
// that grants something cannot slip through by being unknown to this check.
var (
	daemonSetSpecKeys   = []string{"selector", "template", "updateStrategy", "minReadySeconds", "revisionHistoryLimit"}
	podTemplateKeys     = []string{"metadata", "spec"}
	podSpecKeys         = []string{"serviceAccountName", "automountServiceAccountToken", "tolerations", "containers", "volumes", "securityContext", "terminationGracePeriodSeconds", "nodeSelector", "priorityClassName"}
	podSecurityKeys     = []string{"runAsUser", "runAsGroup", "runAsNonRoot", "fsGroup", "seccompProfile", "appArmorProfile"}
	containerKeys       = []string{"name", "image", "args", "env", "securityContext", "volumeMounts", "resources", "imagePullPolicy"}
	containerSecKeys    = []string{"runAsUser", "runAsGroup", "runAsNonRoot", "allowPrivilegeEscalation", "readOnlyRootFilesystem", "capabilities", "seccompProfile", "appArmorProfile"}
	volumeTypes         = []string{"hostPath", "configMap", "secret", "emptyDir", "projected"}
	allowedHostPaths    = []string{"/var/log", "/var/log/pods"}
	volumeMountKeys     = []string{"name", "mountPath", "readOnly", "subPath"}
	allowedProfileTypes = []string{"RuntimeDefault"}
)

// onlyKeys refuses any key of m outside allowed.
func onlyKeys(what string, m map[string]any, allowed []string) error {
	for k := range m {
		if !slices.Contains(allowed, k) {
			return refused("%s may not set %q", what, k)
		}
	}
	return nil
}

// safeProfile refuses a seccomp or AppArmor profile other than the runtime default.
func safeProfile(what string, sc map[string]any) error {
	for _, key := range []string{"seccompProfile", "appArmorProfile"} {
		if p, ok := sc[key]; ok {
			profile, _ := p.(map[string]any)
			if !slices.Contains(allowedProfileTypes, fmt.Sprint(profile["type"])) || len(profile) != 1 {
				return refused("%s: %s must be RuntimeDefault", what, key)
			}
		}
	}
	return nil
}

// checkVolumes allows hostPath only for the log directories, plus configMap, secret, emptyDir and
// a projected service-account token, and returns the names of the host-path volumes.
func checkVolumes(name string, pod map[string]any) (map[string]bool, error) {
	hostVolumes := map[string]bool{}
	volumes, _ := pod["volumes"].([]any)
	for _, raw := range volumes {
		v, _ := raw.(map[string]any)
		var kinds []string
		for k := range v {
			if k != "name" {
				kinds = append(kinds, k)
			}
		}
		if len(kinds) != 1 || !slices.Contains(volumeTypes, kinds[0]) {
			return nil, refused("DaemonSet %s: volume %v may only be hostPath, configMap, secret, emptyDir or a projected service-account token", name, v["name"])
		}
		switch kinds[0] {
		case "hostPath":
			hp := nestedMap(v, "hostPath")
			if !slices.Contains(allowedHostPaths, fmt.Sprint(hp["path"])) {
				return nil, refused("DaemonSet %s: host path %v is not one of %v", name, hp["path"], allowedHostPaths)
			}
			if err := onlyKeys("DaemonSet "+name+" hostPath", hp, []string{"path", "type"}); err != nil {
				return nil, err
			}
			hostVolumes[fmt.Sprint(v["name"])] = true
		case "projected":
			sources, _ := nestedMap(v, "projected")["sources"].([]any)
			for _, s := range sources {
				src, _ := s.(map[string]any)
				if err := onlyKeys("DaemonSet "+name+" projected volume", src, []string{"serviceAccountToken"}); err != nil {
					return nil, err
				}
			}
		}
	}
	return hostVolumes, nil
}

// checkDaemonSet holds a workload to what a log shipper needs and nothing that reaches node root.
func checkDaemonSet(o manifestObject, accounts map[string]bool) error {
	what := "DaemonSet " + o.Name
	if err := onlyKeys(what+" spec", nestedMap(o.Body, "spec"), daemonSetSpecKeys); err != nil {
		return err
	}
	if err := onlyKeys(what+" template", nestedMap(o.Body, "spec", "template"), podTemplateKeys); err != nil {
		return err
	}
	templateMeta := nestedMap(o.Body, "spec", "template", "metadata")
	if err := onlyKeys(what+" template metadata", templateMeta, []string{"labels", "annotations"}); err != nil {
		return err
	}
	// The legacy annotations set AppArmor and seccomp profiles outside securityContext.
	for k := range nestedMap(templateMeta, "annotations") {
		if strings.Contains(k, "apparmor") || strings.Contains(k, "seccomp") {
			return refused("%s may not set the profile annotation %s", what, k)
		}
	}
	pod := nestedMap(o.Body, "spec", "template", "spec")
	if err := onlyKeys(what+" pod", pod, podSpecKeys); err != nil {
		return err
	}
	if sa, ok := pod["serviceAccountName"]; ok && !accounts[o.Namespace+"/"+fmt.Sprint(sa)] {
		return refused("%s may only run as a service account the manifest creates", what)
	}
	podSec := nestedMap(pod, "securityContext")
	if err := onlyKeys(what+" pod securityContext", podSec, podSecurityKeys); err != nil {
		return err
	}
	if err := safeProfile(what, podSec); err != nil {
		return err
	}
	hostVolumes, err := checkVolumes(o.Name, pod)
	if err != nil {
		return err
	}
	containers, _ := pod["containers"].([]any)
	if len(containers) == 0 {
		return refused("%s has no containers", what)
	}
	for _, raw := range containers {
		c, _ := raw.(map[string]any)
		if err := onlyKeys(what+" container", c, containerKeys); err != nil {
			return err
		}
		if image, _ := c["image"].(string); !reAlloyImage.MatchString(image) {
			return refused("%s: image %q must be grafana/alloy pinned by digest", what, image)
		}
		sc := nestedMap(c, "securityContext")
		if err := onlyKeys(what+" container securityContext", sc, containerSecKeys); err != nil {
			return err
		}
		if sc["allowPrivilegeEscalation"] != false {
			return refused("%s: containers must set allowPrivilegeEscalation: false", what)
		}
		if err := safeProfile(what, sc); err != nil {
			return err
		}
		caps := nestedMap(sc, "capabilities")
		if err := onlyKeys(what+" capabilities", caps, []string{"drop"}); err != nil {
			return err
		}
		if !slices.Contains(stringList(caps["drop"]), "ALL") {
			return refused("%s: containers must drop ALL capabilities", what)
		}
		mounts, _ := c["volumeMounts"].([]any)
		for _, rawMount := range mounts {
			m, _ := rawMount.(map[string]any)
			if err := onlyKeys(what+" volumeMount", m, volumeMountKeys); err != nil {
				return err
			}
			if hostVolumes[fmt.Sprint(m["name"])] && m["readOnly"] != true {
				return refused("%s: host paths must be mounted read-only", what)
			}
		}
	}
	return nil
}

func nestedMap(m map[string]any, keys ...string) map[string]any {
	cur := m
	for _, k := range keys {
		next, _ := cur[k].(map[string]any)
		if next == nil {
			return map[string]any{}
		}
		cur = next
	}
	return cur
}

func stringList(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, x := range list {
		out = append(out, fmt.Sprint(x))
	}
	return out
}

// ApplyManifest server-side applies each object in order. An object that exists without the
// managed label belongs to someone else and stops the apply before it is touched.
func (s *Service) ApplyManifest(ctx context.Context, clusterID string, objs []manifestObject) error {
	cs, err := s.client(ctx, clusterID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, applyTimeout)
	defer cancel()
	rc := cs.CoreV1().RESTClient()
	for _, o := range objs {
		raw, err := rc.Get().AbsPath(o.path()).Do(ctx).Raw()
		switch {
		case apierrors.IsNotFound(err):
		case err != nil:
			return fmt.Errorf("reading %s %s: %w", o.Kind, o.Name, err)
		default:
			var existing map[string]any
			if err := json.Unmarshal(raw, &existing); err != nil {
				return fmt.Errorf("reading %s %s: %w", o.Kind, o.Name, err)
			}
			if nestedMap(existing, "metadata", "labels")[manifestManagedLabel] != manifestManagedValue {
				return refused("%s %s already exists and is not McHarbor's", o.Kind, o.Name)
			}
		}
		body, err := json.Marshal(o.Body)
		if err != nil {
			return fmt.Errorf("encoding %s %s: %w", o.Kind, o.Name, err)
		}
		if err := rc.Patch(types.ApplyPatchType).AbsPath(o.path()).Param("fieldManager", manifestFieldManager).
			Param("force", "true").Body(body).Do(ctx).Error(); err != nil {
			return fmt.Errorf("applying %s %s: %w", o.Kind, o.Name, err)
		}
	}
	return nil
}

// manifestApplyRequest is the host's call: the manifest and the cluster the requester picked.
type manifestApplyRequest struct {
	Manifest string `json:"manifest"`
	Target   string `json:"target"`
}

// handleApplyManifest is the kubernetes-apply capability's apply route.
func (p *KubernetesPlugin) handleApplyManifest(w http.ResponseWriter, r *http.Request) {
	if !p.authed(w, r) {
		return
	}
	var req manifestApplyRequest
	if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.Target) == "" {
		failCause(w, r, http.StatusBadRequest, codeBadRequest, errors.Join(err, errors.New("a manifest and a target cluster are required")))
		return
	}
	objs, err := parseManifest(req.Manifest)
	if err == nil {
		err = checkManifest(objs)
	}
	if err != nil {
		p.logErr("kubernetes manifest refused", err, "cluster", req.Target)
		failCause(w, r, http.StatusBadRequest, codeManifestRefused, err)
		return
	}
	if err := p.svc.ApplyManifest(r.Context(), req.Target, objs); err != nil {
		p.logErr("kubernetes manifest apply failed", err, "cluster", req.Target)
		status := http.StatusBadGateway
		if errors.Is(err, errManifestRefused) {
			status = http.StatusConflict
		}
		failCause(w, r, status, codeManifestFailed, err)
		return
	}
	applied := make([]string, 0, len(objs))
	for _, o := range objs {
		applied = append(applied, o.Kind+"/"+o.Namespace+"/"+o.Name)
	}
	p.audit("plugin.kubernetes.manifest.applied", map[string]any{
		"cluster": req.Target, "objects": applied, "severity": "warning", "environment_id": r.URL.Query().Get("env"),
	})
	okMsg(w, msgManifestApplied)
}
