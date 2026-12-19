// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"sort"
	"strconv"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/apimachinery/pkg/util/validation"
)

// Network-policy packs: the plugin-owned templates, the objects they render, coverage per
// namespace, the CNI heuristic and the revert selection. Every object a pack writes carries
// both pack labels, and revert deletes nothing that does not.

// The network-policy packs.
const (
	packDenyIngress   = "default-deny-ingress"
	packDenyEgress    = "default-deny-egress"
	packSameNamespace = "allow-same-namespace"
	packFromNamespace = "allow-from-namespace"
)

// The labels on every pack object. Revert selects on both and then checks both again.
const (
	labelManagedBy   = "app.kubernetes.io/managed-by"
	labelManagedByMe = "mcharbor"
	labelPolicyPack  = "mcharbor.io/policy-pack"
	packObjectPrefix = "mcharbor-pack-"
)

// Parameter names of allow-from-namespace.
const (
	paramNamespaceLabelKey   = "namespaceLabelKey"
	paramNamespaceLabelValue = "namespaceLabelValue"
)

// netpolPacks lists the network-policy packs in display order.
var netpolPacks = []string{packDenyIngress, packDenyEgress, packSameNamespace, packFromNamespace}

// isNetpolPack reports whether pack is a network-policy pack.
func isNetpolPack(pack string) bool {
	for _, p := range netpolPacks {
		if p == pack {
			return true
		}
	}
	return false
}

// netpolPackDenies reports a pack that isolates pods; like an enforce, it is refused on
// system and McHarbor namespaces, where a default-deny cuts the control plane's own traffic.
func netpolPackDenies(pack string) bool {
	return pack == packDenyIngress || pack == packDenyEgress
}

// clusterDNSSelector is how CoreDNS and kube-dns pods are labelled in kube-system by
// kubeadm, k3s, EKS, GKE and AKS alike.
var clusterDNSSelector = map[string]string{"k8s-app": "kube-dns"}

// packObjectName is mcharbor-pack-<pack>-<n>, n counting from 1.
func packObjectName(pack string, n int) string {
	return packObjectPrefix + pack + "-" + strconv.Itoa(n)
}

// validateNetpolParams checks the parameters a pack takes; only allow-from-namespace takes
// any, and both must be a valid label key and value.
func validateNetpolParams(pack string, params map[string]string) (map[string]string, error) {
	if pack != packFromNamespace {
		if len(params) > 0 {
			return nil, errPolicyBadParams
		}
		return map[string]string{}, nil
	}
	if len(params) != 2 {
		return nil, errPolicyBadParams
	}
	key := strings.TrimSpace(params[paramNamespaceLabelKey])
	value := strings.TrimSpace(params[paramNamespaceLabelValue])
	if key == "" || value == "" || len(validation.IsQualifiedName(key)) > 0 || len(validation.IsValidLabelValue(value)) > 0 {
		return nil, errPolicyBadParams
	}
	return map[string]string{paramNamespaceLabelKey: key, paramNamespaceLabelValue: value}, nil
}

// packObjects renders a pack's NetworkPolicies for one namespace. Params are validated.
func packObjects(namespace, pack string, params map[string]string) ([]networkingv1.NetworkPolicy, error) {
	params, err := validateNetpolParams(pack, params)
	if err != nil {
		return nil, err
	}
	meta := func(n int) metav1.ObjectMeta {
		return metav1.ObjectMeta{
			Name:      packObjectName(pack, n),
			Namespace: namespace,
			Labels:    map[string]string{labelManagedBy: labelManagedByMe, labelPolicyPack: pack},
		}
	}
	tm := metav1.TypeMeta{APIVersion: "networking.k8s.io/v1", Kind: "NetworkPolicy"}
	all := metav1.LabelSelector{}
	switch pack {
	case packDenyIngress:
		return []networkingv1.NetworkPolicy{{TypeMeta: tm, ObjectMeta: meta(1), Spec: networkingv1.NetworkPolicySpec{
			PodSelector: all, PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress},
		}}}, nil
	case packDenyEgress:
		udp, tcp := corev1.ProtocolUDP, corev1.ProtocolTCP
		dns := intstr.FromInt32(53)
		return []networkingv1.NetworkPolicy{
			{TypeMeta: tm, ObjectMeta: meta(1), Spec: networkingv1.NetworkPolicySpec{
				PodSelector: all, PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeEgress},
			}},
			{TypeMeta: tm, ObjectMeta: meta(2), Spec: networkingv1.NetworkPolicySpec{
				PodSelector: all,
				PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeEgress},
				Egress: []networkingv1.NetworkPolicyEgressRule{{
					To: []networkingv1.NetworkPolicyPeer{{
						NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{corev1.LabelMetadataName: "kube-system"}},
						PodSelector:       &metav1.LabelSelector{MatchLabels: clusterDNSSelector},
					}},
					Ports: []networkingv1.NetworkPolicyPort{{Protocol: &udp, Port: &dns}, {Protocol: &tcp, Port: &dns}},
				}},
			}},
		}, nil
	case packSameNamespace:
		return []networkingv1.NetworkPolicy{{TypeMeta: tm, ObjectMeta: meta(1), Spec: networkingv1.NetworkPolicySpec{
			PodSelector: all,
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress},
			Ingress:     []networkingv1.NetworkPolicyIngressRule{{From: []networkingv1.NetworkPolicyPeer{{PodSelector: &metav1.LabelSelector{}}}}},
		}}}, nil
	case packFromNamespace:
		return []networkingv1.NetworkPolicy{{TypeMeta: tm, ObjectMeta: meta(1), Spec: networkingv1.NetworkPolicySpec{
			PodSelector: all,
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress},
			Ingress: []networkingv1.NetworkPolicyIngressRule{{From: []networkingv1.NetworkPolicyPeer{{
				NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{
					params[paramNamespaceLabelKey]: params[paramNamespaceLabelValue],
				}},
			}}}},
		}}}, nil
	}
	return nil, errPolicyUnknownPack
}

// ownedByPack reports whether an object carries both pack labels, for pack or, when pack
// is empty, for any pack. Nothing without both labels is ever McHarbor's to delete.
func ownedByPack(labels map[string]string, pack string) bool {
	if labels[labelManagedBy] != labelManagedByMe {
		return false
	}
	got, ok := labels[labelPolicyPack]
	if !ok || got == "" {
		return false
	}
	return pack == "" || got == pack
}

// recordedObjects is every object name a stored template set renders (for one pack, or all
// when pack is empty), mapped to the pack that renders it.
func recordedObjects(namespace string, templates []netpolTemplate, pack string) map[string]string {
	out := map[string]string{}
	for _, t := range templates {
		if pack != "" && t.Pack != pack {
			continue
		}
		objs, err := packObjects(namespace, t.Pack, t.Params)
		if err != nil {
			continue
		}
		for i := range objs {
			out[objs[i].Name] = t.Pack
		}
	}
	return out
}

// revertTargets is the names revert may delete. A name must carry the mcharbor-pack- prefix,
// be one the stored record renders, and still carry both labels of the pack that renders it;
// labels alone never select an object.
func revertTargets(policies []networkingv1.NetworkPolicy, recorded map[string]string) []string {
	var out []string
	for i := range policies {
		name := policies[i].Name
		pack, isRecorded := recorded[name]
		if strings.HasPrefix(name, packObjectPrefix) && isRecorded && ownedByPack(policies[i].Labels, pack) {
			out = append(out, name)
		}
	}
	// Deny objects (no allow rules) go first, so a failure part way never leaves a namespace
	// denied with its allowances already gone; the order is stable by name within each group.
	isDeny := map[string]bool{}
	for i := range policies {
		isDeny[policies[i].Name] = len(policies[i].Spec.Ingress) == 0 && len(policies[i].Spec.Egress) == 0
	}
	sort.Slice(out, func(a, b int) bool {
		if isDeny[out[a]] != isDeny[out[b]] {
			return isDeny[out[a]]
		}
		return out[a] < out[b]
	})
	return out
}

// selectsAllPods reports a podSelector of {}.
func selectsAllPods(s metav1.LabelSelector) bool {
	return len(s.MatchLabels) == 0 && len(s.MatchExpressions) == 0
}

// policyDirections is the directions a policy isolates, with the API server's defaulting:
// no policyTypes means Ingress, plus Egress when egress rules are present.
func policyDirections(p networkingv1.NetworkPolicy) (ingress, egress bool) {
	if len(p.Spec.PolicyTypes) == 0 {
		return true, len(p.Spec.Egress) > 0
	}
	for _, t := range p.Spec.PolicyTypes {
		switch t {
		case networkingv1.PolicyTypeIngress:
			ingress = true
		case networkingv1.PolicyTypeEgress:
			egress = true
		}
	}
	return ingress, egress
}

// Coverage says whether every pod of a namespace is isolated in each direction: a policy
// selecting all pods for a direction makes that direction default-deny, whatever it allows.
type Coverage struct {
	IngressDefaultDeny bool `json:"ingressDefaultDeny"`
	EgressDefaultDeny  bool `json:"egressDefaultDeny"`
}

// coverageOf computes one namespace's coverage from its policies.
func coverageOf(policies []networkingv1.NetworkPolicy) Coverage {
	var c Coverage
	for i := range policies {
		if !selectsAllPods(policies[i].Spec.PodSelector) {
			continue
		}
		in, out := policyDirections(policies[i])
		c.IngressDefaultDeny = c.IngressDefaultDeny || in
		c.EgressDefaultDeny = c.EgressDefaultDeny || out
	}
	return c
}

// netpolTemplate is one applied network pack in an assignment's spec.
type netpolTemplate struct {
	Pack   string            `json:"pack"`
	Params map[string]string `json:"params,omitempty"`
}

// netpolDrift names every pack object that is missing, lost a label or whose spec moved.
func netpolDrift(namespace string, spec []netpolTemplate, live []networkingv1.NetworkPolicy) []string {
	byName := map[string]networkingv1.NetworkPolicy{}
	for i := range live {
		byName[live[i].Name] = live[i]
	}
	var out []string
	for _, t := range spec {
		want, err := packObjects(namespace, t.Pack, t.Params)
		if err != nil {
			out = append(out, t.Pack)
			continue
		}
		for i := range want {
			got, ok := byName[want[i].Name]
			if !ok || !ownedByPack(got.Labels, t.Pack) || !equality.Semantic.DeepEqual(got.Spec, want[i].Spec) {
				out = append(out, want[i].Name)
			}
		}
	}
	return out
}

// CNIInfo is one network plugin found by its DaemonSet in kube-system. EnforcesPolicy is
// false for a plugin known to ignore NetworkPolicy.
type CNIInfo struct {
	Name           string `json:"name"`
	EnforcesPolicy bool   `json:"enforcesPolicy"`
}

// knownCNIs maps a kube-system DaemonSet name to its network plugin. A heuristic: the
// names are the upstream manifests' defaults, and a renamed DaemonSet is not found.
var knownCNIs = map[string]CNIInfo{
	"calico-node":     {Name: "Calico", EnforcesPolicy: true},
	"cilium":          {Name: "Cilium", EnforcesPolicy: true},
	"canal":           {Name: "Canal", EnforcesPolicy: true},
	"weave-net":       {Name: "Weave Net", EnforcesPolicy: true},
	"antrea-agent":    {Name: "Antrea", EnforcesPolicy: true},
	"kube-router":     {Name: "kube-router", EnforcesPolicy: true},
	"kube-flannel-ds": {Name: "Flannel", EnforcesPolicy: false},
	"kube-flannel":    {Name: "Flannel", EnforcesPolicy: false},
	"aws-node":        {Name: "Amazon VPC CNI", EnforcesPolicy: false},
}

// detectCNI names the network plugins whose DaemonSets are present, sorted and unique.
func detectCNI(daemonSets []appsv1.DaemonSet) []CNIInfo {
	seen := map[string]bool{}
	out := []CNIInfo{}
	for i := range daemonSets {
		info, ok := knownCNIs[daemonSets[i].Name]
		if !ok || seen[info.Name] {
			continue
		}
		seen[info.Name] = true
		out = append(out, info)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out
}
