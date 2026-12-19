// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
)

// Policy packs: the per-namespace check, the preview and the apply and revert of a pack.
// The check reads, the preview dry-runs and only apply and revert write.

// Bounds of one check, from the design: past them the page says the view is partial.
const (
	policyMaxNamespaces = 200
	policyMaxPods       = 5000
	policyCacheTTL      = 60 * time.Second
)

// managedSelector lists only McHarbor's pack objects.
const managedSelector = labelManagedBy + "=" + labelManagedByMe

// policyClients resolves a cluster to its policyCluster, its id and the namespace a
// namespace-scoped cluster is limited to ("" for the whole cluster).
type policyClients func(ctx context.Context, clusterID string) (policyCluster, string, string, error)

// policyService is the policy half of the plugin.
type policyService struct {
	clients policyClients
	store   *policyStore
	now     func() time.Time
	// log is optional; it records a failure state that could not be saved.
	log pluginLogger

	mu    sync.Mutex
	cache map[string]cachedPolicyOverview
}

type cachedPolicyOverview struct {
	at       time.Time
	overview PolicyOverview
}

func newPolicyService(clients policyClients, store *policyStore) *policyService {
	return &policyService{clients: clients, store: store, now: time.Now, cache: map[string]cachedPolicyOverview{}}
}

// PSSLabels is a namespace's current Pod Security labels.
type PSSLabels struct {
	Enforce        string `json:"enforce,omitempty"`
	EnforceVersion string `json:"enforceVersion,omitempty"`
	Audit          string `json:"audit,omitempty"`
	AuditVersion   string `json:"auditVersion,omitempty"`
	Warn           string `json:"warn,omitempty"`
	WarnVersion    string `json:"warnVersion,omitempty"`
}

func pssLabelsFrom(labels map[string]string) PSSLabels {
	return PSSLabels{
		Enforce: labels[pssLabelPrefix+"enforce"], EnforceVersion: labels[pssLabelPrefix+"enforce-version"],
		Audit: labels[pssLabelPrefix+"audit"], AuditVersion: labels[pssLabelPrefix+"audit-version"],
		Warn: labels[pssLabelPrefix+"warn"], WarnVersion: labels[pssLabelPrefix+"warn-version"],
	}
}

// NamespacePolicy is one row of the Policies page.
type NamespacePolicy struct {
	Name   string    `json:"name"`
	System bool      `json:"system"`
	Labels PSSLabels `json:"labels"`
	Pods   int       `json:"pods"`
	// Level is the strictest level every pod meets; CurrentLevel is what is enforced now.
	Level             string         `json:"level"`
	CurrentLevel      string         `json:"currentLevel"`
	CurrentViolations []PodViolation `json:"currentViolations"`
	TargetViolations  []PodViolation `json:"targetViolations"`
	Coverage          Coverage       `json:"coverage"`
	Packs             []string       `json:"packs"`
	Drift             []string       `json:"drift"`
	// State is the least settled state among the namespace's records (failed, applying,
	// applied), empty without one. Drift is only measured for an applied record, so a failed
	// apply is shown as failed and not as drift.
	State string `json:"state,omitempty"`
}

// worseState returns the less settled of two record states.
func worseState(a, b string) string {
	rank := map[string]int{"": 0, policyStateApplied: 1, policyStateApplying: 2, policyStateFailed: 3}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

// PolicyOverview is the whole check for one cluster.
type PolicyOverview struct {
	ClusterID string `json:"clusterId"`
	// Version is the label value a pack would pin now; empty when discovery failed.
	Version     string             `json:"version"`
	Target      string             `json:"target"`
	CNI         []CNIInfo          `json:"cni"`
	CNIUnknown  bool               `json:"cniUnknown"`
	Truncated   bool               `json:"truncated"`
	Namespaces  []NamespacePolicy  `json:"namespaces"`
	Assignments []PolicyAssignment `json:"assignments"`
	CheckedAt   string             `json:"checkedAt"`
}

// PolicyPackInfo describes one pack to the UI; labels are i18n keys on the page.
type PolicyPackInfo struct {
	Key         string   `json:"key"`
	Kind        string   `json:"kind"`
	Recommended bool     `json:"recommended"`
	Enforces    string   `json:"enforces,omitempty"`
	Denies      bool     `json:"denies"`
	Params      []string `json:"params"`
}

// policyPacks is the catalog the packs route serves.
func policyPacks() []PolicyPackInfo {
	out := []PolicyPackInfo{
		{Key: packPSSBaseline, Kind: policyKindPSS, Recommended: true, Enforces: pssBaseline, Params: []string{}},
		{Key: packPSSRestricted, Kind: policyKindPSS, Enforces: pssRestricted, Params: []string{}},
		{Key: packPSSObserve, Kind: policyKindPSS, Params: []string{}},
	}
	for _, p := range netpolPacks {
		info := PolicyPackInfo{Key: p, Kind: policyKindNetpol, Denies: netpolPackDenies(p), Params: []string{}}
		if p == packFromNamespace {
			info.Params = []string{paramNamespaceLabelKey, paramNamespaceLabelValue}
		}
		out = append(out, info)
	}
	return out
}

// packKind returns the kind of a known pack.
func packKind(pack string) (string, error) {
	switch {
	case isPSSPack(pack):
		return policyKindPSS, nil
	case isNetpolPack(pack):
		return policyKindNetpol, nil
	}
	return "", errPolicyUnknownPack
}

func (s *policyService) invalidate(clusterID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k := range s.cache {
		if strings.HasPrefix(k, clusterID+"|") {
			delete(s.cache, k)
		}
	}
}

// clusterVersion is the version label for the cluster, or "" when it cannot be read.
func clusterVersion(ctx context.Context, c policyCluster) string {
	minor, err := c.serverMinor(ctx)
	if err != nil {
		return ""
	}
	v, err := versionLabel(minor)
	if err != nil {
		return ""
	}
	return v
}

// Overview checks every namespace of a cluster against its current level and target.
func (s *policyService) Overview(ctx context.Context, clusterID, target string) (PolicyOverview, error) {
	if target == "" {
		target = pssRestricted
	}
	if target != pssBaseline && target != pssRestricted {
		return PolicyOverview{}, errPolicyBadLevel
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	c, cluster, scope, err := s.clients(ctx, clusterID)
	if err != nil {
		return PolicyOverview{}, err
	}
	key := cluster + "|" + target
	s.mu.Lock()
	if hit, ok := s.cache[key]; ok && s.now().Sub(hit.at) < policyCacheTTL {
		s.mu.Unlock()
		return hit.overview, nil
	}
	s.mu.Unlock()

	out, err := s.check(ctx, c, cluster, scope, target)
	if err != nil {
		return PolicyOverview{}, err
	}
	s.mu.Lock()
	s.cache[key] = cachedPolicyOverview{at: s.now(), overview: out}
	s.mu.Unlock()
	return out, nil
}

func (s *policyService) check(ctx context.Context, c policyCluster, cluster, scope, target string) (PolicyOverview, error) {
	out := PolicyOverview{ClusterID: cluster, Target: target, Version: clusterVersion(ctx, c), CheckedAt: s.now().UTC().Format(time.RFC3339)}
	var namespaces []corev1.Namespace
	if scope != "" {
		ns, err := c.namespace(ctx, scope)
		if err != nil {
			return out, err
		}
		namespaces = []corev1.Namespace{*ns}
	} else {
		list, more, err := c.namespaces(ctx, policyMaxNamespaces)
		if err != nil {
			return out, err
		}
		namespaces, out.Truncated = list, more
	}
	pods, podsTruncated, err := c.pods(ctx, scope, policyMaxPods)
	if err != nil {
		return out, err
	}
	out.Truncated = out.Truncated || podsTruncated
	policies, err := c.networkPolicies(ctx, scope, "")
	if err != nil {
		return out, err
	}
	if ds, dsErr := c.daemonSets(ctx, "kube-system"); dsErr == nil {
		out.CNI = detectCNI(ds)
	} else {
		out.CNI, out.CNIUnknown = []CNIInfo{}, true
	}
	assignments, err := s.store.list(ctx, cluster)
	if err != nil {
		return out, err
	}
	out.Assignments = assignments

	podsByNS := map[string][]corev1.Pod{}
	for i := range pods {
		podsByNS[pods[i].Namespace] = append(podsByNS[pods[i].Namespace], pods[i])
	}
	policiesByNS := map[string][]networkingv1.NetworkPolicy{}
	for i := range policies {
		policiesByNS[policies[i].Namespace] = append(policiesByNS[policies[i].Namespace], policies[i])
	}
	assignedByNS := map[string][]PolicyAssignment{}
	for _, a := range assignments {
		assignedByNS[a.Namespace] = append(assignedByNS[a.Namespace], a)
	}

	sort.Slice(namespaces, func(a, b int) bool { return namespaces[a].Name < namespaces[b].Name })
	out.Namespaces = make([]NamespacePolicy, 0, len(namespaces))
	for i := range namespaces {
		row, err := namespaceRow(&namespaces[i], podsByNS[namespaces[i].Name], policiesByNS[namespaces[i].Name],
			assignedByNS[namespaces[i].Name], target, out.Version)
		if err != nil {
			return out, err
		}
		out.Namespaces = append(out.Namespaces, row)
	}
	return out, nil
}

// effectiveEnforceLevel is the level admission enforces for a label value: none means
// privileged, and a value PSA cannot parse is enforced as restricted, as the API server does.
func effectiveEnforceLevel(label string) string {
	if label == "" {
		return pssPrivileged
	}
	if validatePSSLevel(label) != nil {
		return pssRestricted
	}
	return label
}

// namespaceRow evaluates one namespace.
func namespaceRow(ns *corev1.Namespace, pods []corev1.Pod, policies []networkingv1.NetworkPolicy,
	assigned []PolicyAssignment, target, version string) (NamespacePolicy, error) {
	row := NamespacePolicy{
		Name: ns.Name, System: isSystemNamespace(ns.Name), Labels: pssLabelsFrom(ns.Labels),
		Coverage: coverageOf(policies), Packs: []string{}, Drift: []string{},
		CurrentViolations: []PodViolation{}, TargetViolations: []PodViolation{},
	}
	for i := range pods {
		if podEvaluated(&pods[i]) {
			row.Pods++
		}
	}
	row.CurrentLevel = effectiveEnforceLevel(row.Labels.Enforce)
	var err error
	if row.CurrentLevel != pssPrivileged {
		if row.CurrentViolations, err = violations(pods, row.CurrentLevel, row.Labels.EnforceVersion); err != nil {
			row.CurrentViolations, err = violations(pods, row.CurrentLevel, "")
			if err != nil {
				return row, err
			}
		}
	}
	if row.TargetViolations, err = violations(pods, target, version); err != nil {
		return row, err
	}
	if row.Level, err = strictestLevel(pods, version); err != nil {
		return row, err
	}
	for _, a := range assigned {
		row.State = worseState(row.State, a.State)
		measure := a.State == policyStateApplied
		switch a.Kind {
		case policyKindPSS:
			row.Packs = append(row.Packs, a.Pack)
			if d := pssDrift(a.Labels, ns.Labels); measure && len(d) > 0 {
				row.Drift = append(row.Drift, d...)
			}
		case policyKindNetpol:
			for _, t := range a.Templates {
				row.Packs = append(row.Packs, t.Pack)
			}
			if measure {
				row.Drift = append(row.Drift, netpolDrift(ns.Name, a.Templates, policies)...)
			}
		}
	}
	return row, nil
}

// PolicyRequest is the body of preview and apply.
type PolicyRequest struct {
	Namespace             string            `json:"namespace"`
	Pack                  string            `json:"pack"`
	Params                map[string]string `json:"params"`
	AcknowledgeViolations bool              `json:"acknowledgeViolations"`
	// ConfirmNamespace is the typed namespace; enforcing over violations and every
	// default-deny pack need it to match.
	ConfirmNamespace string `json:"confirmNamespace"`
	// PreviewToken is the preview's token; apply is refused when the namespace, its pods'
	// findings or its NetworkPolicies moved since that preview.
	PreviewToken string `json:"previewToken"`
}

// PolicyPreview is what apply would do, from a server-side dry run.
type PolicyPreview struct {
	Namespace string            `json:"namespace"`
	Pack      string            `json:"pack"`
	Kind      string            `json:"kind"`
	Enforces  string            `json:"enforces,omitempty"`
	Denies    bool              `json:"denies"`
	Labels    map[string]string `json:"labels,omitempty"`
	Objects   []string          `json:"objects,omitempty"`
	// Warnings are the API server's own dry-run warnings, PSA's existing-pod notices among them.
	Warnings   []string       `json:"warnings"`
	Violations []PodViolation `json:"violations"`
	// Pods is how many running pods the pack affects; Truncated means not all were read.
	Pods      int  `json:"pods"`
	Truncated bool `json:"truncated"`
	// CNI is the network-plugin heuristic, for a network pack's caveat.
	CNI        []CNIInfo `json:"cni"`
	CNIUnknown bool      `json:"cniUnknown"`
	// Refused is set when apply would be refused outright (system namespace).
	Refused bool `json:"refused"`
	// NeedsAcknowledge is set when apply must carry acknowledgeViolations and the typed name.
	NeedsAcknowledge bool   `json:"needsAcknowledge"`
	Version          string `json:"version,omitempty"`
	// Token binds an apply to this preview.
	Token string `json:"token"`
}

// validateRequest checks the namespace and pack and returns the pack's kind.
func validateRequest(req PolicyRequest) (string, error) {
	if err := validateNamespace(req.Namespace); err != nil {
		return "", err
	}
	kind, err := packKind(req.Pack)
	if err != nil {
		return "", err
	}
	if kind == policyKindPSS && len(req.Params) > 0 {
		return "", errPolicyBadParams
	}
	return kind, nil
}

// refusedOn reports whether pack is refused on namespace.
func refusedOn(namespace, pack string) bool {
	if !isSystemNamespace(namespace) {
		return false
	}
	return pssPackEnforces(pack) != "" || netpolPackDenies(pack)
}

// policyPlan is everything a preview shows and an apply writes, read in one pass so the two
// can be compared through its token.
type policyPlan struct {
	kind          string
	ns            *corev1.Namespace
	version       string
	pods          []corev1.Pod
	podsTruncated bool
	live          []networkingv1.NetworkPolicy
	labels        map[string]string
	objs          []networkingv1.NetworkPolicy
	bodies        [][]byte
	violations    []PodViolation
	enforces      string
	token         string
}

// needsAcknowledge reports a plan whose apply needs the acknowledgement and the typed
// namespace: an enforced level over violating pods (or over pods it could not all read), and
// every default-deny pack.
func (p policyPlan) needsAcknowledge(pack string) bool {
	if p.kind == policyKindNetpol {
		return netpolPackDenies(pack)
	}
	return p.enforces != "" && (len(p.violations) > 0 || p.podsTruncated)
}

// runningPods counts the pods admission still judges.
func (p policyPlan) runningPods() int {
	n := 0
	for i := range p.pods {
		if podEvaluated(&p.pods[i]) {
			n++
		}
	}
	return n
}

func buildPlan(ctx context.Context, c policyCluster, req PolicyRequest, kind string) (policyPlan, error) {
	p := policyPlan{kind: kind, violations: []PodViolation{}}
	minor, err := c.serverMinor(ctx)
	if err == nil {
		p.version, err = versionLabel(minor)
	}
	if err != nil && kind == policyKindPSS {
		return p, errors.Join(errPolicyVersionUnknown, err)
	}
	if p.ns, err = c.namespace(ctx, req.Namespace); err != nil {
		return p, err
	}
	if p.pods, p.podsTruncated, err = c.pods(ctx, req.Namespace, policyMaxPods); err != nil {
		return p, err
	}
	if p.live, err = c.networkPolicies(ctx, req.Namespace, ""); err != nil {
		return p, err
	}
	switch kind {
	case policyKindPSS:
		if p.labels, err = pssPackLabels(req.Pack, p.version); err != nil {
			return p, err
		}
		if p.enforces = pssPackEnforces(req.Pack); p.enforces != "" {
			if p.violations, err = violations(p.pods, p.enforces, p.version); err != nil {
				return p, err
			}
		}
	case policyKindNetpol:
		if p.objs, p.bodies, err = netpolBodies(req); err != nil {
			return p, err
		}
	}
	p.token = planToken(req, p)
	return p, nil
}

// planToken hashes what the operator was shown: the namespace's resourceVersion, every
// NetworkPolicy in it, the pack, its parameters, the pinned version and the violating pods.
func planToken(req PolicyRequest, p policyPlan) string {
	h := sha256.New()
	write := func(parts ...string) {
		for _, s := range parts {
			h.Write([]byte(s))
			h.Write([]byte{0})
		}
	}
	write(req.Namespace, p.ns.ResourceVersion, req.Pack, p.version, strconv.FormatBool(p.podsTruncated))
	keys := make([]string, 0, len(req.Params))
	for k := range req.Params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		write("param", k, req.Params[k])
	}
	live := make([]string, 0, len(p.live))
	for i := range p.live {
		live = append(live, p.live[i].Name+"@"+p.live[i].ResourceVersion)
	}
	sort.Strings(live)
	write(live...)
	for _, v := range p.violations {
		write("violation", v.Pod)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// netpolBodies renders the pack objects and their server-side apply bodies.
func netpolBodies(req PolicyRequest) ([]networkingv1.NetworkPolicy, [][]byte, error) {
	objs, err := packObjects(req.Namespace, req.Pack, req.Params)
	if err != nil {
		return nil, nil, err
	}
	bodies := make([][]byte, 0, len(objs))
	for i := range objs {
		b, err := applyBody(&objs[i])
		if err != nil {
			return nil, nil, err
		}
		bodies = append(bodies, b)
	}
	return objs, bodies, nil
}

// applyBody is the server-side apply document: the object without the zero
// creationTimestamp a typed marshal would add.
func applyBody(np *networkingv1.NetworkPolicy) ([]byte, error) {
	m, err := runtime.DefaultUnstructuredConverter.ToUnstructured(np)
	if err != nil {
		return nil, fmt.Errorf("converting network policy: %w", err)
	}
	unstructured.RemoveNestedField(m, "metadata", "creationTimestamp")
	unstructured.RemoveNestedField(m, "status")
	b, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("encoding network policy: %w", err)
	}
	return b, nil
}

// checkForeign refuses when a pack object's name is taken by an object McHarbor did not
// label, and returns the names that already exist as McHarbor's own.
func checkForeign(live []networkingv1.NetworkPolicy, pack string, objs []networkingv1.NetworkPolicy) (map[string]bool, error) {
	byName := map[string]networkingv1.NetworkPolicy{}
	for i := range live {
		byName[live[i].Name] = live[i]
	}
	existing := map[string]bool{}
	for i := range objs {
		got, ok := byName[objs[i].Name]
		if !ok {
			continue
		}
		if !ownedByPack(got.Labels, pack) {
			return nil, errPolicyForeignObject
		}
		existing[objs[i].Name] = true
	}
	return existing, nil
}

// applyOrder applies a pack's allow objects before its deny objects, so a failure part way
// through never leaves a namespace denied without its DNS allowance.
func applyOrder(objs []networkingv1.NetworkPolicy) []int {
	order := make([]int, 0, len(objs))
	for i := range objs {
		if len(objs[i].Spec.Ingress) > 0 || len(objs[i].Spec.Egress) > 0 {
			order = append(order, i)
		}
	}
	for i := range objs {
		if len(objs[i].Spec.Ingress) == 0 && len(objs[i].Spec.Egress) == 0 {
			order = append(order, i)
		}
	}
	return order
}

// Preview dry-runs a pack. A refused or invalid request is still answered where it can be,
// so the dialog can say why.
func (s *policyService) Preview(ctx context.Context, clusterID string, req PolicyRequest) (PolicyPreview, string, error) {
	kind, err := validateRequest(req)
	if err != nil {
		return PolicyPreview{}, "", err
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	c, cluster, _, err := s.clients(ctx, clusterID)
	if err != nil {
		return PolicyPreview{}, "", err
	}
	out := PolicyPreview{Namespace: req.Namespace, Pack: req.Pack, Kind: kind, Warnings: []string{}, Violations: []PodViolation{},
		Refused: refusedOn(req.Namespace, req.Pack), Denies: netpolPackDenies(req.Pack), CNI: []CNIInfo{}}
	plan, err := buildPlan(ctx, c, req, kind)
	if err != nil {
		return out, cluster, err
	}
	out.Enforces, out.Labels, out.Version, out.Violations = plan.enforces, plan.labels, plan.version, plan.violations
	out.Pods, out.Truncated, out.Token = plan.runningPods(), plan.podsTruncated, plan.token
	out.NeedsAcknowledge = plan.needsAcknowledge(req.Pack)
	for i := range plan.objs {
		out.Objects = append(out.Objects, plan.objs[i].Name)
	}
	if kind == policyKindNetpol {
		if ds, dsErr := c.daemonSets(ctx, "kube-system"); dsErr == nil {
			out.CNI = detectCNI(ds)
		} else {
			out.CNIUnknown = true
		}
	}
	if out.Refused {
		return out, cluster, nil
	}
	switch kind {
	case policyKindPSS:
		warnings, err := c.patchNamespace(ctx, req.Namespace, pssApplyPatch(plan.ns.ResourceVersion, plan.labels), true)
		if err != nil {
			return out, cluster, err
		}
		out.Warnings = append(out.Warnings, warnings...)
	case policyKindNetpol:
		if _, err := checkForeign(plan.live, req.Pack, plan.objs); err != nil {
			return out, cluster, err
		}
		for _, i := range applyOrder(plan.objs) {
			warnings, err := c.applyNetworkPolicy(ctx, req.Namespace, plan.objs[i].Name, plan.bodies[i], true)
			if err != nil {
				return out, cluster, err
			}
			out.Warnings = append(out.Warnings, warnings...)
		}
	}
	return out, cluster, nil
}

// PolicyApplied is what an apply did.
type PolicyApplied struct {
	Namespace  string   `json:"namespace"`
	Pack       string   `json:"pack"`
	Kind       string   `json:"kind"`
	Enforces   string   `json:"enforces,omitempty"`
	Violations int      `json:"violations"`
	Objects    []string `json:"objects,omitempty"`
	Warnings   []string `json:"warnings"`
}

// Apply writes a pack and records it. Enforcing over violations needs the acknowledgement
// and the typed namespace; enforce and default-deny packs are refused on system namespaces.
func (s *policyService) Apply(ctx context.Context, clusterID, user string, req PolicyRequest) (PolicyApplied, string, error) {
	kind, err := validateRequest(req)
	if err != nil {
		return PolicyApplied{}, "", err
	}
	if refusedOn(req.Namespace, req.Pack) {
		return PolicyApplied{}, "", errPolicySystemNamespace
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	c, cluster, _, err := s.clients(ctx, clusterID)
	if err != nil {
		return PolicyApplied{}, "", err
	}
	defer s.invalidate(cluster)
	plan, err := buildPlan(ctx, c, req, kind)
	if err != nil {
		return PolicyApplied{}, cluster, err
	}
	if req.PreviewToken == "" || req.PreviewToken != plan.token {
		return PolicyApplied{}, cluster, errPolicyPreviewStale
	}
	if plan.needsAcknowledge(req.Pack) && (!req.AcknowledgeViolations || req.ConfirmNamespace != req.Namespace) {
		return PolicyApplied{}, cluster, errPolicyUnacknowledged
	}
	out := PolicyApplied{Namespace: req.Namespace, Pack: req.Pack, Kind: kind, Warnings: []string{},
		Enforces: plan.enforces, Violations: len(plan.violations)}
	switch kind {
	case policyKindPSS:
		err = s.applyPSS(ctx, c, cluster, user, req, plan, &out)
	case policyKindNetpol:
		err = s.applyNetpol(ctx, c, cluster, user, req, plan, &out)
	}
	return out, cluster, err
}

// applyPSS records the assignment as applying, patches the labels, then marks it applied. If
// the record cannot be completed the labels are patched back to what they were just before,
// and the record is left failed so revert can still undo whatever the cluster holds.
func (s *policyService) applyPSS(ctx context.Context, c policyCluster, cluster, user string, req PolicyRequest, plan policyPlan, out *PolicyApplied) error {
	existing, found, err := s.store.get(ctx, cluster, req.Namespace, policyKindPSS)
	if err != nil {
		return err
	}
	before := pssLabelsOf(plan.ns.Labels)
	previous := before
	if found {
		previous = existing.Previous
	}
	rec := PolicyAssignment{ClusterID: cluster, Namespace: req.Namespace, Kind: policyKindPSS, Pack: req.Pack,
		Labels: plan.labels, Previous: previous, AppliedBy: user, State: policyStateApplying}
	final := rec
	if found && hasGoodRecord(existing) {
		rec.Pack, rec.Labels, rec.AppliedBy = existing.Pack, existing.Labels, existing.AppliedBy
		rec.Attempt = &policyAttempt{Pack: req.Pack, Labels: plan.labels}
	}
	if err := s.store.put(ctx, rec); err != nil {
		return err
	}
	warnings, err := c.patchNamespace(ctx, req.Namespace, pssApplyPatch(plan.ns.ResourceVersion, plan.labels), false)
	if err != nil {
		s.markFailed(ctx, cluster, req.Namespace, policyKindPSS)
		if apierrors.IsConflict(err) {
			return errors.Join(errPolicyConflict, err)
		}
		return err
	}
	out.Warnings = append(out.Warnings, warnings...)
	if err := s.store.complete(ctx, final); err != nil {
		rollbackErr := s.rollbackLabels(ctx, c, req.Namespace, before)
		s.markFailed(ctx, cluster, req.Namespace, policyKindPSS)
		return errors.Join(err, rollbackErr)
	}
	return nil
}

// rollbackLabels patches the six PSS labels back to before, at the namespace's current version.
func (s *policyService) rollbackLabels(ctx context.Context, c policyCluster, namespace string, before map[string]string) error {
	ctx, cancel := cleanupContext(ctx)
	defer cancel()
	ns, err := c.namespace(ctx, namespace)
	if err != nil {
		return fmt.Errorf("rolling back Pod Security labels: %w", err)
	}
	if _, err := c.patchNamespace(ctx, namespace, pssRevertPatch(ns.ResourceVersion, before), false); err != nil {
		return fmt.Errorf("rolling back Pod Security labels: %w", err)
	}
	return nil
}

// markFailed leaves the record failed; a store that cannot write that either keeps applying,
// which revert treats the same.
func (s *policyService) markFailed(ctx context.Context, cluster, namespace, kind string) {
	ctx, cancel := cleanupContext(ctx)
	defer cancel()
	if err := s.store.setState(ctx, cluster, namespace, kind, policyStateFailed); err != nil && s.log != nil {
		s.log.Error("kubernetes: marking a policy assignment failed did not save", "cluster", cluster,
			"namespace", namespace, "kind", kind, "error", err)
	}
}

// applyNetpol records the assignment as applying, applies the pack's allow objects before
// its deny objects, then marks it applied. On any failure the objects this attempt created
// are deleted again, deny first, and the record is left failed.
func (s *policyService) applyNetpol(ctx context.Context, c policyCluster, cluster, user string, req PolicyRequest, plan policyPlan, out *PolicyApplied) error {
	existed, err := checkForeign(plan.live, req.Pack, plan.objs)
	if err != nil {
		return err
	}
	existing, found, err := s.store.get(ctx, cluster, req.Namespace, policyKindNetpol)
	if err != nil {
		return err
	}
	params, err := validateNetpolParams(req.Pack, req.Params)
	if err != nil {
		return err
	}
	templates := withTemplate(existing.Templates, netpolTemplate{Pack: req.Pack, Params: params})
	final := PolicyAssignment{ClusterID: cluster, Namespace: req.Namespace, Kind: policyKindNetpol,
		Pack: templatePacks(templates), Templates: templates, AppliedBy: user}
	rec := final
	rec.State = policyStateApplying
	if found && hasGoodRecord(existing) {
		rec.Pack, rec.Templates, rec.AppliedBy = existing.Pack, existing.Templates, existing.AppliedBy
		rec.Attempt = &policyAttempt{Pack: final.Pack, Templates: templates}
	}
	if err := s.store.put(ctx, rec); err != nil {
		return err
	}
	var created []string
	fail := func(cause error) error {
		var rollback []error
		// The request context may be spent by now; the rollback gets its own bounded one.
		ctx, cancel := cleanupContext(ctx)
		defer cancel()
		for i := len(created) - 1; i >= 0; i-- {
			if err := c.deleteNetworkPolicy(ctx, req.Namespace, created[i]); err != nil && !apierrors.IsNotFound(err) {
				rollback = append(rollback, err)
			}
		}
		s.markFailed(ctx, cluster, req.Namespace, policyKindNetpol)
		return errors.Join(append([]error{cause}, rollback...)...)
	}
	for _, i := range applyOrder(plan.objs) {
		name := plan.objs[i].Name
		warnings, err := c.applyNetworkPolicy(ctx, req.Namespace, name, plan.bodies[i], false)
		if err != nil {
			return fail(err)
		}
		if !existed[name] {
			created = append(created, name)
		}
		out.Objects = append(out.Objects, name)
		out.Warnings = append(out.Warnings, warnings...)
	}
	if err := s.store.complete(ctx, final); err != nil {
		return fail(err)
	}
	return nil
}

// cleanupContext is a fresh bounded context for undoing a failed apply; it keeps the
// request's values but not its deadline, which a timeout may already have spent.
func cleanupContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), requestTimeout)
}

// hasGoodRecord reports whether a stored assignment still holds a pack that was applied
// successfully, which a failed re-apply must not overwrite.
func hasGoodRecord(a PolicyAssignment) bool {
	return a.State == policyStateApplied || a.Attempt != nil
}

// attemptObjects is what a revert may delete for a record: the objects of its last good
// templates plus those of a failed attempt, which may have left some behind.
func attemptObjects(namespace string, a PolicyAssignment, pack string) map[string]string {
	out := recordedObjects(namespace, a.Templates, pack)
	if a.Attempt != nil {
		for name, p := range recordedObjects(namespace, a.Attempt.Templates, pack) {
			out[name] = p
		}
	}
	return out
}

// withTemplate adds or replaces t in a template set, keeping pack order stable.
func withTemplate(list []netpolTemplate, t netpolTemplate) []netpolTemplate {
	out := make([]netpolTemplate, 0, len(list)+1)
	for _, cur := range list {
		if cur.Pack != t.Pack {
			out = append(out, cur)
		}
	}
	out = append(out, t)
	sort.Slice(out, func(a, b int) bool { return out[a].Pack < out[b].Pack })
	return out
}

// withoutTemplate drops pack, or every template when pack is empty.
func withoutTemplate(list []netpolTemplate, pack string) []netpolTemplate {
	out := []netpolTemplate{}
	for _, cur := range list {
		if pack != "" && cur.Pack != pack {
			out = append(out, cur)
		}
	}
	return out
}

func templatePacks(list []netpolTemplate) string {
	names := make([]string, 0, len(list))
	for _, t := range list {
		names = append(names, t.Pack)
	}
	return strings.Join(names, ",")
}

// RevertRequest is the body of revert. Pack narrows a network revert to one pack.
type RevertRequest struct {
	Namespace string `json:"namespace"`
	Kind      string `json:"kind"`
	Pack      string `json:"pack"`
}

// PolicyReverted is what a revert did.
type PolicyReverted struct {
	Namespace string   `json:"namespace"`
	Kind      string   `json:"kind"`
	Pack      string   `json:"pack,omitempty"`
	Deleted   []string `json:"deleted,omitempty"`
}

// Revert undoes a pack, from a record in any state (applied, applying or failed): PSS puts
// the labels back as they were before the first apply; a network revert deletes only the
// objects the record renders, and only while they still carry both pack labels.
func (s *policyService) Revert(ctx context.Context, clusterID string, req RevertRequest) (PolicyReverted, string, error) {
	if err := validateNamespace(req.Namespace); err != nil {
		return PolicyReverted{}, "", err
	}
	if req.Kind != policyKindPSS && req.Kind != policyKindNetpol {
		return PolicyReverted{}, "", errPolicyUnknownPack
	}
	if req.Pack != "" && (req.Kind != policyKindNetpol || !isNetpolPack(req.Pack)) {
		return PolicyReverted{}, "", errPolicyUnknownPack
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	c, cluster, _, err := s.clients(ctx, clusterID)
	if err != nil {
		return PolicyReverted{}, "", err
	}
	defer s.invalidate(cluster)
	existing, found, err := s.store.get(ctx, cluster, req.Namespace, req.Kind)
	if err != nil {
		return PolicyReverted{}, cluster, err
	}
	if !found {
		return PolicyReverted{}, cluster, errPolicyNotAssigned
	}
	out := PolicyReverted{Namespace: req.Namespace, Kind: req.Kind, Pack: req.Pack}
	if req.Kind == policyKindPSS {
		ns, err := c.namespace(ctx, req.Namespace)
		if err != nil {
			return out, cluster, err
		}
		if _, err := c.patchNamespace(ctx, req.Namespace, pssRevertPatch(ns.ResourceVersion, existing.Previous), false); err != nil {
			if apierrors.IsConflict(err) {
				return out, cluster, errors.Join(errPolicyConflict, err)
			}
			return out, cluster, err
		}
		return out, cluster, s.store.remove(ctx, cluster, req.Namespace, policyKindPSS)
	}
	live, err := c.networkPolicies(ctx, req.Namespace, managedSelector)
	if err != nil {
		return out, cluster, err
	}
	for _, name := range revertTargets(live, attemptObjects(req.Namespace, existing, req.Pack)) {
		if err := c.deleteNetworkPolicy(ctx, req.Namespace, name); err != nil && !apierrors.IsNotFound(err) {
			return out, cluster, err
		}
		out.Deleted = append(out.Deleted, name)
	}
	remaining := withoutTemplate(existing.Templates, req.Pack)
	if len(remaining) == 0 {
		return out, cluster, s.store.remove(ctx, cluster, req.Namespace, policyKindNetpol)
	}
	// The revert deleted whatever the failed attempt left of the named pack; the record is
	// the remaining good set again.
	existing.Attempt, existing.State = nil, policyStateApplied
	existing.Templates, existing.Pack = remaining, templatePacks(remaining)
	return out, cluster, s.store.put(ctx, existing)
}

// Drift reads only the namespaces that carry an assignment, for the alert condition: one
// namespace read and one labelled network-policy list each.
func (s *policyService) Drift(ctx context.Context, clusterID string) (map[string][]string, error) {
	c, cluster, _, err := s.clients(ctx, clusterID)
	if err != nil {
		return nil, err
	}
	assignments, err := s.store.list(ctx, cluster)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, a := range assignments {
		if a.State != policyStateApplied {
			continue
		}
		var drift []string
		switch a.Kind {
		case policyKindPSS:
			ns, err := c.namespace(ctx, a.Namespace)
			if err != nil {
				return nil, err
			}
			drift = pssDrift(a.Labels, ns.Labels)
		case policyKindNetpol:
			live, err := c.networkPolicies(ctx, a.Namespace, managedSelector)
			if err != nil {
				return nil, err
			}
			drift = netpolDrift(a.Namespace, a.Templates, live)
		}
		out[a.Namespace] = append(out[a.Namespace], drift...)
	}
	return out, nil
}
