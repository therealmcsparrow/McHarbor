// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import "time"

// Status says whether an environment serves the libpod API. Reason is the
// i18n code of why not, so the page can explain instead of erroring.
type Status struct {
	Podman     bool   `json:"podman"`
	APIVersion string `json:"apiVersion,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// Pod is one row of the pod list. RunningCount is derived here because the
// list report carries per-container status but no tally.
type Pod struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Status         string            `json:"status"`
	Created        time.Time         `json:"created"`
	InfraID        string            `json:"infraId,omitempty"`
	Networks       []string          `json:"networks"`
	Labels         map[string]string `json:"labels,omitempty"`
	ContainerCount int               `json:"containerCount"`
	RunningCount   int               `json:"runningCount"`
	Containers     []PodContainer    `json:"containers"`
	EnvironmentID  string            `json:"environmentId"`
}

// PodContainer is one container inside a pod.
type PodContainer struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"`
}

// PodDetail is the subset of libpod's pod inspect the page shows.
type PodDetail struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	State            string            `json:"state"`
	Created          time.Time         `json:"created"`
	Hostname         string            `json:"hostname,omitempty"`
	InfraContainerID string            `json:"infraContainerId,omitempty"`
	SharedNamespaces []string          `json:"sharedNamespaces"`
	Labels           map[string]string `json:"labels,omitempty"`
	Containers       []PodContainer    `json:"containers"`
}

// KubeRequest is the body of play and down. The YAML travels as a JSON string
// so the CLI's --data file and the page post the same shape.
type KubeRequest struct {
	YAML    string `json:"yaml"`
	Replace bool   `json:"replace,omitempty"`
	Force   bool   `json:"force,omitempty"`
}

// KubeReport lists what play created or down removed.
type KubeReport struct {
	Pods    []string `json:"pods"`
	Volumes []string `json:"volumes"`
	Errors  []string `json:"errors,omitempty"`
}

// libpodPodList mirrors one entry of GET /libpod/pods/json.
type libpodPodList struct {
	ID         string            `json:"Id"`
	Name       string            `json:"Name"`
	Status     string            `json:"Status"`
	Created    time.Time         `json:"Created"`
	InfraID    string            `json:"InfraId"`
	Networks   []string          `json:"Networks"`
	Labels     map[string]string `json:"Labels"`
	Containers []struct {
		ID     string `json:"Id"`
		Names  string `json:"Names"`
		Status string `json:"Status"`
	} `json:"Containers"`
}

// libpodPodInspect mirrors GET /libpod/pods/{name}/json.
type libpodPodInspect struct {
	ID               string            `json:"Id"`
	Name             string            `json:"Name"`
	State            string            `json:"State"`
	Created          time.Time         `json:"Created"`
	Hostname         string            `json:"Hostname"`
	InfraContainerID string            `json:"InfraContainerID"`
	SharedNamespaces []string          `json:"SharedNamespaces"`
	Labels           map[string]string `json:"Labels"`
	Containers       []struct {
		ID    string `json:"Id"`
		Name  string `json:"Name"`
		State string `json:"State"`
	} `json:"Containers"`
}

// libpodKubeReport mirrors the fields of play kube's report the plugin reads,
// for both play (Pods, Volumes) and teardown (RmReport, VolumeRmReport).
type libpodKubeReport struct {
	Pods []struct {
		ID              string   `json:"ID"`
		ContainerErrors []string `json:"ContainerErrors"`
	} `json:"Pods"`
	Volumes []struct {
		Name string `json:"Name"`
	} `json:"Volumes"`
	RmReport []struct {
		ID string `json:"Id"`
	} `json:"RmReport"`
	VolumeRmReport []struct {
		ID string `json:"Id"`
	} `json:"VolumeRmReport"`
}
