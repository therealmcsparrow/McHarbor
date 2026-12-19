// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

type plainLifecycle struct{}

func (plainLifecycle) Record(context.Context, plugin.LifecycleEvent) error { return nil }

type lifecycleWithAvailability struct {
	plainLifecycle
	*fakeAvailability
}

type recorded struct {
	env, subjectType, id, name, group, status, detail string
}

type marked struct{ env, scope, detail, subjectType string }

type fakeAvailability struct {
	inactive   bool
	records    []recorded
	reconciled map[string][]string
	marks      []marked
	live       map[string][]string
	liveTypes  map[string]map[string][]string
}

func (f *fakeAvailability) AvailabilityActive() bool { return !f.inactive }

func (f *fakeAvailability) RecordAvailability(_ context.Context, env, subjectType, id, name, group, status, detail string, _ time.Time) error {
	f.records = append(f.records, recorded{env, subjectType, id, name, group, status, detail})
	return nil
}

func (f *fakeAvailability) ReconcileAvailability(_ context.Context, env, subjectType, scope string, present []string, _ time.Time) error {
	if f.reconciled == nil {
		f.reconciled = map[string][]string{}
	}
	if subjectType == podSubjectType {
		f.reconciled[env+"|"+scope] = present
	} else {
		f.reconciled[subjectType+"|"+env+"|"+scope] = present
	}
	return nil
}

func (f *fakeAvailability) ReconcileAvailabilityScopes(_ context.Context, subjectType string, live map[string][]string, _ time.Time) error {
	if f.liveTypes == nil {
		f.liveTypes = map[string]map[string][]string{}
	}
	f.liveTypes[subjectType] = live
	if subjectType == podSubjectType {
		f.live = live
	}
	return nil
}

func (f *fakeAvailability) MarkAvailabilityUnknown(_ context.Context, env, subjectType, scope, detail string, _ time.Time) error {
	f.marks = append(f.marks, marked{env, scope, detail, subjectType})
	return nil
}

func availPod(name, ns string, phase corev1.PodPhase, ready bool) *corev1.Pod {
	cond := corev1.ConditionFalse
	if ready {
		cond = corev1.ConditionTrue
	}
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns, UID: types.UID("uid-" + name)},
		Status: corev1.PodStatus{
			Phase:      phase,
			Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: cond}},
		},
	}
}

// TestPodAvailabilityStatus: ready is up, running but not ready is degraded, a crash loop
// names itself, pending and failed are down, and a finished pod is not a serving subject.
func TestPodAvailabilityStatus(t *testing.T) {
	crash := availPod("c", "ns", corev1.PodRunning, false)
	crash.Status.ContainerStatuses = []corev1.ContainerStatus{{State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}}}
	cases := []struct {
		pod            *corev1.Pod
		status, detail string
		skip           bool
	}{
		{availPod("a", "ns", corev1.PodRunning, true), "up", "Running", false},
		{availPod("b", "ns", corev1.PodRunning, false), "degraded", "NotReady", false},
		{crash, "degraded", "CrashLoopBackOff", false},
		{availPod("p", "ns", corev1.PodPending, false), "down", "Pending", false},
		{availPod("f", "ns", corev1.PodFailed, false), "down", "Failed", false},
		{availPod("u", "ns", corev1.PodUnknown, false), "unknown", "Unknown", false},
		{availPod("s", "ns", corev1.PodSucceeded, false), "", "", true},
	}
	for _, c := range cases {
		status, detail, skip := podAvailability(c.pod)
		if status != c.status || detail != c.detail || skip != c.skip {
			t.Errorf("%s: (%q,%q,%v), want (%q,%q,%v)", c.pod.Name, status, detail, skip, c.status, c.detail, c.skip)
		}
	}
}

// TestReportClusterPods: every serving pod of a cluster linked to an environment is
// recorded under the declared subject type with the cluster in its id, and the reconcile
// names exactly the pods that were seen, within that cluster's scope.
func TestReportClusterPods(t *testing.T) {
	cs := fake.NewClientset(
		availPod("web-1", "shop", corev1.PodRunning, true),
		availPod("job-1", "shop", corev1.PodSucceeded, false),
		availPod("db-1", "data", corev1.PodPending, false),
	)
	rec := &fakeAvailability{}
	if err := reportClusterPods(context.Background(), rec, cs, Cluster{ID: "c1", EnvironmentID: "env-1"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(rec.records) != 2 {
		t.Fatalf("recorded %+v, want web-1 and db-1", rec.records)
	}
	for _, r := range rec.records {
		if r.env != "env-1" || r.subjectType != podSubjectType || r.id != "c1/uid-"+r.name {
			t.Fatalf("record %+v", r)
		}
	}
	if got := rec.reconciled["env-1|c1/"]; len(got) != 2 {
		t.Fatalf("reconcile present = %v, want the two recorded pods in scope c1/", got)
	}

	scoped := &fakeAvailability{}
	if err := reportClusterPods(context.Background(), scoped, cs, Cluster{ID: "c1", EnvironmentID: "env-1", Namespace: "data"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(scoped.records) != 1 || scoped.records[0].group != "data" {
		t.Fatalf("a namespace-scoped cluster reported %+v", scoped.records)
	}
}

// TestReportClustersMarksWhatItCannotSee: two clusters in one environment reconcile in
// their own scopes; an unreachable one and an inactive one have their pods marked unknown.
func TestReportClustersMarksWhatItCannotSee(t *testing.T) {
	ok := fake.NewClientset(availPod("web-1", "shop", corev1.PodRunning, true))
	get := func(_ context.Context, id string) (kubernetes.Interface, error) {
		if id == "down" {
			return nil, errors.New("dial tcp: refused")
		}
		return ok, nil
	}
	rec := &fakeAvailability{}
	clusters := []Cluster{
		{ID: "c1", EnvironmentID: "env-1", IsActive: true},
		{ID: "c2", EnvironmentID: "env-1", IsActive: true},
		{ID: "down", EnvironmentID: "env-1", IsActive: true},
		{ID: "off", EnvironmentID: "env-1", IsActive: false},
		{ID: "loose", IsActive: true},
	}
	reportClusters(context.Background(), rec, get, clusters, func(string, ...any) {})
	if len(rec.reconciled["env-1|c1/"]) != 1 || len(rec.reconciled["env-1|c2/"]) != 1 {
		t.Fatalf("reconciled = %v, want one pod in each cluster's own scope", rec.reconciled)
	}
	want := map[string]string{"down/": "cluster_unreachable", "off/": "cluster_inactive"}
	if len(rec.marks) != 2*len(availabilityKinds) {
		t.Fatalf("marks = %+v, want one per cluster and subject type", rec.marks)
	}
	for _, m := range rec.marks {
		if want[m.scope] != m.detail || m.env != "env-1" {
			t.Fatalf("mark %+v", m)
		}
	}
}

// TestReportClustersNamesTheLiveScopes: the feed reports every linked cluster's scope per
// environment, so the host can close the pods of a cluster deleted, unlinked or relinked.
func TestReportClustersNamesTheLiveScopes(t *testing.T) {
	cs := fake.NewClientset()
	get := func(context.Context, string) (kubernetes.Interface, error) { return cs, nil }
	rec := &fakeAvailability{}
	clusters := []Cluster{
		{ID: "a", EnvironmentID: "env-1", IsActive: true},
		{ID: "b", EnvironmentID: "env-2", IsActive: false},
		{ID: "unlinked", IsActive: true},
	}
	reportClusters(context.Background(), rec, get, clusters, func(string, ...any) {})
	if len(rec.live) != 2 || len(rec.live["env-1"]) != 1 || rec.live["env-1"][0] != "a/" || rec.live["env-2"][0] != "b/" {
		t.Fatalf("live scopes = %v, want a/ in env-1 and b/ in env-2, nothing for the unlinked cluster", rec.live)
	}
	none := &fakeAvailability{}
	reportClusters(context.Background(), none, get, nil, func(string, ...any) {})
	if none.live == nil || len(none.live) != 0 {
		t.Fatalf("with every cluster deleted the feed must still report an empty live set, got %v", none.live)
	}
}

// pagedPods serves pods page by page through continue tokens, as an API server does.
func pagedPods(n, page int) *fake.Clientset {
	cs := fake.NewClientset()
	cs.PrependReactor("list", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
		opts := action.(k8stesting.ListActionImpl).ListOptions
		start, _ := strconv.Atoi(opts.Continue)
		list := &corev1.PodList{}
		for i := start; i < min(start+page, n); i++ {
			list.Items = append(list.Items, *availPod("p"+strconv.Itoa(i), "ns", corev1.PodRunning, true))
		}
		if start+page < n {
			list.Continue = strconv.Itoa(start + page)
		}
		return true, list, nil
	})
	return cs
}

// TestReportClusterPodsFollowsEveryPage: a cluster bigger than one page is recorded and
// reconciled whole.
func TestReportClusterPodsFollowsEveryPage(t *testing.T) {
	rec := &fakeAvailability{}
	if err := reportClusterPods(context.Background(), rec, pagedPods(1234, availabilityPageSize), Cluster{ID: "c1", EnvironmentID: "env-1"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(rec.records) != 1234 || len(rec.reconciled["env-1|c1/"]) != 1234 {
		t.Fatalf("recorded %d, reconciled %d, want 1234 each", len(rec.records), len(rec.reconciled["env-1|c1/"]))
	}
}

// TestReportClusterPodsDoesNotReconcileAPartialList: a page that fails part way returns the
// error and reconciles nothing, so pods on unread pages are not closed.
func TestReportClusterPodsDoesNotReconcileAPartialList(t *testing.T) {
	cs := pagedPods(1000, availabilityPageSize)
	calls := 0
	cs.PrependReactor("list", "pods", func(k8stesting.Action) (bool, runtime.Object, error) {
		calls++
		if calls == 2 {
			return true, nil, errors.New("etcdserver: request timed out")
		}
		return false, nil, nil
	})
	rec := &fakeAvailability{}
	if err := reportClusterPods(context.Background(), rec, cs, Cluster{ID: "c1", EnvironmentID: "env-1"}, time.Now()); err == nil {
		t.Fatal("a failed page was not reported")
	}
	if rec.reconciled != nil {
		t.Fatalf("a partial list reconciled: %v", rec.reconciled)
	}
}

// TestAvailabilityRecorderFromHost: the recorder is found by asserting on the Lifecycle
// handle, and a host without it leaves the feed off instead of failing.
func TestAvailabilityRecorderFromHost(t *testing.T) {
	if _, ok := availabilityRecorderOf(nil); ok {
		t.Fatal("a nil Lifecycle handle yielded a recorder")
	}
	if _, ok := availabilityRecorderOf(plainLifecycle{}); ok {
		t.Fatal("a host without the recorder yielded one")
	}
	if _, ok := availabilityRecorderOf(lifecycleWithAvailability{fakeAvailability: &fakeAvailability{}}); !ok {
		t.Fatal("the recorder on the Lifecycle handle was not found")
	}
}

// TestFeedSkipsOffTheLeader: a node that does not record does not poll the clusters.
func TestFeedSkipsOffTheLeader(t *testing.T) {
	p := &KubernetesPlugin{store: &clusterStore{}, pool: &ClientPool{}}
	f := &availabilityFeed{plugin: p, rec: &fakeAvailability{inactive: true}}
	// A store with no database would fail if it were read; skipping returns first.
	f.tick(context.Background())
}
