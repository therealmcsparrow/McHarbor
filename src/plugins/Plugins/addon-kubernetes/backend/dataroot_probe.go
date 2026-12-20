// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// A cluster environment has no agent, so a root is checked by running a short-lived Pod pinned to
// one node: it mounts the root as a hostPath, writes a marker file in <root>/k8s, reads it back,
// removes it and exits. The Pod is always deleted afterwards. The node it ran on is the node every
// PersistentVolume under that root is pinned to.

const (
	// defaultProbeImage is the image of the check Pod; an air-gapped cluster names its own.
	defaultProbeImage = "busybox:1.37.0"
	// probeNamespace is where the check Pod runs unless the request names one; kube-system is
	// exempt from Pod Security enforcement on a standard install.
	probeNamespace = "kube-system"
	// probeDeadlineSeconds is the Pod's own activeDeadlineSeconds, so the kubelet stops it even if
	// McHarbor goes away before it can delete the Pod.
	probeDeadlineSeconds int64 = 60
	// probeMountPath is where the root is mounted inside the check Pod.
	probeMountPath = "/mcharbor-root"
	// probeLogBytes bounds how much of the Pod's output is read back for an error message.
	probeLogBytes int64 = 2048
	// hostnameLabel is the label a PersistentVolume's node affinity selects on.
	hostnameLabel = "kubernetes.io/hostname"
	// probePodPrefix names the check Pods so a leftover is recognisable.
	probePodPrefix = "mcharbor-rootcheck-"
)

// Errors a root check ends in, each answered with its own code by the handler.
var (
	errProbeNodeNotFound = errors.New("node not found")
	errProbeNodeNotReady = errors.New("node is not ready")
	errProbeFailed       = errors.New("the check Pod failed")
	errProbeTimeout      = errors.New("the check Pod did not finish in time")
	errProbeBadInput     = errors.New("invalid root check request")
)

var (
	reNodeName     = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]{0,251}[a-z0-9])?$`)
	reNamespace    = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)
	reImageRef     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/:@-]{0,254}$`)
	probeScript    = `set -eu; d="` + probeMountPath + `/k8s"; mkdir -p "$d"; f="$d/.mcharbor-rootcheck-$MARKER"; printf '%s' "$MARKER" > "$f"; test "$(cat "$f")" = "$MARKER"; rm -f "$f"`
	probeTolerates = []corev1.Toleration{{Operator: corev1.TolerationOpExists}}
)

// probeRequest is one root check.
type probeRequest struct {
	Root      string
	Node      string
	Namespace string
	Image     string
}

// probeResult is what a passed check returns.
type probeResult struct {
	Node     string
	Hostname string
}

// prober runs root checks against a cluster. Its fields are the seams a test replaces; the
// zero poll and timeout are filled with the production values.
type prober struct {
	cs      kubernetes.Interface
	poll    time.Duration
	timeout time.Duration
	marker  func() string
	suffix  func() string
	logf    func(msg string, args ...any)
}

func (p prober) pollEvery() time.Duration {
	if p.poll > 0 {
		return p.poll
	}
	return 2 * time.Second
}

func (p prober) within() time.Duration {
	if p.timeout > 0 {
		return p.timeout
	}
	return time.Duration(probeDeadlineSeconds+30) * time.Second
}

// randomHex returns 2n hex characters from crypto/rand.
func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("reading random bytes: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// readyNode returns the node and its hostname label value, or why it cannot hold a volume.
func (p prober) readyNode(ctx context.Context, name string) (*corev1.Node, string, error) {
	node, err := p.cs.CoreV1().Nodes().Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil, "", fmt.Errorf("%w: %s", errProbeNodeNotFound, name)
	}
	if err != nil {
		return nil, "", fmt.Errorf("reading node %s: %w", name, err)
	}
	ready := false
	for _, c := range node.Status.Conditions {
		if c.Type == corev1.NodeReady && c.Status == corev1.ConditionTrue {
			ready = true
		}
	}
	if !ready {
		return nil, "", fmt.Errorf("%w: %s", errProbeNodeNotReady, name)
	}
	hostname := node.Labels[hostnameLabel]
	if hostname == "" {
		hostname = node.Name
	}
	return node, hostname, nil
}

// podFor builds the check Pod. It runs as root with every capability dropped, so a folder the
// workloads could not write to as root fails here as it would fail for them.
func podFor(name string, req probeRequest, marker string) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: req.Namespace,
			Labels: map[string]string{manifestManagedLabel: manifestManagedValue, "mcharbor.io/purpose": "data-root-check"},
		},
		Spec: corev1.PodSpec{
			NodeName:                     req.Node,
			RestartPolicy:                corev1.RestartPolicyNever,
			ActiveDeadlineSeconds:        addrOf(probeDeadlineSeconds),
			AutomountServiceAccountToken: addrOf(false),
			Tolerations:                  probeTolerates,
			Volumes: []corev1.Volume{{
				Name: "root",
				VolumeSource: corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{
					Path: req.Root, Type: addrOf(corev1.HostPathDirectory),
				}},
			}},
			Containers: []corev1.Container{{
				Name: "check", Image: req.Image,
				Command:      []string{"sh", "-c", probeScript},
				Env:          []corev1.EnvVar{{Name: "MARKER", Value: marker}},
				VolumeMounts: []corev1.VolumeMount{{Name: "root", MountPath: probeMountPath}},
				SecurityContext: &corev1.SecurityContext{
					RunAsUser:                addrOf(int64(0)),
					AllowPrivilegeEscalation: addrOf(false),
					ReadOnlyRootFilesystem:   addrOf(true),
					Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
					SeccompProfile:           &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
				},
			}},
		},
	}
}

// Validate runs the check on req.Node and returns the node's name and hostname label. The
// Pod is deleted on every path out, including a cancelled request.
func (p prober) Validate(ctx context.Context, req probeRequest) (result probeResult, err error) {
	if !reNodeName.MatchString(req.Node) || !reNamespace.MatchString(req.Namespace) || !reImageRef.MatchString(req.Image) {
		return probeResult{}, fmt.Errorf("%w: node, namespace or image is not a valid name", errProbeBadInput)
	}
	if _, err := cleanDataRoot(req.Root); err != nil {
		return probeResult{}, err
	}
	node, hostname, err := p.readyNode(ctx, req.Node)
	if err != nil {
		return probeResult{}, err
	}
	marker, suffix := randomHexOr(p.marker, 16), randomHexOr(p.suffix, 4)
	name := probePodPrefix + suffix
	pod := podFor(name, req, marker)

	if _, err := p.cs.CoreV1().Pods(req.Namespace).Create(ctx, pod, metav1.CreateOptions{}); err != nil {
		return probeResult{}, fmt.Errorf("creating the check Pod: %w", err)
	}
	defer func() {
		// The request's context may be the reason the check ended; the delete must outlive it.
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		delErr := p.cs.CoreV1().Pods(req.Namespace).Delete(cleanCtx, name, metav1.DeleteOptions{GracePeriodSeconds: addrOf(int64(0))})
		if delErr != nil && !apierrors.IsNotFound(delErr) && p.logf != nil {
			p.logf("kubernetes: deleting the data root check Pod failed", "pod", name, "namespace", req.Namespace, "error", delErr)
		}
	}()

	if err := p.wait(ctx, req.Namespace, name); err != nil {
		return probeResult{}, err
	}
	return probeResult{Node: node.Name, Hostname: hostname}, nil
}

// randomHexOr uses gen when a test set it and crypto/rand otherwise.
func randomHexOr(gen func() string, n int) string {
	if gen != nil {
		return gen()
	}
	s, err := randomHex(n)
	if err != nil {
		// crypto/rand does not fail on a supported platform; a time-derived value keeps the name unique.
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return s
}

// wait polls the Pod until it succeeds, fails or the time is up.
func (p prober) wait(ctx context.Context, namespace, name string) error {
	ctx, cancel := context.WithTimeout(ctx, p.within())
	defer cancel()
	ticker := time.NewTicker(p.pollEvery())
	defer ticker.Stop()
	for {
		pod, err := p.cs.CoreV1().Pods(namespace).Get(ctx, name, metav1.GetOptions{})
		switch {
		case err == nil:
			if done, werr := p.judge(ctx, pod); done {
				return werr
			}
		case ctx.Err() != nil:
		default:
			return fmt.Errorf("reading the check Pod: %w", err)
		}
		select {
		case <-ctx.Done():
			return p.timeoutError(namespace, name)
		case <-ticker.C:
		}
	}
}

// judge reports whether the Pod has finished, and how.
func (p prober) judge(ctx context.Context, pod *corev1.Pod) (bool, error) {
	switch pod.Status.Phase {
	case corev1.PodSucceeded:
		return true, nil
	case corev1.PodFailed:
		return true, fmt.Errorf("%w: %s", errProbeFailed, p.output(ctx, pod))
	}
	for _, cs := range pod.Status.ContainerStatuses {
		if w := cs.State.Waiting; w != nil {
			switch w.Reason {
			case "ErrImagePull", "ImagePullBackOff", "InvalidImageName", "CreateContainerConfigError", "CreateContainerError":
				return true, fmt.Errorf("%w: %s: %s", errProbeFailed, w.Reason, trimText(w.Message, 300))
			}
		}
	}
	return false, nil
}

// output reads what the failed Pod printed, bounded, for the error's detail.
func (p prober) output(ctx context.Context, pod *corev1.Pod) string {
	for _, cs := range pod.Status.ContainerStatuses {
		if t := cs.State.Terminated; t != nil && t.Message != "" {
			return trimText(t.Message, 300)
		}
	}
	stream, err := p.cs.CoreV1().Pods(pod.Namespace).GetLogs(pod.Name, &corev1.PodLogOptions{LimitBytes: addrOf(probeLogBytes)}).Stream(ctx)
	if err != nil {
		return "no output"
	}
	defer func() { _ = stream.Close() }()
	b, err := io.ReadAll(io.LimitReader(stream, probeLogBytes))
	if err != nil || len(strings.TrimSpace(string(b))) == 0 {
		return "no output"
	}
	return trimText(string(b), 300)
}

// timeoutError names the likely reason, from the pod's events, when the time ran out.
func (p prober) timeoutError(namespace, name string) error {
	// The wait context is spent; the events are read on a fresh one.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	events, err := p.cs.CoreV1().Events(namespace).List(ctx, metav1.ListOptions{
		FieldSelector: "involvedObject.name=" + name, Limit: 20,
	})
	if err == nil {
		for i := len(events.Items) - 1; i >= 0; i-- {
			if e := events.Items[i]; e.Type == corev1.EventTypeWarning && e.Message != "" {
				return fmt.Errorf("%w: %s", errProbeTimeout, trimText(e.Message, 300))
			}
		}
	}
	return errProbeTimeout
}

// trimText collapses whitespace and cuts s to limit bytes.
func trimText(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > limit {
		return s[:limit]
	}
	return s
}

// addrOf returns a pointer to a copy of v, for the optional fields of the Kubernetes types.
func addrOf[T any](v T) *T { return &v }
