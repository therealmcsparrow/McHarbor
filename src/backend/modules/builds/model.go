// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package builds builds container images from a Git repository on a flagged
// builder environment and pushes them to a registry.
package builds

// Run statuses. A run moves queued → running → one of the three final states.
const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
)

// Run triggers, recorded on each run so history says why it started.
const (
	TriggerManual   = "manual"
	TriggerSchedule = "schedule"
	TriggerWebhook  = "webhook"
)

// Builder values: how a definition turns its repository into an image.
const (
	BuilderDockerfile = "dockerfile"
	BuilderRailpack   = "railpack"
	BuilderNixpacks   = "nixpacks"
)

// Definition is one image build: where the source lives, how to build it and
// where the result goes. GitTokenRef and secret build args are `${secret:NAME}`
// references, so no credential is ever stored or returned in clear.
type Definition struct {
	ID                   string            `json:"id"`
	Name                 string            `json:"name"`
	RepoURL              string            `json:"repoUrl"`
	Ref                  string            `json:"ref"`
	GitUsername          string            `json:"gitUsername"`
	GitTokenRef          string            `json:"gitTokenRef"`
	ContextPath          string            `json:"contextPath"`
	DockerfilePath       string            `json:"dockerfilePath"`
	Builder              string            `json:"builder"`
	PlanNetwork          bool              `json:"planNetwork"`
	Target               string            `json:"target"`
	BuildArgs            map[string]string `json:"buildArgs"`
	Platforms            []string          `json:"platforms"`
	TagTemplates         []string          `json:"tagTemplates"`
	Repository           string            `json:"repository"`
	Push                 bool              `json:"push"`
	NoCache              bool              `json:"noCache"`
	BuilderEnvironmentID string            `json:"builderEnvironmentId"`
	Schedule             string            `json:"schedule"`
	ScheduleEnabled      bool              `json:"scheduleEnabled"`
	RedeployStacks       bool              `json:"redeployStacks"`
	WebhookConfigured    bool              `json:"webhookConfigured"`
	LastRunAt            string            `json:"lastRunAt,omitempty"`
	LastStatus           string            `json:"lastStatus"`
	CreatedBy            string            `json:"createdBy"`
	CreatedAt            string            `json:"createdAt"`
	UpdatedAt            string            `json:"updatedAt"`
}

// DefinitionInput is the create and update body. Every field is replaced on
// update, which keeps the form and the CLI on one shape.
type DefinitionInput struct {
	Name                 string            `json:"name"`
	RepoURL              string            `json:"repoUrl"`
	Ref                  string            `json:"ref"`
	GitUsername          string            `json:"gitUsername"`
	GitTokenRef          string            `json:"gitTokenRef"`
	ContextPath          string            `json:"contextPath"`
	DockerfilePath       string            `json:"dockerfilePath"`
	Builder              string            `json:"builder"`
	PlanNetwork          bool              `json:"planNetwork"`
	Target               string            `json:"target"`
	BuildArgs            map[string]string `json:"buildArgs"`
	Platforms            []string          `json:"platforms"`
	TagTemplates         []string          `json:"tagTemplates"`
	Repository           string            `json:"repository"`
	Push                 bool              `json:"push"`
	NoCache              bool              `json:"noCache"`
	BuilderEnvironmentID string            `json:"builderEnvironmentId"`
	Schedule             string            `json:"schedule"`
	ScheduleEnabled      bool              `json:"scheduleEnabled"`
	RedeployStacks       bool              `json:"redeployStacks"`
}

// Run is one execution of a definition. Log is omitted from list responses and
// served by the log route, because a build log can reach a megabyte.
type Run struct {
	ID              string            `json:"id"`
	DefinitionID    string            `json:"definitionId"`
	DefinitionName  string            `json:"definitionName,omitempty"`
	EnvironmentID   string            `json:"environmentId"`
	Status          string            `json:"status"`
	Trigger         string            `json:"trigger"`
	Ref             string            `json:"ref"`
	CommitSHA       string            `json:"commitSha"`
	ImageRefs       []string          `json:"imageRefs"`
	ImageDigest     string            `json:"imageDigest"`
	SBOMID          string            `json:"sbomId"`
	SBOMError       string            `json:"sbomError"`
	SPDXSBOMID      string            `json:"spdxSbomId"`
	SPDXSBOMError   string            `json:"spdxSbomError"`
	Redeploys       []RedeployOutcome `json:"redeploys"`
	Error           string            `json:"error"`
	CancelRequested bool              `json:"cancelRequested"`
	StartedBy       string            `json:"startedBy"`
	StartedAt       string            `json:"startedAt,omitempty"`
	FinishedAt      string            `json:"finishedAt,omitempty"`
	CreatedAt       string            `json:"createdAt"`
	UpdatedAt       string            `json:"updatedAt"`
}

// RunLog is a slice of a run's log from Offset, so a poller asks only for what
// it has not seen; Done tells it to stop polling.
type RunLog struct {
	RunID  string `json:"runId"`
	Status string `json:"status"`
	Offset int    `json:"offset"`
	Next   int    `json:"next"`
	Text   string `json:"text"`
	Done   bool   `json:"done"`
}

// Builder is an environment flagged as allowed to run builds.
type Builder struct {
	ID            string `json:"id"`
	EnvironmentID string `json:"environmentId"`
	CreatedBy     string `json:"createdBy"`
	CreatedAt     string `json:"createdAt"`
	// MultiPlatform is ready, unsupported or connection: whether a definition with several
	// platforms would be accepted on this builder now. Filled on the list route only.
	MultiPlatform string `json:"multiPlatform,omitempty"`
}

// RunStarted answers a run request with the run it queued.
type RunStarted struct {
	Run Run `json:"run"`
}

// WebhookSecret carries a freshly minted webhook secret, the only response that
// ever holds it, with the path a forge posts to.
type WebhookSecret struct {
	DefinitionID string `json:"definitionId"`
	Secret       string `json:"secret"`
	Path         string `json:"path"`
}

// WebhookAccepted answers a verified delivery; Started is false when the push
// was for another ref or a build was already running.
type WebhookAccepted struct {
	Started bool   `json:"started"`
	RunID   string `json:"runId,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// CachePruneResult reports what a builder's cache prune reclaimed.
type CachePruneResult struct {
	EnvironmentID  string `json:"environmentId"`
	CachesDeleted  int    `json:"cachesDeleted"`
	SpaceReclaimed uint64 `json:"spaceReclaimed"`
}
