// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"fmt"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// The workload subject types; each must match an availability-source capability in plugin.yaml.
const (
	deploymentSubjectType  = "k8s_deployment"
	statefulSetSubjectType = "k8s_statefulset"
)

// subjectState is one listed object as the feed records it. Skip drops an object that is not
// a serving subject, which lets the reconcile close its span.
type subjectState struct {
	uid, name, namespace, status, detail string
	skip                                 bool
}

// availabilityKind is one subject type the feed reports: how to read one page of it.
type availabilityKind struct {
	subjectType string
	page        func(ctx context.Context, cs kubernetes.Interface, namespace string, opts metav1.ListOptions) (items []subjectState, next string, err error)
}

// availabilityKinds is every subject type reported per cluster; pods come first.
var availabilityKinds = []availabilityKind{
	{podSubjectType, podPage},
	{deploymentSubjectType, deploymentPage},
	{statefulSetSubjectType, statefulSetPage},
}

// replicaAvailability maps ready against desired replicas onto the host's statuses. A
// workload scaled to zero serves nothing, so it is skipped and its span closes.
func replicaAvailability(desired, ready int32) (status, detail string, skip bool) {
	detail = fmt.Sprintf("%d/%d ready", ready, desired)
	switch {
	case desired <= 0:
		return "", "", true
	case ready >= desired:
		return "up", detail, false
	case ready <= 0:
		return "down", detail, false
	}
	return "degraded", detail, false
}

func desiredReplicas(spec *int32) int32 {
	if spec == nil {
		return 1
	}
	return *spec
}

func podPage(ctx context.Context, cs kubernetes.Interface, namespace string, opts metav1.ListOptions) ([]subjectState, string, error) {
	list, err := cs.CoreV1().Pods(namespace).List(ctx, opts)
	if err != nil {
		return nil, "", err
	}
	out := make([]subjectState, 0, len(list.Items))
	for i := range list.Items {
		pod := &list.Items[i]
		status, detail, skip := podAvailability(pod)
		out = append(out, subjectState{string(pod.UID), pod.Name, pod.Namespace, status, detail, skip})
	}
	return out, list.Continue, nil
}

func deploymentPage(ctx context.Context, cs kubernetes.Interface, namespace string, opts metav1.ListOptions) ([]subjectState, string, error) {
	list, err := cs.AppsV1().Deployments(namespace).List(ctx, opts)
	if err != nil {
		return nil, "", err
	}
	out := make([]subjectState, 0, len(list.Items))
	for i := range list.Items {
		d := &list.Items[i]
		status, detail, skip := replicaAvailability(desiredReplicas(d.Spec.Replicas), d.Status.ReadyReplicas)
		out = append(out, subjectState{string(d.UID), d.Name, d.Namespace, status, detail, skip})
	}
	return out, list.Continue, nil
}

func statefulSetPage(ctx context.Context, cs kubernetes.Interface, namespace string, opts metav1.ListOptions) ([]subjectState, string, error) {
	list, err := cs.AppsV1().StatefulSets(namespace).List(ctx, opts)
	if err != nil {
		return nil, "", err
	}
	out := make([]subjectState, 0, len(list.Items))
	for i := range list.Items {
		s := &list.Items[i]
		status, detail, skip := replicaAvailability(desiredReplicas(s.Spec.Replicas), s.Status.ReadyReplicas)
		out = append(out, subjectState{string(s.UID), s.Name, s.Namespace, status, detail, skip})
	}
	return out, list.Continue, nil
}

// reportClusterKind records every serving subject of one kind in one cluster, following
// continue tokens to the end, then closes the spans of that cluster's subjects it no longer
// has. A list that fails part way returns its error unreconciled: a partial set cannot say
// what is gone, so the caller marks the kind unknown instead.
func reportClusterKind(ctx context.Context, rec availabilityRecorder, cs kubernetes.Interface, c Cluster, k availabilityKind, at time.Time) error {
	if c.EnvironmentID == "" {
		return nil
	}
	ns := metav1.NamespaceAll
	if c.Namespace != "" {
		ns = c.Namespace
	}
	scope := clusterScope(c)
	var present []string
	opts := metav1.ListOptions{Limit: availabilityPageSize}
	for {
		items, next, err := k.page(ctx, cs, ns, opts)
		if err != nil {
			return err
		}
		for _, it := range items {
			if it.skip || it.uid == "" {
				continue
			}
			id := scope + it.uid
			if err := rec.RecordAvailability(ctx, c.EnvironmentID, k.subjectType, id, it.name, it.namespace, it.status, it.detail, at); err != nil {
				return err
			}
			present = append(present, id)
		}
		if next == "" {
			break
		}
		opts.Continue = next
	}
	return rec.ReconcileAvailability(ctx, c.EnvironmentID, k.subjectType, scope, present, at)
}
