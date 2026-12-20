// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func TestCleanDataRoot(t *testing.T) {
	tests := []struct {
		in, want string
		bad      bool
	}{
		{"/srv/mcharbor", "/srv/mcharbor", false},
		{" /mnt/data/k8s/ ", "/mnt/data/k8s", false},
		{"/var/mcharbor", "/var/mcharbor", false},
		{"/", "", true},
		{"", "", true},
		{"srv/data", "", true},
		{"/srv/../etc", "", true},
		{"/srv/./data", "", true},
		{"/srv/my data", "", true},
		{"/srv/$(id)", "", true},
		{"/etc", "", true},
		{"/etc/kubernetes/pki", "", true},
		{"/var", "", true},
		{"/var/lib", "", true},
		{"/var/lib/kubelet/pods", "", true},
		{"/var/lib/containerd", "", true},
		{"/usr/local", "", true},
		{"/proc/1", "", true},
		{"/run/containerd", "", true},
		{"/varnish", "/varnish", false},
	}
	for _, tc := range tests {
		got, err := cleanDataRoot(tc.in)
		if tc.bad {
			if !errors.Is(err, errDataRootInvalid) {
				t.Errorf("%q: error = %v, want a refusal", tc.in, err)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("%q: got %q, %v, want %q", tc.in, got, err, tc.want)
		}
	}
}

func newRootStore(t *testing.T) *dataRootStore {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "k8s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`CREATE TABLE plugin_kubernetes_clusters (id TEXT PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	s := &dataRootStore{db: sqliteDB{db: db}}
	if err := s.ensureSchema(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDataRootStoreRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := newRootStore(t)
	if _, err := s.get(ctx, "c1"); !errors.Is(err, errDataRootNotSet) {
		t.Fatalf("an empty store answered %v", err)
	}
	b := RootBinding{ClusterID: "c1", Root: "/srv/a", Node: "n1", Hostname: "n1.lan", ValidatedBy: "ann"}
	if err := s.put(ctx, b); err != nil {
		t.Fatal(err)
	}
	b.Root, b.Node = "/srv/b", "n2"
	if err := s.put(ctx, b); err != nil {
		t.Fatal(err)
	}
	got, err := s.get(ctx, "c1")
	if err != nil || got.Root != "/srv/b" || got.Node != "n2" || got.ValidatedAt == "" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if err := s.remove(ctx, "c1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.get(ctx, "c1"); !errors.Is(err, errDataRootNotSet) {
		t.Fatalf("a removed root answered %v", err)
	}
	if err := s.remove(ctx, "c1"); err != nil {
		t.Errorf("clearing nothing failed: %v", err)
	}
}

func TestDataRootStorePurgesOrphans(t *testing.T) {
	ctx := context.Background()
	s := newRootStore(t)
	if _, err := s.db.Exec(ctx, `INSERT INTO plugin_kubernetes_clusters (id) VALUES ('live')`); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"live", "gone"} {
		if err := s.put(ctx, RootBinding{ClusterID: id, Root: "/srv/a", Node: "n", Hostname: "n"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.purgeOrphans(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.get(ctx, "gone"); !errors.Is(err, errDataRootNotSet) {
		t.Error("the root of a deleted cluster survived")
	}
	if _, err := s.get(ctx, "live"); err != nil {
		t.Errorf("the root of a live cluster was purged: %v", err)
	}
}

func readyNode(name, hostname string, ready bool) *corev1.Node {
	status := corev1.ConditionFalse
	if ready {
		status = corev1.ConditionTrue
	}
	return &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{hostnameLabel: hostname}},
		Status:     corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: status}}},
	}
}

// finishPods makes every created Pod end in phase after a first Pending read, as a kubelet would.
func finishPods(cs *fake.Clientset, phase corev1.PodPhase) {
	cs.PrependReactor("get", "pods", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if a.GetSubresource() != "" {
			return false, nil, nil
		}
		obj, err := cs.Tracker().Get(a.GetResource(), a.GetNamespace(), a.(k8stesting.GetAction).GetName())
		if err != nil {
			return true, nil, err
		}
		pod := obj.(*corev1.Pod).DeepCopy()
		pod.Status.Phase = phase
		return true, pod, nil
	})
}

func testProber(cs *fake.Clientset) prober {
	return prober{cs: cs, poll: time.Millisecond, timeout: 200 * time.Millisecond,
		marker: func() string { return "m" }, suffix: func() string { return "abcd" }}
}

func validRequest() probeRequest {
	return probeRequest{Root: "/srv/mcharbor", Node: "worker-1", Namespace: "kube-system", Image: defaultProbeImage}
}

func podCount(t *testing.T, cs *fake.Clientset) int {
	t.Helper()
	pods, err := cs.CoreV1().Pods("kube-system").List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return len(pods.Items)
}

// TestProbeValidatesAndCleansUp: a passing check reports the node and the hostname label, the Pod
// is pinned to that node with the root as a hostPath and a short deadline, and it is deleted.
func TestProbeValidatesAndCleansUp(t *testing.T) {
	cs := fake.NewClientset(readyNode("worker-1", "worker-1.lan", true))
	finishPods(cs, corev1.PodSucceeded)
	var created *corev1.Pod
	cs.PrependReactor("create", "pods", func(a k8stesting.Action) (bool, runtime.Object, error) {
		created = a.(k8stesting.CreateAction).GetObject().(*corev1.Pod).DeepCopy()
		return false, nil, nil
	})
	res, err := testProber(cs).Validate(context.Background(), validRequest())
	if err != nil {
		t.Fatal(err)
	}
	if res.Node != "worker-1" || res.Hostname != "worker-1.lan" {
		t.Errorf("result = %+v", res)
	}
	if created == nil || created.Spec.NodeName != "worker-1" || created.Name != probePodPrefix+"abcd" {
		t.Fatalf("pod = %+v", created)
	}
	hp := created.Spec.Volumes[0].HostPath
	if hp == nil || hp.Path != "/srv/mcharbor" || *hp.Type != corev1.HostPathDirectory {
		t.Errorf("hostPath = %+v", hp)
	}
	if created.Spec.ActiveDeadlineSeconds == nil || *created.Spec.ActiveDeadlineSeconds != probeDeadlineSeconds {
		t.Error("the check Pod has no activeDeadlineSeconds")
	}
	if n := podCount(t, cs); n != 0 {
		t.Errorf("%d check Pods left behind", n)
	}
}

func TestProbeFailureCleansUpAndSaysWhy(t *testing.T) {
	cs := fake.NewClientset(readyNode("worker-1", "worker-1", true))
	finishPods(cs, corev1.PodFailed)
	_, err := testProber(cs).Validate(context.Background(), validRequest())
	if !errors.Is(err, errProbeFailed) {
		t.Fatalf("error = %v", err)
	}
	if n := podCount(t, cs); n != 0 {
		t.Errorf("%d check Pods left behind after a failure", n)
	}
}

func TestProbeTimeoutCleansUp(t *testing.T) {
	cs := fake.NewClientset(readyNode("worker-1", "worker-1", true))
	_, err := testProber(cs).Validate(context.Background(), validRequest())
	if !errors.Is(err, errProbeTimeout) {
		t.Fatalf("error = %v", err)
	}
	if n := podCount(t, cs); n != 0 {
		t.Errorf("%d check Pods left behind after a timeout", n)
	}
}

// TestProbeCleansUpAfterCancel: the request being cancelled must not leave the Pod running.
func TestProbeCleansUpAfterCancel(t *testing.T) {
	cs := fake.NewClientset(readyNode("worker-1", "worker-1", true))
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(10*time.Millisecond, cancel)
	p := testProber(cs)
	p.timeout = 5 * time.Second
	if _, err := p.Validate(ctx, validRequest()); err == nil {
		t.Fatal("a cancelled check succeeded")
	}
	if n := podCount(t, cs); n != 0 {
		t.Errorf("%d check Pods left behind after a cancel", n)
	}
}

func TestProbeRefusals(t *testing.T) {
	tests := []struct {
		name   string
		nodes  []runtime.Object
		mutate func(*probeRequest)
		want   error
	}{
		{"unknown node", nil, func(*probeRequest) {}, errProbeNodeNotFound},
		{"node not ready", []runtime.Object{readyNode("worker-1", "w", false)}, func(*probeRequest) {}, errProbeNodeNotReady},
		{"system root", []runtime.Object{readyNode("worker-1", "w", true)}, func(r *probeRequest) { r.Root = "/etc" }, errDataRootInvalid},
		{"bad node name", []runtime.Object{readyNode("worker-1", "w", true)}, func(r *probeRequest) { r.Node = "a b" }, errProbeBadInput},
		{"bad image", []runtime.Object{readyNode("worker-1", "w", true)}, func(r *probeRequest) { r.Image = "--rm" }, errProbeBadInput},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cs := fake.NewClientset(tc.nodes...)
			req := validRequest()
			tc.mutate(&req)
			_, err := testProber(cs).Validate(context.Background(), req)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if n := podCount(t, cs); n != 0 {
				t.Errorf("a refused check created %d Pods", n)
			}
		})
	}
}

func TestProbeFallsBackToTheNodeNameWithoutAHostnameLabel(t *testing.T) {
	node := readyNode("worker-1", "", true)
	node.Labels = nil
	cs := fake.NewClientset(node)
	finishPods(cs, corev1.PodSucceeded)
	res, err := testProber(cs).Validate(context.Background(), validRequest())
	if err != nil || res.Hostname != "worker-1" {
		t.Fatalf("result = %+v, %v", res, err)
	}
}

func TestProbeImagePullFailureEndsEarly(t *testing.T) {
	cs := fake.NewClientset(readyNode("worker-1", "worker-1", true))
	cs.PrependReactor("get", "pods", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if a.GetSubresource() != "" {
			return false, nil, nil
		}
		obj, err := cs.Tracker().Get(a.GetResource(), a.GetNamespace(), a.(k8stesting.GetAction).GetName())
		if err != nil {
			return true, nil, err
		}
		pod := obj.(*corev1.Pod).DeepCopy()
		pod.Status.ContainerStatuses = []corev1.ContainerStatus{{State: corev1.ContainerState{
			Waiting: &corev1.ContainerStateWaiting{Reason: "ImagePullBackOff", Message: "pull access denied"},
		}}}
		return true, pod, nil
	})
	p := testProber(cs)
	p.timeout = 5 * time.Second
	start := time.Now()
	_, err := p.Validate(context.Background(), validRequest())
	if !errors.Is(err, errProbeFailed) || time.Since(start) > time.Second {
		t.Fatalf("error = %v after %s", err, time.Since(start))
	}
}
