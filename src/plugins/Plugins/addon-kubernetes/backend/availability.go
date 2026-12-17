// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"sync"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// Pod availability history.
//
// The host keeps the spans; this plugin only says what each pod is doing. It reaches the
// host's recorder by asserting availabilityRecorder on its Lifecycle handle, an interface
// declared here with builtin types only, so no shared package and no built .so changes.
// podSubjectType must match the availability-source capability in plugin.yaml.
//
// A pod's subject id is "<cluster id>/<pod uid>" and each cluster reconciles and marks
// only its own "<cluster id>/" scope, so two clusters linked to one environment never
// close each other's pods.

const (
	podSubjectType       = "k8s_pod"
	availabilityInterval = time.Minute
	availabilityTimeout  = 45 * time.Second
	// availabilityPageSize is one List page; the feed follows continue tokens to the end,
	// so a cluster of any size is recorded and reconciled whole.
	availabilityPageSize = 500
)

// availabilityRecorder is the host's recorder as this plugin sees it.
type availabilityRecorder interface {
	AvailabilityActive() bool
	RecordAvailability(ctx context.Context, environmentID, subjectType, subjectID, subjectName, groupKey, status, detail string, at time.Time) error
	ReconcileAvailability(ctx context.Context, environmentID, subjectType, scope string, present []string, at time.Time) error
	MarkAvailabilityUnknown(ctx context.Context, environmentID, subjectType, scope, detail string, at time.Time) error
	ReconcileAvailabilityScopes(ctx context.Context, subjectType string, live map[string][]string, at time.Time) error
}

// availabilityRecorderOf finds the recorder on the Lifecycle handle; false on a host
// that predates it, where the feed simply stays off.
func availabilityRecorderOf(h plugin.LifecycleHandle) (availabilityRecorder, bool) {
	if h == nil {
		return nil, false
	}
	rec, ok := h.(availabilityRecorder)
	return rec, ok
}

// clusterScope is the subject-id prefix of one cluster's pods.
func clusterScope(c Cluster) string { return c.ID + "/" }

// podAvailability maps a pod onto the host's four statuses, with the pod's own word for
// it as the detail. skip is true for a pod that finished its work: a completed job is not
// a serving subject, and the reconcile closes its span.
func podAvailability(pod *corev1.Pod) (status, detail string, skip bool) {
	if pod.DeletionTimestamp != nil {
		return "down", "Terminating", false
	}
	switch pod.Status.Phase {
	case corev1.PodSucceeded:
		return "", "", true
	case corev1.PodPending:
		return "down", "Pending", false
	case corev1.PodFailed:
		return "down", "Failed", false
	case corev1.PodRunning:
		for _, c := range pod.Status.ContainerStatuses {
			if c.State.Waiting != nil && c.State.Waiting.Reason == "CrashLoopBackOff" {
				return "degraded", "CrashLoopBackOff", false
			}
		}
		for _, c := range pod.Status.Conditions {
			if c.Type == corev1.PodReady && c.Status == corev1.ConditionTrue {
				return "up", "Running", false
			}
		}
		return "degraded", "NotReady", false
	}
	return "unknown", "Unknown", false
}

// reportClusterPods records every serving pod of one cluster and then closes the spans of
// that cluster's pods it no longer has. A cluster not linked to an environment has nowhere
// to report to.
func reportClusterPods(ctx context.Context, rec availabilityRecorder, cs kubernetes.Interface, c Cluster, at time.Time) error {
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
		list, err := cs.CoreV1().Pods(ns).List(ctx, opts)
		if err != nil {
			// A list that fails part way cannot say which pods are gone; the caller marks
			// the cluster's pods unknown instead of reconciling a partial set.
			return err
		}
		for i := range list.Items {
			pod := &list.Items[i]
			status, detail, skip := podAvailability(pod)
			if skip || pod.UID == "" {
				continue
			}
			id := scope + string(pod.UID)
			if err := rec.RecordAvailability(ctx, c.EnvironmentID, podSubjectType, id, pod.Name, pod.Namespace, status, detail, at); err != nil {
				return err
			}
			present = append(present, id)
		}
		if list.Continue == "" {
			break
		}
		opts.Continue = list.Continue
	}
	return rec.ReconcileAvailability(ctx, c.EnvironmentID, podSubjectType, scope, present, at)
}

// clusterClient is the part of the client pool the feed uses.
type clusterClient func(ctx context.Context, clusterID string) (kubernetes.Interface, error)

// reportClusters runs one pass over every cluster linked to an environment: an active one
// reports its pods, and one that is inactive or cannot be read has its pods marked
// unknown, so a cluster nobody can see never keeps counting as up.
//
// It then reports the full set of (environment, cluster) scopes still linked, so the host
// closes the pods of a cluster that was deleted, unlinked or relinked to another environment.
func reportClusters(ctx context.Context, rec availabilityRecorder, get clusterClient, clusters []Cluster, logger func(msg string, args ...any)) {
	live := map[string][]string{}
	for _, c := range clusters {
		if c.EnvironmentID != "" {
			live[c.EnvironmentID] = append(live[c.EnvironmentID], clusterScope(c))
		}
	}
	defer func() {
		if err := rec.ReconcileAvailabilityScopes(ctx, podSubjectType, live, time.Now()); err != nil {
			logger("kubernetes: closing the pods of removed clusters failed", "error", err)
		}
	}()
	for _, c := range clusters {
		if c.EnvironmentID == "" {
			continue
		}
		now := time.Now()
		if !c.IsActive {
			if err := rec.MarkAvailabilityUnknown(ctx, c.EnvironmentID, podSubjectType, clusterScope(c), "cluster_inactive", now); err != nil {
				logger("kubernetes: marking an inactive cluster's pods unknown failed", "error", err, "cluster", c.ID)
			}
			continue
		}
		pollCtx, cancel := context.WithTimeout(ctx, availabilityTimeout)
		cs, err := get(pollCtx, c.ID)
		if err == nil {
			err = reportClusterPods(pollCtx, rec, cs, c, now)
		}
		cancel()
		if err != nil {
			logger("kubernetes: pod availability report failed; marking the cluster's pods unknown", "error", err, "cluster", c.ID)
			if merr := rec.MarkAvailabilityUnknown(ctx, c.EnvironmentID, podSubjectType, clusterScope(c), "cluster_unreachable", time.Now()); merr != nil {
				logger("kubernetes: marking an unreachable cluster's pods unknown failed", "error", merr, "cluster", c.ID)
			}
		}
	}
}

// availabilityFeed polls every cluster once a minute, on the node the host records on.
type availabilityFeed struct {
	plugin *KubernetesPlugin
	rec    availabilityRecorder
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func (p *KubernetesPlugin) startAvailabilityFeed() {
	rec, ok := availabilityRecorderOf(p.host.Lifecycle)
	if !ok {
		if p.host.Logger != nil {
			p.host.Logger.Info("kubernetes: host has no availability recorder; pod availability history inactive")
		}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	f := &availabilityFeed{plugin: p, rec: rec, cancel: cancel}
	p.availability = f
	f.wg.Add(1)
	go f.run(ctx)
}

func (p *KubernetesPlugin) stopAvailabilityFeed() {
	if p.availability == nil {
		return
	}
	p.availability.cancel()
	p.availability.wg.Wait()
	p.availability = nil
}

func (f *availabilityFeed) run(ctx context.Context) {
	defer f.wg.Done()
	for {
		f.tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(availabilityInterval):
		}
	}
}

func (f *availabilityFeed) tick(ctx context.Context) {
	p := f.plugin
	// Only the cluster's reconcile leader records, so a follower does not poll at all.
	if p.store == nil || p.pool == nil || !f.rec.AvailabilityActive() {
		return
	}
	listCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	clusters, err := p.store.list(listCtx)
	cancel()
	logger := func(msg string, args ...any) {
		if p.host.Logger != nil {
			p.host.Logger.Debug(msg, args...)
		}
	}
	if err != nil {
		logger("kubernetes: availability feed cannot list clusters", "error", err)
		return
	}
	get := func(ctx context.Context, id string) (kubernetes.Interface, error) { return p.pool.Get(ctx, id) }
	reportClusters(ctx, f.rec, get, clusters, logger)
}
