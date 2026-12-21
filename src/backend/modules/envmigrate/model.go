// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package envmigrate

// Run modes: per_stack keeps each stack down only for its own copy; window stops everything first.
const (
	ModePerStack = "per_stack"
	ModeWindow   = "window"
)

// Migration statuses, the closed set the env_migrations CHECK allows.
const (
	StatusPlanned    = "planned"
	StatusRunning    = "running"
	StatusPaused     = "paused"
	StatusDone       = "done"
	StatusRolledBack = "rolled_back"
	StatusFailed     = "failed"
	StatusCancelled  = "cancelled"
)

// Item kinds a run carries; volumes and folders travel inside their stack's item.
const (
	KindStack     = "stack"
	KindContainer = "container"
	KindSecret    = "secret"
)

// Item statuses. The stack steps run in this order; a restart resumes from the copy step.
const (
	ItemPending    = "pending"
	ItemImages     = "images"
	ItemStopping   = "stopping"
	ItemCopying    = "copying"
	ItemRehoming   = "rehoming"
	ItemStarting   = "starting"
	ItemVerifying  = "verifying"
	ItemDone       = "done"
	ItemFailed     = "failed"
	ItemRolledBack = "rolled_back"
	ItemSkipped    = "skipped"
)

// Finding severities: a blocking finding stops Start; a warning is shown and allowed.
const (
	SeverityBlocking = "blocking"
	SeverityWarning  = "warning"
)

// Finding codes the plan reports; the frontend labels exactly this set.
const (
	FindingStackExists        = "stack_exists"
	FindingPortClash          = "port_clash"
	FindingVolumeNotEmpty     = "volume_not_empty"
	FindingNetworkMissing     = "network_missing"
	FindingArchDiffers        = "arch_differs"
	FindingImageWrongArch     = "local_image_wrong_arch"
	FindingSlowCopy           = "docker_copy_fallback"
	FindingDataRootUnset      = "data_root_unset"
	FindingDataRootDiffers    = "data_root_differs"
	FindingContainerName      = "container_name_clash"
	FindingVolumeDriver       = "volume_driver_unsupported"
	FindingCopyUnavailable    = "copy_unavailable"
	FindingMoverUnavailable   = "mover_unavailable"
	FindingForbidden          = "forbidden"
	FindingSecretExists       = "secret_exists"
	FindingFolderRefused      = "folder_refused"
	FindingSameEnvironment    = "same_environment"
	FindingTargetUnreachable  = "target_unreachable"
	FindingSourceUnreachable  = "source_unreachable"
	FindingProbeFailed        = "probe_failed"
	FindingFolderNotSelected  = "folder_not_selected"
	FindingStackNotRunning    = "stack_not_running"
	FindingContainerVolumeUse = "container_volume_exists"
	FindingDockerSocket       = "docker_socket"
	FindingCopyTimeout        = "copy_exceeds_timeout"
	FindingDataRootMove       = "data_root_move_running"
	// FindingSealedVolume notes a sealed secret volume left out of the copy: the target deploy
	// rematerialises it from the vault, so its bytes never travel.
	FindingSealedVolume = "sealed_volume_rematerialised"
)

// Reasons a workload is listed but not moved.
const (
	NotMovedPluginManaged = "plugin_managed"
	NotMovedSwarm         = "swarm"
	NotMovedDevices       = "devices"
	NotMovedSelf          = "mcharbor"
	NotMovedUnmanaged     = "compose_unmanaged"
	// NotMovedSealed is a standalone container with a sealed secret volume: the container mover
	// refuses one, and no deploy exists to rematerialise it on the target.
	NotMovedSealed = "sealed_secret_volume"
)

// Secret plan actions.
const (
	SecretCopy   = "copy"
	SecretExists = "exists"
	SecretStack  = "moves_with_stack"
	SecretGlobal = "global"
)

// Finding is one thing the plan found on the target or the source.
type Finding struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Subject  string `json:"subject,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

// PlanVolume is one named volume a stack or container carries, with its measured size.
type PlanVolume struct {
	Name  string `json:"name"`
	Files int64  `json:"files"`
	Bytes int64  `json:"bytes"`
}

// PlanFolder is one host folder a stack binds. DataRoot folders always copy; any other folder copies
// only when Selected, and a system path is Refused.
type PlanFolder struct {
	Path     string   `json:"path"`
	Stacks   []string `json:"stacks"`
	DataRoot bool     `json:"dataRoot"`
	Selected bool     `json:"selected"`
	Refused  bool     `json:"refused"`
	Files    int64    `json:"files"`
	Bytes    int64    `json:"bytes"`
}

// PlanImage is one image a stack runs; LocalOnly has no registry digest, so it is transferred.
type PlanImage struct {
	Ref       string `json:"ref"`
	LocalOnly bool   `json:"localOnly"`
	Arch      string `json:"arch,omitempty"`
}

// PlanStack is one managed stack the run moves.
type PlanStack struct {
	ID               string       `json:"id"`
	Name             string       `json:"name"`
	Group            string       `json:"group"`
	Volumes          []PlanVolume `json:"volumes"`
	Folders          []string     `json:"folders"`
	Images           []PlanImage  `json:"images"`
	Ports            []string     `json:"ports"`
	ContainerNames   []string     `json:"containerNames"`
	ExternalNetworks []string     `json:"externalNetworks"`
	Services         int          `json:"services"`
	Running          bool         `json:"running"`
	Bytes            int64        `json:"bytes"`
	Files            int64        `json:"files"`
	DowntimeSeconds  int64        `json:"downtimeSeconds"`
	Blocked          bool         `json:"blocked"`
}

// PlanContainer is one standalone container the run moves through the container move.
type PlanContainer struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Image   string       `json:"image"`
	Volumes []PlanVolume `json:"volumes"`
	Ports   []string     `json:"ports"`
	Bytes   int64        `json:"bytes"`
	Blocked bool         `json:"blocked"`
}

// PlanSecret is one secret a moving stack references; plans carry names, never values.
type PlanSecret struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Action string   `json:"action"`
	Stacks []string `json:"stacks"`
}

// NotMoved is a workload the run leaves on the source, with its reason.
type NotMoved struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// Plan is the dry run: what moves, what does not and why, what was found, and how long it takes.
type Plan struct {
	SourceEnv     string          `json:"sourceEnv"`
	TargetEnv     string          `json:"targetEnv"`
	SourceName    string          `json:"sourceName"`
	TargetName    string          `json:"targetName"`
	Mode          string          `json:"mode"`
	Route         string          `json:"route"`
	CopyAvailable bool            `json:"copyAvailable"`
	SourceArch    string          `json:"sourceArch,omitempty"`
	TargetArch    string          `json:"targetArch,omitempty"`
	Stacks        []PlanStack     `json:"stacks"`
	Containers    []PlanContainer `json:"containers"`
	Secrets       []PlanSecret    `json:"secrets"`
	Folders       []PlanFolder    `json:"folders"`
	NotMoved      []NotMoved      `json:"notMoved"`
	Findings      []Finding       `json:"findings"`
	TotalBytes    int64           `json:"totalBytes"`
	ThroughputBps int64           `json:"throughputBps"`
	// SourceDataRoot and TargetDataRoot are the committed data roots, empty when unset.
	SourceDataRoot string `json:"sourceDataRoot,omitempty"`
	TargetDataRoot string `json:"targetDataRoot,omitempty"`
	// Maintenance names the environments this run put into maintenance, so it ends only those.
	Maintenance []string `json:"maintenance,omitempty"`
}

// Blocking reports whether any finding blocks the start.
func (p Plan) Blocking() bool {
	for _, f := range p.Findings {
		if f.Severity == SeverityBlocking {
			return true
		}
	}
	return false
}

// PlanRequest is the body of POST /envmigrate/plan.
type PlanRequest struct {
	SourceEnv string `json:"sourceEnv"`
	TargetEnv string `json:"targetEnv"`
	// Mode is per_stack (default) or window.
	Mode string `json:"mode,omitempty"`
	// Folders are host folders outside the data root the operator ticked for copying.
	Folders []string `json:"folders,omitempty"`
	// AutoRollback defaults to true: a failed verification rolls the stack back by itself.
	AutoRollback *bool `json:"autoRollback,omitempty"`
	// DeepVerify adds a per-file sha256 comparison to the verification; slow, off by default.
	DeepVerify bool `json:"deepVerify,omitempty"`
	// SkipProbe skips the 64 MiB throughput probe; the estimate then stays empty.
	SkipProbe bool `json:"skipProbe,omitempty"`
}

// Migration is one env_migrations row with its items.
type Migration struct {
	ID                  string `json:"id"`
	SourceEnv           string `json:"sourceEnv"`
	TargetEnv           string `json:"targetEnv"`
	Mode                string `json:"mode"`
	Status              string `json:"status"`
	AutoRollback        bool   `json:"autoRollback"`
	DeepVerify          bool   `json:"deepVerify"`
	Plan                Plan   `json:"plan"`
	CreatedBy           string `json:"createdBy,omitempty"`
	CreatedByName       string `json:"createdByName,omitempty"`
	CreatedAt           string `json:"createdAt"`
	StartedBy           string `json:"startedBy,omitempty"`
	StartedByName       string `json:"startedByName,omitempty"`
	StartedAt           string `json:"startedAt,omitempty"`
	FinishedAt          string `json:"finishedAt,omitempty"`
	CommittedContainers string `json:"committedContainers,omitempty"`
	CommittedVolumes    string `json:"committedVolumes,omitempty"`
	LastError           string `json:"lastError,omitempty"`
	Items               []Item `json:"items"`
}

// Item is one env_migration_items row: a stack, a standalone container or a secret copy.
type Item struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	Ref        string     `json:"ref"`
	GroupKey   string     `json:"groupKey"`
	Position   int        `json:"position"`
	Status     string     `json:"status"`
	BytesTotal int64      `json:"bytesTotal"`
	BytesDone  int64      `json:"bytesDone"`
	SrcFiles   int64      `json:"srcFiles"`
	DstFiles   int64      `json:"dstFiles"`
	Verify     VerifyInfo `json:"verify"`
	Error      string     `json:"error,omitempty"`
	StartedAt  string     `json:"startedAt,omitempty"`
	FinishedAt string     `json:"finishedAt,omitempty"`
}

// VerifyInfo is an item's verification and bookkeeping: per-volume counts, the checks that ran, the
// target container a standalone move created, and the secret copy's new id.
type VerifyInfo struct {
	Volumes       []VolumeCheck `json:"volumes,omitempty"`
	ServicesOK    *bool         `json:"servicesOk,omitempty"`
	PortsOK       *bool         `json:"portsOk,omitempty"`
	Detail        string        `json:"detail,omitempty"`
	TargetID      string        `json:"targetId,omitempty"`
	CopiedID      string        `json:"copiedId,omitempty"`
	CreatedVolume []string      `json:"createdVolumes,omitempty"`
	// Stopped is true once the source was stopped, Rehomed once the stack record points at the target.
	Stopped bool `json:"stopped,omitempty"`
	Rehomed bool `json:"rehomed,omitempty"`
	// RestartPolicies are the source containers' policies the run replaced with "no"; a rollback puts
	// them back before the old copy starts.
	RestartPolicies map[string]RestartPolicy `json:"restartPolicies,omitempty"`
	// CommitError is why a commit step left this item's source containers or volumes behind.
	CommitError string `json:"commitError,omitempty"`
	// SourceRemoved is true once a commit step removed any of this item's containers or volumes from
	// the old host: from then on it can be neither rolled back nor cancelled.
	SourceRemoved bool `json:"sourceRemoved,omitempty"`
}

// VolumeCheck compares one volume or folder between the stopped source and the target.
type VolumeCheck struct {
	Name     string `json:"name"`
	SrcFiles int64  `json:"srcFiles"`
	DstFiles int64  `json:"dstFiles"`
	SrcBytes int64  `json:"srcBytes"`
	DstBytes int64  `json:"dstBytes"`
	Checksum *bool  `json:"checksum,omitempty"`
	OK       bool   `json:"ok"`
}

// Event is one SSE progress message, shaped like the container move's event plus the item it is about.
type Event struct {
	MigrationID      string `json:"migrationId"`
	ItemID           string `json:"itemId,omitempty"`
	Phase            string `json:"phase"`
	Status           string `json:"status"`
	Message          string `json:"message,omitempty"`
	BytesTransferred int64  `json:"bytesTransferred,omitempty"`
	BytesTotal       int64  `json:"bytesTotal,omitempty"`
}

// ConfirmRequest is the body of the destructive steps: commit volumes needs the source environment's
// name typed; every other step needs Confirm.
type ConfirmRequest struct {
	Confirm     bool   `json:"confirm"`
	ConfirmName string `json:"confirmName,omitempty"`
}

// BackupRequest is the body of POST /envmigrate/{id}/backup; an empty passphrase uses a schedule's key.
type BackupRequest struct {
	Passphrase string `json:"passphrase,omitempty"`
}
