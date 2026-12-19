// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"fmt"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

// policyCluster is every Kubernetes call the policy packs make, so a test can stand in for
// the API server. A dry run goes through the same call with dryRun set and returns the
// API server's warnings, which is where Pod Security Admission reports existing pods.
type policyCluster interface {
	serverMinor(ctx context.Context) (int, error)
	namespaces(ctx context.Context, limit int64) ([]corev1.Namespace, bool, error)
	namespace(ctx context.Context, name string) (*corev1.Namespace, error)
	pods(ctx context.Context, namespace string, limit int64) ([]corev1.Pod, bool, error)
	networkPolicies(ctx context.Context, namespace, selector string) ([]networkingv1.NetworkPolicy, error)
	daemonSets(ctx context.Context, namespace string) ([]appsv1.DaemonSet, error)
	patchNamespace(ctx context.Context, name string, body []byte, dryRun bool) ([]string, error)
	applyNetworkPolicy(ctx context.Context, namespace, name string, body []byte, dryRun bool) ([]string, error)
	deleteNetworkPolicy(ctx context.Context, namespace, name string) error
}

// policyPageSize is one list page; lists stop at the caller's limit.
const policyPageSize = 500

// kubePolicyCluster is the live policyCluster over one cluster's clientset.
type kubePolicyCluster struct {
	cs kubernetes.Interface
}

func (k kubePolicyCluster) serverMinor(_ context.Context) (int, error) {
	info, err := k.cs.Discovery().ServerVersion()
	if err != nil {
		return 0, fmt.Errorf("reading the server version: %w", err)
	}
	return parseServerMinor(info.Major, info.Minor)
}

// namespaces lists up to limit namespaces and reports whether there were more.
func (k kubePolicyCluster) namespaces(ctx context.Context, limit int64) ([]corev1.Namespace, bool, error) {
	list, err := k.cs.CoreV1().Namespaces().List(ctx, metav1.ListOptions{Limit: limit})
	if err != nil {
		return nil, false, policyCallError(err, "list", "namespaces")
	}
	return list.Items, list.Continue != "", nil
}

func (k kubePolicyCluster) namespace(ctx context.Context, name string) (*corev1.Namespace, error) {
	ns, err := k.cs.CoreV1().Namespaces().Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, policyCallError(err, "get", "namespaces")
	}
	return ns, nil
}

// pods pages through up to limit pods ("" is every namespace) and reports truncation.
func (k kubePolicyCluster) pods(ctx context.Context, namespace string, limit int64) ([]corev1.Pod, bool, error) {
	var out []corev1.Pod
	opts := metav1.ListOptions{Limit: min(policyPageSize, limit)}
	for {
		list, err := k.cs.CoreV1().Pods(namespace).List(ctx, opts)
		if err != nil {
			return nil, false, policyCallError(err, "list", "pods")
		}
		out = append(out, list.Items...)
		if list.Continue == "" {
			return out, false, nil
		}
		if int64(len(out)) >= limit {
			return out[:limit], true, nil
		}
		opts.Continue = list.Continue
	}
}

func (k kubePolicyCluster) networkPolicies(ctx context.Context, namespace, selector string) ([]networkingv1.NetworkPolicy, error) {
	list, err := k.cs.NetworkingV1().NetworkPolicies(namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return nil, policyCallError(err, "list", "networkpolicies.networking.k8s.io")
	}
	return list.Items, nil
}

func (k kubePolicyCluster) daemonSets(ctx context.Context, namespace string) ([]appsv1.DaemonSet, error) {
	list, err := k.cs.AppsV1().DaemonSets(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, policyCallError(err, "list", "daemonsets.apps")
	}
	return list.Items, nil
}

// patchNamespace sends a JSON merge patch through the core REST client, which is the only
// way to read the response's warnings.
func (k kubePolicyCluster) patchNamespace(ctx context.Context, name string, body []byte, dryRun bool) ([]string, error) {
	req := k.cs.CoreV1().RESTClient().Patch(types.MergePatchType).Resource("namespaces").Name(name).Body(body)
	if dryRun {
		req = req.Param("dryRun", metav1.DryRunAll)
	}
	res := req.Do(ctx)
	return warningTexts(res), policyCallError(res.Error(), "patch", "namespaces")
}

// applyNetworkPolicy server-side applies one pack object as field manager mcharbor.
func (k kubePolicyCluster) applyNetworkPolicy(ctx context.Context, namespace, name string, body []byte, dryRun bool) ([]string, error) {
	req := k.cs.NetworkingV1().RESTClient().Patch(types.ApplyPatchType).
		Namespace(namespace).Resource("networkpolicies").Name(name).
		Param("fieldManager", gitopsFieldManager).Param("force", "true").Body(body)
	if dryRun {
		req = req.Param("dryRun", metav1.DryRunAll)
	}
	res := req.Do(ctx)
	return warningTexts(res), policyCallError(res.Error(), "patch", "networkpolicies.networking.k8s.io")
}

func (k kubePolicyCluster) deleteNetworkPolicy(ctx context.Context, namespace, name string) error {
	err := k.cs.NetworkingV1().NetworkPolicies(namespace).Delete(ctx, name, metav1.DeleteOptions{})
	return policyCallError(err, "delete", "networkpolicies.networking.k8s.io")
}

// policyCallError names the verb and resource a Forbidden lacks, and wraps anything else
// with the call it came from. A nil error stays nil.
func policyCallError(err error, verb, resource string) error {
	if err == nil {
		return nil
	}
	if apierrors.IsForbidden(err) {
		return &gitopsAccessError{Verb: verb, Resource: resource, err: err}
	}
	return fmt.Errorf("%s %s: %w", verb, resource, err)
}

func warningTexts(res rest.Result) []string {
	out := []string{}
	for _, w := range res.Warnings() {
		out = append(out, w.Text)
	}
	return out
}
