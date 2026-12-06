// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// callTimeout bounds every libpod call except kube play/down; the host gives
// a plugin's request no deadline of its own.
const callTimeout = 30 * time.Second

// kubeTimeout covers play kube pulling every image the YAML names.
const kubeTimeout = 10 * time.Minute

// Service runs the plugin's operations against one environment's libpod API.
type Service struct {
	eng   endpointResolver
	specs kubeSpecStore
	log   pluginLogger
}

// connect resolves the environment and proves it speaks libpod, so no
// mutation is ever sent to a Docker engine that happens to share a path.
func (s *Service) connect(ctx context.Context, envID string) (*libpodClient, string, error) {
	if s == nil || s.eng == nil {
		return nil, "", ErrNoPool
	}
	c, err := s.eng.Resolve(envID)
	if err != nil {
		return nil, "", err
	}
	v, err := c.ping(ctx)
	if err != nil {
		return nil, "", err
	}
	return c, v, nil
}

// Status reports whether envID is a Podman environment. A refusal the
// operator can act on comes back as a reason, not an error.
func (s *Service) Status(ctx context.Context, envID string) (Status, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	_, v, err := s.connect(ctx, envID)
	if err != nil {
		if code, ok := refusalCode(err); ok {
			return Status{Reason: code}, nil
		}
		return Status{}, err
	}
	return Status{Podman: true, APIVersion: v}, nil
}

// Pods lists every pod on envID, with a running tally per pod.
func (s *Service) Pods(ctx context.Context, envID string) ([]Pod, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	c, _, err := s.connect(ctx, envID)
	if err != nil {
		return nil, err
	}
	resp, err := c.do(ctx, http.MethodGet, "/pods/json", nil, nil, "")
	if err != nil {
		return nil, err
	}
	var raw []libpodPodList
	if err := decode(resp, "pod list", &raw); err != nil {
		return nil, err
	}
	out := make([]Pod, 0, len(raw))
	for _, p := range raw {
		pod := Pod{
			ID: p.ID, Name: p.Name, Status: p.Status, Created: p.Created, InfraID: p.InfraID,
			Networks: nonNil(p.Networks), Labels: p.Labels, ContainerCount: len(p.Containers),
			Containers: make([]PodContainer, 0, len(p.Containers)), EnvironmentID: envID,
		}
		for _, ct := range p.Containers {
			if strings.EqualFold(ct.Status, "running") {
				pod.RunningCount++
			}
			pod.Containers = append(pod.Containers, PodContainer{ID: ct.ID, Name: ct.Names, State: ct.Status})
		}
		out = append(out, pod)
	}
	s.sweepSpecs(ctx, envID, out)
	return out, nil
}

// Pod inspects one pod.
func (s *Service) Pod(ctx context.Context, envID, ref string) (*PodDetail, error) {
	if !validPodRef(ref) {
		return nil, ErrInvalidPod
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	c, _, err := s.connect(ctx, envID)
	if err != nil {
		return nil, err
	}
	resp, err := c.do(ctx, http.MethodGet, "/pods/"+ref+"/json", nil, nil, "")
	if err != nil {
		return nil, notFoundAs(err, ErrPodNotFound)
	}
	var raw libpodPodInspect
	if err := decode(resp, "pod inspect", &raw); err != nil {
		return nil, err
	}
	d := &PodDetail{
		ID: raw.ID, Name: raw.Name, State: raw.State, Created: raw.Created, Hostname: raw.Hostname,
		InfraContainerID: raw.InfraContainerID, SharedNamespaces: nonNil(raw.SharedNamespaces),
		Labels: raw.Labels, Containers: make([]PodContainer, 0, len(raw.Containers)),
	}
	for _, ct := range raw.Containers {
		d.Containers = append(d.Containers, PodContainer{ID: ct.ID, Name: ct.Name, State: ct.State})
	}
	return d, nil
}

// PodAction runs one lifecycle verb on a pod.
func (s *Service) PodAction(ctx context.Context, envID, ref, action string) error {
	if !validPodRef(ref) {
		return ErrInvalidPod
	}
	if !validPodAction(action) {
		return ErrInvalidAction
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	c, _, err := s.connect(ctx, envID)
	if err != nil {
		return err
	}
	_, err = c.do(ctx, http.MethodPost, "/pods/"+ref+"/"+action, nil, nil, "")
	return notFoundAs(err, ErrPodNotFound)
}

// RemovePod deletes a pod; force also removes its running containers.
func (s *Service) RemovePod(ctx context.Context, envID, ref string, force bool) error {
	if !validPodRef(ref) {
		return ErrInvalidPod
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	c, _, err := s.connect(ctx, envID)
	if err != nil {
		return err
	}
	var q url.Values
	if force {
		q = url.Values{"force": {"true"}}
	}
	_, err = c.do(ctx, http.MethodDelete, "/pods/"+ref, q, nil, "")
	err = notFoundAs(err, ErrPodNotFound)
	if err == nil || errors.Is(err, ErrPodNotFound) {
		// ref is a name or an id; a row keyed by the other form is left to the list sweep.
		s.dropSpec(ctx, envID, ref)
	}
	return err
}

// GenerateKube returns the Kubernetes YAML Podman generates for a pod or container.
func (s *Service) GenerateKube(ctx context.Context, envID, ref string) (string, error) {
	if !validPodRef(ref) {
		return "", ErrInvalidPod
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	c, _, err := s.connect(ctx, envID)
	if err != nil {
		return "", err
	}
	resp, err := c.do(ctx, http.MethodGet, "/generate/kube", url.Values{"names": {ref}}, nil, "")
	if err != nil {
		return "", notFoundAs(err, ErrPodNotFound)
	}
	return string(resp.body), nil
}

// PlayKube creates the pods, containers and volumes the YAML describes.
func (s *Service) PlayKube(ctx context.Context, envID string, req KubeRequest) (*KubeReport, error) {
	q := url.Values{"start": {"true"}}
	if req.Replace {
		q.Set("replace", "true")
	}
	return s.kube(ctx, envID, http.MethodPost, req, q)
}

// DownKube tears down what the same YAML created.
func (s *Service) DownKube(ctx context.Context, envID string, req KubeRequest) (*KubeReport, error) {
	var q url.Values
	if req.Force {
		q = url.Values{"force": {"true"}}
	}
	return s.kube(ctx, envID, http.MethodDelete, req, q)
}

func (s *Service) kube(ctx context.Context, envID, method string, req KubeRequest, q url.Values) (*KubeReport, error) {
	if !validKubeYAML(req.YAML) {
		return nil, ErrInvalidYAML
	}
	ctx, cancel := context.WithTimeout(ctx, kubeTimeout)
	defer cancel()
	c, _, err := s.connect(ctx, envID)
	if err != nil {
		return nil, err
	}
	resp, err := c.do(ctx, method, "/play/kube", q, strings.NewReader(req.YAML), "application/yaml")
	if err != nil {
		return nil, err
	}
	var raw libpodKubeReport
	if err := decode(resp, "kube report", &raw); err != nil {
		return nil, err
	}
	rep := &KubeReport{Pods: []string{}, Volumes: []string{}}
	for _, p := range raw.Pods {
		rep.Pods = append(rep.Pods, p.ID)
		rep.Errors = append(rep.Errors, p.ContainerErrors...)
	}
	for _, v := range raw.Volumes {
		rep.Volumes = append(rep.Volumes, v.Name)
	}
	// A replacing play may echo the pod it removed; only a teardown's report names removals, so a
	// removed id never counts as a created pod and hides the new one from recordKubeSpec.
	switch method {
	case http.MethodDelete:
		for _, p := range raw.RmReport {
			rep.Pods = append(rep.Pods, p.ID)
		}
		for _, v := range raw.VolumeRmReport {
			rep.Volumes = append(rep.Volumes, v.ID)
		}
		s.dropSpec(ctx, envID, singlePodName(req.YAML))
	case http.MethodPost:
		s.recordKubeSpec(ctx, envID, req.YAML, rep)
	}
	return rep, nil
}

// notFoundAs turns libpod's 404 into the named sentinel, keeping its message as the cause.
func notFoundAs(err, sentinel error) error {
	var le *LibpodError
	if errors.As(err, &le) && le.Status == http.StatusNotFound {
		return fmt.Errorf("%w: %w", sentinel, err)
	}
	return err
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
