// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	psaapi "k8s.io/pod-security-admission/api"
	psapolicy "k8s.io/pod-security-admission/policy"
)

// Pod Security Standards: the per-pod evaluation, the three PSS packs and the namespace
// label patches that apply and revert them. Every check runs k8s.io/pod-security-admission's
// own evaluator, the code the API server's admission plugin runs, so a finding here is the
// finding the cluster would make.

// The three Pod Security levels, spelled as the labels spell them.
const (
	pssPrivileged = "privileged"
	pssBaseline   = "baseline"
	pssRestricted = "restricted"
)

// The PSS packs. Each sets the pod-security.kubernetes.io labels of one namespace.
const (
	packPSSBaseline   = "pss-baseline"
	packPSSRestricted = "pss-restricted"
	packPSSObserve    = "pss-observe"
)

// pssModes are the three admission modes in label order.
var pssModes = []string{"enforce", "audit", "warn"}

// pssLabelPrefix is the label namespace Pod Security Admission reads.
const pssLabelPrefix = "pod-security.kubernetes.io/"

// pssLabelKeys are the six labels a PSS pack may set or revert, sorted.
var pssLabelKeys = func() []string {
	keys := make([]string, 0, 6)
	for _, m := range pssModes {
		keys = append(keys, pssLabelPrefix+m, pssLabelPrefix+m+"-version")
	}
	sort.Strings(keys)
	return keys
}()

// rePSSVersion is the only version form a pack writes: the cluster's own minor, never latest.
var rePSSVersion = regexp.MustCompile(`^v1\.[0-9]{1,2}$`)

// Refusals the handler maps to their own codes.
var (
	errPolicyBadNamespace    = errors.New("kubernetes: namespace is not a valid DNS-1123 label")
	errPolicyUnknownPack     = errors.New("kubernetes: unknown policy pack")
	errPolicyBadLevel        = errors.New("kubernetes: Pod Security level must be privileged, baseline or restricted")
	errPolicyBadVersion      = errors.New("kubernetes: Pod Security version must look like v1.30")
	errPolicySystemNamespace = errors.New("kubernetes: enforcing on a system or McHarbor namespace is refused")
	errPolicyUnacknowledged  = errors.New("kubernetes: the namespace has pods that violate the level; acknowledge them and type the namespace")
	errPolicyConflict        = errors.New("kubernetes: the namespace changed while the pack was being applied")
	errPolicyForeignObject   = errors.New("kubernetes: an object with the pack's name exists and was not created by McHarbor")
	errPolicyNotAssigned     = errors.New("kubernetes: no McHarbor pack of that kind is applied to the namespace")
	errPolicyBadParams       = errors.New("kubernetes: the pack's parameters are invalid")
	errPolicyVersionUnknown  = errors.New("kubernetes: the cluster's minor version could not be read")
	errPolicyPreviewStale    = errors.New("kubernetes: the namespace changed since the preview; preview again")
)

// systemNamespaces are never enforced on: locking kube-system out is locking the cluster out.
var systemNamespaces = map[string]bool{"kube-system": true, "kube-public": true, "kube-node-lease": true}

// isSystemNamespace reports a namespace where enforce packs are refused: the Kubernetes
// system namespaces and McHarbor's own mcharbor-* namespaces.
func isSystemNamespace(ns string) bool {
	return systemNamespaces[ns] || strings.HasPrefix(ns, "mcharbor-")
}

// validateNamespace refuses anything that is not a DNS-1123 label before it reaches a path.
func validateNamespace(ns string) error {
	if ns == "" || len(validation.IsDNS1123Label(ns)) > 0 {
		return errPolicyBadNamespace
	}
	return nil
}

// validatePSSLevel allow-lists the level a label may carry.
func validatePSSLevel(level string) error {
	switch level {
	case pssPrivileged, pssBaseline, pssRestricted:
		return nil
	}
	return errPolicyBadLevel
}

// validatePSSVersion allow-lists the version a label may carry.
func validatePSSVersion(version string) error {
	if rePSSVersion.MatchString(version) {
		return nil
	}
	return errPolicyBadVersion
}

// pssPackLevels is each PSS pack's level per mode; a mode a pack leaves out stays as it was.
var pssPackLevels = map[string]map[string]string{
	packPSSBaseline:   {"enforce": pssBaseline, "audit": pssRestricted, "warn": pssRestricted},
	packPSSRestricted: {"enforce": pssRestricted, "audit": pssRestricted, "warn": pssRestricted},
	packPSSObserve:    {"audit": pssRestricted, "warn": pssRestricted},
}

// isPSSPack reports whether pack is one of the three PSS packs.
func isPSSPack(pack string) bool {
	_, ok := pssPackLevels[pack]
	return ok
}

// pssPackEnforces reports the level a PSS pack enforces, or "" for observe-only.
func pssPackEnforces(pack string) string {
	return pssPackLevels[pack]["enforce"]
}

// pssPackLabels is the label set a pack writes, pinned to version. Both the level and the
// version pass the allow-list, so nothing else can reach a label value.
func pssPackLabels(pack, version string) (map[string]string, error) {
	levels, ok := pssPackLevels[pack]
	if !ok {
		return nil, errPolicyUnknownPack
	}
	if err := validatePSSVersion(version); err != nil {
		return nil, err
	}
	out := make(map[string]string, 2*len(levels))
	for mode, level := range levels {
		if err := validatePSSLevel(level); err != nil {
			return nil, err
		}
		out[pssLabelPrefix+mode] = level
		out[pssLabelPrefix+mode+"-version"] = version
	}
	return out, nil
}

// pssLabelsOf keeps only the six PSS labels of a namespace's label set.
func pssLabelsOf(labels map[string]string) map[string]string {
	out := map[string]string{}
	for _, k := range pssLabelKeys {
		if v, ok := labels[k]; ok {
			out[k] = v
		}
	}
	return out
}

// versionLabel turns a cluster minor version into the label value, e.g. 30 -> v1.30.
func versionLabel(minor int) (string, error) {
	v := "v1." + strconv.Itoa(minor)
	if err := validatePSSVersion(v); err != nil {
		return "", err
	}
	return v, nil
}

// parseServerMinor reads the minor version discovery reports ("30", "30+", "30-gke").
func parseServerMinor(major, minor string) (int, error) {
	if strings.TrimSpace(major) != "1" {
		return 0, errPolicyVersionUnknown
	}
	digits := strings.TrimRightFunc(minor, func(r rune) bool { return r < '0' || r > '9' })
	n, err := strconv.Atoi(digits)
	if err != nil || n < 0 || n > 99 {
		return 0, errPolicyVersionUnknown
	}
	return n, nil
}

// --- patches ----------------------------------------------------------------

// labelPatch is a JSON merge patch on namespace labels. ResourceVersion is the
// optimistic-concurrency precondition: the API server refuses the patch with 409 when the
// namespace moved since it was read. A nil label value removes the label.
type labelPatch struct {
	Metadata labelPatchMeta `json:"metadata"`
}

type labelPatchMeta struct {
	ResourceVersion string             `json:"resourceVersion"`
	Labels          map[string]*string `json:"labels"`
}

// pssApplyPatch sets the pack's labels and leaves every other label alone.
func pssApplyPatch(resourceVersion string, labels map[string]string) []byte {
	p := labelPatch{Metadata: labelPatchMeta{ResourceVersion: resourceVersion, Labels: map[string]*string{}}}
	for k, v := range labels {
		p.Metadata.Labels[k] = &v
	}
	return mustJSON(p)
}

// pssRevertPatch puts back the six PSS labels as they were before the first apply: a
// label that was absent is removed, one that was present gets its old value.
func pssRevertPatch(resourceVersion string, previous map[string]string) []byte {
	p := labelPatch{Metadata: labelPatchMeta{ResourceVersion: resourceVersion, Labels: map[string]*string{}}}
	for _, k := range pssLabelKeys {
		if v, ok := previous[k]; ok {
			p.Metadata.Labels[k] = &v
		} else {
			p.Metadata.Labels[k] = nil
		}
	}
	return mustJSON(p)
}

// pssDrift names every label the pack set whose live value differs from it.
func pssDrift(spec, live map[string]string) []string {
	var out []string
	for _, k := range pssLabelKeys {
		want, set := spec[k]
		if set && live[k] != want {
			out = append(out, k)
		}
	}
	return out
}

// --- evaluation -------------------------------------------------------------

// PolicyCheck is one failing Pod Security check: what the evaluator calls the forbidden
// reason (hostPath volumes, privileged, ...) and its detail (which containers, values).
type PolicyCheck struct {
	Reason string `json:"reason"`
	Detail string `json:"detail,omitempty"`
}

// PodViolation is one pod that fails a level, with each failing check.
type PodViolation struct {
	Pod    string        `json:"pod"`
	Checks []PolicyCheck `json:"checks"`
}

var (
	pssEvaluatorOnce sync.Once
	pssEvaluator     psapolicy.Evaluator
	pssEvaluatorErr  error
)

// evaluator builds the upstream evaluator with its default checks once.
func evaluator() (psapolicy.Evaluator, error) {
	pssEvaluatorOnce.Do(func() {
		pssEvaluator, pssEvaluatorErr = psapolicy.NewEvaluator(psapolicy.DefaultChecks(), nil)
	})
	return pssEvaluator, pssEvaluatorErr
}

// pssLevelVersion parses a level and a version label into the evaluator's form. An empty
// or "latest" version means the latest checks, which is what admission does.
func pssLevelVersion(level, version string) (psaapi.LevelVersion, error) {
	lv := psaapi.LevelVersion{}
	l, err := psaapi.ParseLevel(level)
	if err != nil {
		return lv, errPolicyBadLevel
	}
	lv.Level = l
	if version == "" || version == psaapi.VersionLatest {
		lv.Version = psaapi.LatestVersion()
		return lv, nil
	}
	v, err := psaapi.ParseVersion(version)
	if err != nil {
		return lv, errPolicyBadVersion
	}
	lv.Version = v
	return lv, nil
}

// evaluatePod returns the failing checks of one pod at one level and version.
func evaluatePod(ev psapolicy.Evaluator, lv psaapi.LevelVersion, pod *corev1.Pod) []PolicyCheck {
	var out []PolicyCheck
	for _, r := range ev.EvaluatePod(lv, &pod.ObjectMeta, &pod.Spec) {
		if !r.Allowed {
			out = append(out, PolicyCheck{Reason: r.ForbiddenReason, Detail: r.ForbiddenDetail})
		}
	}
	return out
}

// podEvaluated reports whether admission would still judge the pod: a pod that ran to the
// end is history, not a workload a rollout would recreate.
func podEvaluated(p *corev1.Pod) bool {
	return p.Status.Phase != corev1.PodSucceeded && p.Status.Phase != corev1.PodFailed
}

// violations evaluates every pod at one level and version and returns the failing ones,
// sorted by pod name.
func violations(pods []corev1.Pod, level, version string) ([]PodViolation, error) {
	ev, err := evaluator()
	if err != nil {
		return nil, fmt.Errorf("building the Pod Security evaluator: %w", err)
	}
	lv, err := pssLevelVersion(level, version)
	if err != nil {
		return nil, err
	}
	out := []PodViolation{}
	for i := range pods {
		if !podEvaluated(&pods[i]) {
			continue
		}
		if checks := evaluatePod(ev, lv, &pods[i]); len(checks) > 0 {
			out = append(out, PodViolation{Pod: pods[i].Name, Checks: checks})
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Pod < out[b].Pod })
	return out, nil
}

// strictestLevel is the strictest level every pod meets at version: restricted, baseline
// or privileged.
func strictestLevel(pods []corev1.Pod, version string) (string, error) {
	for _, level := range []string{pssRestricted, pssBaseline} {
		v, err := violations(pods, level, version)
		if err != nil {
			return "", err
		}
		if len(v) == 0 {
			return level, nil
		}
	}
	return pssPrivileged, nil
}
