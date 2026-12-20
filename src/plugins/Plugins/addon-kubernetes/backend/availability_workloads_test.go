// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func i32(v int32) *int32 { return &v }

// TestReplicaAvailability: ready against desired replicas maps onto the four statuses, and
// a workload scaled to zero is not a serving subject.
func TestReplicaAvailability(t *testing.T) {
	cases := []struct {
		desired, ready int32
		status         string
		skip           bool
	}{
		{3, 3, "up", false},
		{3, 5, "up", false},
		{3, 1, "degraded", false},
		{3, 0, "down", false},
		{0, 0, "", true},
	}
	for _, c := range cases {
		status, _, skip := replicaAvailability(c.desired, c.ready)
		if status != c.status || skip != c.skip {
			t.Errorf("desired %d ready %d = %q skip %v, want %q skip %v", c.desired, c.ready, status, skip, c.status, c.skip)
		}
	}
	if desiredReplicas(nil) != 1 {
		t.Error("an unset replica count must default to one")
	}
}

func deployment(name string, desired, ready int32) *appsv1.Deployment {
	return &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "shop", UID: types.UID("d-" + name)},
		Spec: appsv1.DeploymentSpec{Replicas: i32(desired)}, Status: appsv1.DeploymentStatus{ReadyReplicas: ready}}
}

func statefulSet(name string, desired, ready int32) *appsv1.StatefulSet {
	return &appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "shop", UID: types.UID("s-" + name)},
		Spec: appsv1.StatefulSetSpec{Replicas: i32(desired)}, Status: appsv1.StatefulSetStatus{ReadyReplicas: ready}}
}

// TestReportClustersRecordsWorkloads: deployments and statefulsets are recorded under their
// own subject types in the cluster's scope, scaled-to-zero ones are left out of the present
// set, and each type reconciles and names its live scopes.
func TestReportClustersRecordsWorkloads(t *testing.T) {
	cs := fake.NewClientset(deployment("web", 3, 1), deployment("idle", 0, 0), statefulSet("db", 2, 2))
	get := func(context.Context, string) (kubernetes.Interface, error) { return cs, nil }
	rec := &fakeAvailability{}
	reportClusters(context.Background(), rec, get, []Cluster{{ID: "c1", EnvironmentID: "env-1", IsActive: true}}, func(string, ...any) {})
	got := map[string]recorded{}
	for _, r := range rec.records {
		got[r.subjectType+"/"+r.name] = r
	}
	if r := got[deploymentSubjectType+"/web"]; r.status != "degraded" || r.id != "c1/d-web" || r.group != "shop" {
		t.Errorf("deployment web = %+v", r)
	}
	if r := got[statefulSetSubjectType+"/db"]; r.status != "up" || r.id != "c1/s-db" {
		t.Errorf("statefulset db = %+v", r)
	}
	if _, ok := got[deploymentSubjectType+"/idle"]; ok {
		t.Error("a deployment scaled to zero was recorded")
	}
	if p := rec.reconciled[deploymentSubjectType+"|env-1|c1/"]; len(p) != 1 {
		t.Errorf("deployment present set = %v, want only web", p)
	}
	for _, typ := range []string{podSubjectType, deploymentSubjectType, statefulSetSubjectType} {
		if live := rec.liveTypes[typ]; len(live["env-1"]) != 1 || live["env-1"][0] != "c1/" {
			t.Errorf("live scopes for %s = %v", typ, live)
		}
	}
}

// TestReportClustersWorkloadFailureIsolated: a cluster that refuses to list deployments has
// only its deployments marked unknown; pods and statefulsets still report.
func TestReportClustersWorkloadFailureIsolated(t *testing.T) {
	cs := fake.NewClientset(statefulSet("db", 1, 1))
	cs.PrependReactor("list", "deployments", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("forbidden")
	})
	get := func(context.Context, string) (kubernetes.Interface, error) { return cs, nil }
	rec := &fakeAvailability{}
	reportClusters(context.Background(), rec, get, []Cluster{{ID: "c1", EnvironmentID: "env-1", IsActive: true}}, func(string, ...any) {})
	if len(rec.marks) != 1 || rec.marks[0].subjectType != deploymentSubjectType {
		t.Fatalf("marks = %+v, want only the deployments marked", rec.marks)
	}
	if len(rec.records) != 1 || rec.records[0].subjectType != statefulSetSubjectType {
		t.Errorf("records = %+v, want the statefulset still reported", rec.records)
	}
}

// TestReportDeploymentsFollowsEveryPage: a cluster with more deployments than one page is
// recorded and reconciled whole.
func TestReportDeploymentsFollowsEveryPage(t *testing.T) {
	const n = 1234
	cs := fake.NewClientset()
	cs.PrependReactor("list", "deployments", func(action k8stesting.Action) (bool, runtime.Object, error) {
		opts := action.(k8stesting.ListActionImpl).ListOptions
		start, _ := strconv.Atoi(opts.Continue)
		list := &appsv1.DeploymentList{}
		for i := start; i < min(start+availabilityPageSize, n); i++ {
			list.Items = append(list.Items, *deployment("d"+strconv.Itoa(i), 1, 1))
		}
		if start+availabilityPageSize < n {
			list.Continue = strconv.Itoa(start + availabilityPageSize)
		}
		return true, list, nil
	})
	rec := &fakeAvailability{}
	k := availabilityKinds[1]
	if err := reportClusterKind(context.Background(), rec, cs, Cluster{ID: "c1", EnvironmentID: "env-1"}, k, time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(rec.records) != n || len(rec.reconciled[deploymentSubjectType+"|env-1|c1/"]) != n {
		t.Fatalf("recorded %d, reconciled %d, want %d each", len(rec.records), len(rec.reconciled[deploymentSubjectType+"|env-1|c1/"]), n)
	}
}

// deadlineRecorder remembers the deadline of the context each kind reconciled under.
type deadlineRecorder struct {
	*fakeAvailability
	deadlines map[string]time.Time
}

func (d *deadlineRecorder) ReconcileAvailability(ctx context.Context, env, subjectType, scope string, present []string, at time.Time) error {
	if dl, ok := ctx.Deadline(); ok {
		d.deadlines[subjectType] = dl
	}
	return d.fakeAvailability.ReconcileAvailability(ctx, env, subjectType, scope, present, at)
}

// TestReportClustersGivesEachKindItsOwnDeadline: a slow pod list uses up its own window only, so
// deployments and statefulsets are listed under a later deadline and are not left unknown.
func TestReportClustersGivesEachKindItsOwnDeadline(t *testing.T) {
	cs := fake.NewClientset(deployment("web", 1, 1), statefulSet("db", 1, 1))
	cs.PrependReactor("list", "pods", func(k8stesting.Action) (bool, runtime.Object, error) {
		time.Sleep(150 * time.Millisecond)
		return false, nil, nil
	})
	prev := availabilityTimeout
	availabilityTimeout = 2 * time.Second
	t.Cleanup(func() { availabilityTimeout = prev })
	get := func(context.Context, string) (kubernetes.Interface, error) { return cs, nil }
	rec := &deadlineRecorder{fakeAvailability: &fakeAvailability{}, deadlines: map[string]time.Time{}}
	reportClusters(context.Background(), rec, get, []Cluster{{ID: "c1", EnvironmentID: "env-1", IsActive: true}}, func(string, ...any) {})
	pods, deps, sets := rec.deadlines[podSubjectType], rec.deadlines[deploymentSubjectType], rec.deadlines[statefulSetSubjectType]
	if pods.IsZero() || deps.IsZero() || sets.IsZero() {
		t.Fatalf("a kind was not reconciled: %v", rec.deadlines)
	}
	if deps.Sub(pods) < 100*time.Millisecond || sets.Before(deps) {
		t.Fatalf("deadlines pods %v deployments %v statefulsets %v: each kind needs its own window, started after the one before", pods, deps, sets)
	}
	if len(rec.marks) != 0 {
		t.Fatalf("marked unknown: %v", rec.marks)
	}
}
