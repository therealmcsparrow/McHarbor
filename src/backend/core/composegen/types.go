// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package composegen turns the inspect data of running containers into one Compose project.
// It is pure: callers fetch the inspect data, and the result names every field Compose could
// not express, so a conversion never drops something without saying so.
package composegen

import (
	"github.com/moby/moby/api/types/container"
	"gopkg.in/yaml.v3"
)

// SecretRefsLabel is the label the containers module writes its ${secret:NAME} references to; it
// must stay equal to the constant in modules/containers/secretrefs.go.
const SecretRefsLabel = "com.mcharbor.secret-refs" //nolint:gosec // G101 false positive: a Docker label key, not a credential

// Severity ranks a Note: info explains a choice, warning names something that behaves differently.
type Severity string

// The two severities a Note carries.
const (
	SeverityInfo    Severity = "info"
	SeverityWarning Severity = "warning"
)

// Note codes are a closed set; the frontend translates each under containers:composeConvert.notes.
const (
	NoteAnonymousVolume     = "anonymous_volume"
	NoteExternalVolumes     = "external_volumes"
	NoteExternalNetworks    = "external_networks"
	NoteDefaultBridge       = "default_bridge"
	NoteDefaultBridgeMixed  = "default_bridge_dropped"
	NoteAutoRemove          = "auto_remove"
	NoteLinksDropped        = "links_dropped"
	NotePublishAllPorts     = "publish_all_ports"
	NoteUnsupportedResource = "unsupported_resources"
	NoteUnsupportedMount    = "unsupported_mount"
	NoteSecretMount         = "secret_mount"
	NoteAlreadyCompose      = "already_compose"
	NoteEnvVariables        = "env_variables"
	NoteNetworkModePorts    = "network_mode_ports"
)

// Note is one thing the conversion changed or could not express. Service is empty for a
// project-wide note; Detail names the affected value (a volume, a field list).
type Note struct {
	Code     string   `json:"code"`
	Severity Severity `json:"severity"`
	Service  string   `json:"service,omitempty"`
	Detail   string   `json:"detail,omitempty"`
}

// ImageDefaults carries what the image already provides, so the generator leaves it out of the
// service instead of copying the image's own environment, command and labels into the file.
type ImageDefaults struct {
	Env         []string
	Labels      map[string]string
	Cmd         []string
	Entrypoint  []string
	User        string
	WorkingDir  string
	StopSignal  string
	Healthcheck *container.HealthConfig
	Exposed     []string
}

// Input is one container to convert.
type Input struct {
	Inspect container.InspectResponse
	Image   *ImageDefaults
}

// Options tunes a conversion.
type Options struct {
	// WithholdEnv reports whether an environment value is credential-like. Such a value never
	// appears in the YAML: the service references ${NAME} and the value is returned in Variables.
	WithholdEnv func(name, value string) bool
	// SecretMountPath is the destination of the managed secret-files mount, which the stack
	// re-creates by itself and so is not copied.
	SecretMountPath string
}

// Result is a generated project.
type Result struct {
	YAML string `json:"yaml"`
	// Services lists the generated service names in input order.
	Services []string `json:"services"`
	// Variables holds the values the YAML references as ${NAME}; callers store them as the
	// stack's environment and mask them before showing them to anyone.
	Variables map[string]string `json:"-"`
	// VariableNames is the sorted set of Variables keys, safe to show.
	VariableNames []string `json:"variableNames"`
	// SecretFileMode is true when a container received its secret references as files.
	SecretFileMode bool   `json:"secretFileMode"`
	Notes          []Note `json:"notes"`
	// ContainerNames maps each service to the container name it was generated from.
	ContainerNames map[string]string `json:"containerNames"`
}

// File is the generated Compose document; it is exported so a round-trip test can parse it back.
type File struct {
	Services map[string]*Service  `yaml:"services"`
	Networks map[string]*External `yaml:"networks,omitempty"`
	Volumes  map[string]*External `yaml:"volumes,omitempty"`
}

// External declares a network or volume that already exists and must survive `compose down`.
type External struct {
	External bool `yaml:"external"`
}

// quoted forces a double-quoted scalar, which keeps "22:22" from reading as a sexagesimal number.
type quoted string

// MarshalYAML implements yaml.Marshaler.
func (q quoted) MarshalYAML() (any, error) {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Style: yaml.DoubleQuotedStyle, Value: string(q)}, nil
}

// Service is one Compose service as the generator writes it.
type Service struct {
	Image         string                 `yaml:"image,omitempty"`
	ContainerName string                 `yaml:"container_name,omitempty"`
	Hostname      string                 `yaml:"hostname,omitempty"`
	Domainname    string                 `yaml:"domainname,omitempty"`
	Command       []string               `yaml:"command,omitempty"`
	Entrypoint    *[]string              `yaml:"entrypoint,omitempty"`
	Environment   map[string]*string     `yaml:"environment,omitempty"`
	Ports         []quoted               `yaml:"ports,omitempty"`
	Expose        []quoted               `yaml:"expose,omitempty"`
	Volumes       []quoted               `yaml:"volumes,omitempty"`
	VolumesFrom   []string               `yaml:"volumes_from,omitempty"`
	Tmpfs         []quoted               `yaml:"tmpfs,omitempty"`
	Networks      map[string]*ServiceNet `yaml:"networks,omitempty"`
	NetworkMode   string                 `yaml:"network_mode,omitempty"`
	Links         []string               `yaml:"links,omitempty"`
	Restart       string                 `yaml:"restart,omitempty"`
	Labels        map[string]string      `yaml:"labels,omitempty"`
	Annotations   map[string]string      `yaml:"annotations,omitempty"`
	Healthcheck   *Healthcheck           `yaml:"healthcheck,omitempty"`
	WorkingDir    string                 `yaml:"working_dir,omitempty"`
	User          string                 `yaml:"user,omitempty"`
	GroupAdd      []string               `yaml:"group_add,omitempty"`
	Privileged    bool                   `yaml:"privileged,omitempty"`
	ReadOnly      bool                   `yaml:"read_only,omitempty"`
	Init          *bool                  `yaml:"init,omitempty"`
	TTY           bool                   `yaml:"tty,omitempty"`
	StdinOpen     bool                   `yaml:"stdin_open,omitempty"`
	CapAdd        []string               `yaml:"cap_add,omitempty"`
	CapDrop       []string               `yaml:"cap_drop,omitempty"`
	SecurityOpt   []string               `yaml:"security_opt,omitempty"`
	Sysctls       map[string]string      `yaml:"sysctls,omitempty"`
	Devices       []string               `yaml:"devices,omitempty"`
	DeviceCgroups []string               `yaml:"device_cgroup_rules,omitempty"`
	ExtraHosts    []string               `yaml:"extra_hosts,omitempty"`
	DNS           []string               `yaml:"dns,omitempty"`
	DNSSearch     []string               `yaml:"dns_search,omitempty"`
	DNSOpt        []string               `yaml:"dns_opt,omitempty"`
	Logging       *Logging               `yaml:"logging,omitempty"`
	StopSignal    string                 `yaml:"stop_signal,omitempty"`
	StopGrace     string                 `yaml:"stop_grace_period,omitempty"`
	IPC           string                 `yaml:"ipc,omitempty"`
	PID           string                 `yaml:"pid,omitempty"`
	UTS           string                 `yaml:"uts,omitempty"`
	UsernsMode    string                 `yaml:"userns_mode,omitempty"`
	CgroupParent  string                 `yaml:"cgroup_parent,omitempty"`
	Runtime       string                 `yaml:"runtime,omitempty"`
	ShmSize       int64                  `yaml:"shm_size,omitempty"`
	OomScoreAdj   int                    `yaml:"oom_score_adj,omitempty"`
	StorageOpt    map[string]string      `yaml:"storage_opt,omitempty"`
	Ulimits       map[string]*Ulimit     `yaml:"ulimits,omitempty"`
	CPUs          float64                `yaml:"cpus,omitempty"`
	CPUShares     int64                  `yaml:"cpu_shares,omitempty"`
	CPUPeriod     int64                  `yaml:"cpu_period,omitempty"`
	CPUQuota      int64                  `yaml:"cpu_quota,omitempty"`
	CPUSet        string                 `yaml:"cpuset,omitempty"`
	MemLimit      int64                  `yaml:"mem_limit,omitempty"`
	MemReserve    int64                  `yaml:"mem_reservation,omitempty"`
	MemSwap       int64                  `yaml:"memswap_limit,omitempty"`
	MemSwappiness *int64                 `yaml:"mem_swappiness,omitempty"`
	OomKillDis    bool                   `yaml:"oom_kill_disable,omitempty"`
	PidsLimit     *int64                 `yaml:"pids_limit,omitempty"`
	Deploy        *Deploy                `yaml:"deploy,omitempty"`
}

// ServiceNet is a service's attachment to one network.
type ServiceNet struct {
	Aliases     []string `yaml:"aliases,omitempty"`
	IPv4Address string   `yaml:"ipv4_address,omitempty"`
	IPv6Address string   `yaml:"ipv6_address,omitempty"`
}

// Healthcheck is the service healthcheck block.
type Healthcheck struct {
	Test          []string `yaml:"test,omitempty"`
	Interval      string   `yaml:"interval,omitempty"`
	Timeout       string   `yaml:"timeout,omitempty"`
	Retries       int      `yaml:"retries,omitempty"`
	StartPeriod   string   `yaml:"start_period,omitempty"`
	StartInterval string   `yaml:"start_interval,omitempty"`
	Disable       bool     `yaml:"disable,omitempty"`
}

// Logging is the service log driver block.
type Logging struct {
	Driver  string            `yaml:"driver,omitempty"`
	Options map[string]string `yaml:"options,omitempty"`
}

// Ulimit is one ulimits entry.
type Ulimit struct {
	Soft int64 `yaml:"soft"`
	Hard int64 `yaml:"hard"`
}

// Deploy carries the device reservations, the one place Compose expresses a GPU request.
type Deploy struct {
	Resources DeployResources `yaml:"resources"`
}

// DeployResources holds the reservations block of Deploy.
type DeployResources struct {
	Reservations DeployReservations `yaml:"reservations"`
}

// DeployReservations lists the requested devices.
type DeployReservations struct {
	Devices []DeviceReservation `yaml:"devices,omitempty"`
}

// DeviceReservation is one deploy.resources.reservations.devices entry.
type DeviceReservation struct {
	Driver       string            `yaml:"driver,omitempty"`
	Count        any               `yaml:"count,omitempty"`
	DeviceIDs    []string          `yaml:"device_ids,omitempty"`
	Capabilities []string          `yaml:"capabilities"`
	Options      map[string]string `yaml:"options,omitempty"`
}
