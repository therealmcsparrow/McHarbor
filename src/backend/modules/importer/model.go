// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import "context"

// Source kinds an import can read.
const (
	SourceDockge          = "dockge"
	SourceArcane          = "arcane"
	SourcePortainer       = "portainer"
	SourcePortainerBackup = "portainer-backup"
)

// Item kinds and stack types.
const (
	KindStack    = "stack"
	KindRegistry = "registry"

	// StackSwarm and StackKubernetes are the subjects of the stack-import capability: a plugin that
	// declares one records such a stack without starting it, and the importer never names the plugin.
	StackCompose    = "compose"
	StackSwarm      = "swarm"
	StackKubernetes = "kubernetes"
)

// Session states and item decisions.
const (
	StatusStaged    = "staged"
	StatusApplied   = "applied"
	StatusDiscarded = "discarded"
	StatusExpired   = "expired"

	DecisionPending  = "pending"
	DecisionApproved = "approved"
	DecisionSkipped  = "skipped"
	DecisionApplied  = "applied"
	DecisionFailed   = "failed"
)

// Per-mount choices: keep the original folder, copy its data under the data root, or start empty.
const (
	MountKeep  = "keep"
	MountCopy  = "copy"
	MountFresh = "fresh"
)

// Git choices for a Git-backed Portainer stack.
const (
	GitPlain  = "plain"
	GitGitOps = "gitops"
)

// Finding severities; a blocking finding stops an item from being applied.
const (
	SeverityInfo     = "info"
	SeverityWarning  = "warning"
	SeverityBlocking = "blocking"
)

// ScanInput is what one scan reads from. Only the fields of its source kind are set; Token,
// Password and SecretKey are used for the scan and never stored.
type ScanInput struct {
	EnvironmentID string
	// Roots overrides the detected stacks folders (host paths) of a Dockge or Arcane scan.
	Roots []string
	// Depth overrides how deep an Arcane scan looks for project folders.
	Depth int
	// HostFolder reads the folder directly when the tool's container is gone.
	HostFolder bool

	URL       string
	Token     string
	CAPEM     string
	Password  string
	SecretKey string
	// BackupPath is the private temp file an upload was streamed to.
	BackupPath string
	BackupName string
}

// Source reads one kind of tool into staged items.
type Source interface {
	Scan(ctx context.Context, in ScanInput) (*Staged, error)
}

// Staged is a source's answer: what it read, before any review.
type Staged struct {
	Kind     string
	Label    string
	Version  string
	Warnings []Finding
	Items    []StagedItem
	// SourceEnvironmentID is the environment a folder was read on; "" for Portainer.
	SourceEnvironmentID string
	// ToolRunning is true when the old tool's container still runs, so its folder is shared.
	ToolRunning bool
	// Endpoints maps a Portainer endpoint id to its name, for the endpoint to environment map.
	Endpoints map[string]string
	// Roots are the host folders a folder scan read, detected or given, for the audit trail.
	Roots []string
}

// NamedFile is a file shown in the review beside the compose file.
type NamedFile struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// GitSource is where a Git-backed Portainer stack came from. Its password is staged encrypted
// beside the item and never returned; Username is shown so the operator knows whose login it is.
type GitSource struct {
	URL            string `json:"url"`
	Branch         string `json:"branch"`
	Path           string `json:"path"`
	Commit         string `json:"commit,omitempty"`
	HasCredentials bool   `json:"hasCredentials"`
	Username       string `json:"username,omitempty"`
}

// RegistryData is a Portainer registry; Password is staged encrypted and never returned.
type RegistryData struct {
	URL           string `json:"url"`
	Username      string `json:"username"`
	Password      string `json:"-"`
	NeedsPassword bool   `json:"needsPassword"`
}

// StagedItem is one stack or registry a source found.
type StagedItem struct {
	Kind              string
	SourceRef         string
	Name              string
	StackType         string
	PortainerEndpoint string
	// Namespace is the Kubernetes namespace a Portainer Kubernetes stack was deployed to.
	Namespace     string
	Compose       string
	Overrides     []NamedFile
	Env           string
	GlobalEnvKeys []string
	OriginalDir   string
	Git           *GitSource
	// GitPassword is the Git login's password or token when the source carried it; it is staged
	// encrypted and only the GitOps choice uses it.
	GitPassword string
	Registry    *RegistryData
	SkipReason  string
	Notes       []Finding
}

// Finding is one thing the review shows about an item; Detail never holds a credential.
type Finding struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Service  string `json:"service,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

// BindMount is one relative bind of a stack with what the operator needs to decide its fate.
type BindMount struct {
	ID       string `json:"id"`
	Service  string `json:"service"`
	Source   string `json:"source"`
	Target   string `json:"target"`
	HostPath string `json:"hostPath,omitempty"`
	// SizeKiB is -1 when the size could not be measured.
	SizeKiB int64 `json:"sizeKiB"`
	// InUse names how many running containers of the old project still use the folder.
	InUse       int    `json:"inUse"`
	Choice      string `json:"choice"`
	KeepAllowed bool   `json:"keepAllowed"`
	CopyAllowed bool   `json:"copyAllowed"`
	// CopyBlocked is the i18n reason copy is not offered, when it is not.
	CopyBlocked string `json:"copyBlocked,omitempty"`
}

// EnvRow is one variable as the review shows it; a credential-looking value never leaves the
// server. The shape matches the stack .env import's row, so the review reuses its table.
type EnvRow struct {
	Key                 string `json:"key"`
	Line                int    `json:"line"`
	Status              string `json:"status"`
	Secret              bool   `json:"secret"`
	Masked              bool   `json:"masked"`
	Value               string `json:"value"`
	SuggestedName       string `json:"suggestedName"`
	Reference           bool   `json:"reference"`
	Empty               bool   `json:"empty"`
	VaultExists         bool   `json:"vaultExists"`
	VaultExistsLinkable bool   `json:"vaultExistsLinkable"`
	Shared              bool   `json:"shared"`
}

// VaultRow asks that one key be vaulted under Name, or linked to an existing secret.
type VaultRow struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Link bool   `json:"link"`
}

// Choices are the operator's review decisions for one item. Provider is the plugin a Swarm or
// Kubernetes stack is recorded in, picked from the stack-import providers the host lists; Cluster
// and Namespace are where a Kubernetes stack is recorded for, from that plugin's own target list.
type Choices struct {
	Vault     []VaultRow        `json:"vault"`
	Mounts    map[string]string `json:"mounts"`
	GitMode   string            `json:"gitMode"`
	Provider  string            `json:"provider,omitempty"`
	Cluster   string            `json:"cluster,omitempty"`
	Namespace string            `json:"namespace,omitempty"`
}

// ImportProvider is one loaded plugin that can record a Swarm or Kubernetes stack, as the review
// offers it: its label in its own namespace, the key its import route enforces and whether the
// caller holds it at the item's target, and the route a Kubernetes cluster is picked from.
type ImportProvider struct {
	Plugin            string `json:"plugin"`
	LabelKey          string `json:"labelKey"`
	LabelNS           string `json:"labelNs"`
	Permission        string `json:"permission"`
	Allowed           bool   `json:"allowed"`
	NeedsTarget       bool   `json:"needsTarget"`
	TargetsPath       string `json:"targetsPath,omitempty"`
	TargetsPermission string `json:"targetsPermission,omitempty"`
}

// ItemMeta is the non-secret detail of an item, stored as JSON beside its encrypted files.
type ItemMeta struct {
	StackType     string        `json:"stackType"`
	SkipReason    string        `json:"skipReason,omitempty"`
	OriginalDir   string        `json:"originalDir,omitempty"`
	GlobalEnvKeys []string      `json:"globalEnvKeys,omitempty"`
	Git           *GitSource    `json:"git,omitempty"`
	Registry      *RegistryData `json:"registry,omitempty"`
	Mounts        []BindMount   `json:"mounts"`
	OverrideNames []string      `json:"overrideNames,omitempty"`
	// Namespace is the namespace a Portainer Kubernetes stack ran in, the review's default.
	Namespace string `json:"namespace,omitempty"`
}

// Session is one scan and its review, as the list and the page show it.
type Session struct {
	ID                  string     `json:"id"`
	SourceKind          string     `json:"sourceKind"`
	SourceLabel         string     `json:"sourceLabel"`
	SourceEnvironmentID string     `json:"sourceEnvironmentId,omitempty"`
	Version             string     `json:"version"`
	Warnings            []Finding  `json:"warnings"`
	ToolRunning         bool       `json:"toolRunning"`
	Endpoints           []Endpoint `json:"endpoints"`
	CreatedBy           string     `json:"createdBy"`
	Status              string     `json:"status"`
	ExpiresAt           string     `json:"expiresAt"`
	CreatedAt           string     `json:"createdAt"`
	UpdatedAt           string     `json:"updatedAt"`
	ItemCount           int        `json:"itemCount"`
	// ReadPaths are the host folders the scan read; set by Scan for the audit, never stored or sent.
	ReadPaths []string `json:"-"`
}

// Endpoint is a Portainer endpoint by id and name, for mapping its stacks to an environment.
type Endpoint struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Item is one stack or registry under review. Compose is the stored file, shown read-only;
// the env values that look like credentials are masked in Env.
type Item struct {
	ID                  string    `json:"id"`
	SessionID           string    `json:"sessionId"`
	Kind                string    `json:"kind"`
	SourceRef           string    `json:"sourceRef"`
	Name                string    `json:"name"`
	PortainerEndpoint   string    `json:"portainerEndpoint,omitempty"`
	TargetEnvironmentID string    `json:"targetEnvironmentId"`
	Decision            string    `json:"decision"`
	State               string    `json:"state"`
	Findings            []Finding `json:"findings"`
	Meta                ItemMeta  `json:"meta"`
	Choices             Choices   `json:"choices"`
	// GitOpsAvailable is true when this host can create a GitOps source, so the review offers it.
	GitOpsAvailable bool `json:"gitOpsAvailable"`
	// Providers lists the loaded plugins that can record a Swarm or Kubernetes stack; empty for a
	// compose stack and when no plugin declares the stack type.
	Providers        []ImportProvider `json:"providers"`
	Compose          string           `json:"compose,omitempty"`
	Overrides        []NamedFile      `json:"overrides,omitempty"`
	Env              []EnvRow         `json:"env"`
	VaultAllowed     bool             `json:"vaultAllowed"`
	ResultStack      string           `json:"resultStack,omitempty"`
	ResultSecrets    []string         `json:"resultSecrets"`
	LastError        string           `json:"lastError,omitempty"`
	LastErrorMessage string           `json:"lastErrorMessage,omitempty"`
	LastErrorDetail  string           `json:"lastErrorDetail,omitempty"`
	HasPassword      bool             `json:"hasPassword"`
	CreatedAt        string           `json:"createdAt"`
	UpdatedAt        string           `json:"updatedAt"`
}

// Item states the review table shows as chips.
const (
	StateReady   = "ready"
	StateWarning = "warning"
	StateBlocked = "blocked"
	StateSkipped = "skipped"
	StateApplied = "applied"
	StateFailed  = "failed"
)

// SessionDetail is a session with its items.
type SessionDetail struct {
	Session
	Items []Item `json:"items"`
}

// ItemUpdate is the body of PUT /imports/{id}/items/{itemId}; nil fields are left alone.
type ItemUpdate struct {
	Decision            *string           `json:"decision,omitempty"`
	TargetEnvironmentID *string           `json:"targetEnvironmentId,omitempty"`
	Name                *string           `json:"name,omitempty"`
	Vault               *[]VaultRow       `json:"vault,omitempty"`
	Mounts              map[string]string `json:"mounts,omitempty"`
	GitMode             *string           `json:"gitMode,omitempty"`
	// Provider, Cluster and Namespace are a Swarm or Kubernetes stack's target choices.
	Provider  *string `json:"provider,omitempty"`
	Cluster   *string `json:"cluster,omitempty"`
	Namespace *string `json:"namespace,omitempty"`
	// RegistryPassword supplies the password a registry arrived without; stored encrypted until apply.
	RegistryPassword *string `json:"registryPassword,omitempty"`
	// GitPassword supplies the Git password or token a Git stack arrived without; stored encrypted
	// until apply and used only by the GitOps choice.
	GitPassword *string `json:"gitPassword,omitempty"`
}

// ApplyRequest limits an apply to the named items; empty applies every approved item.
type ApplyRequest struct {
	Items []string `json:"items"`
}

// ApplyItemResult is the outcome of one item; Code is the i18n code of a failure.
type ApplyItemResult struct {
	ItemID  string   `json:"itemId"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	OK      bool     `json:"ok"`
	Code    string   `json:"code,omitempty"`
	Message string   `json:"message,omitempty"`
	Detail  string   `json:"detail,omitempty"`
	Stack   string   `json:"stack,omitempty"`
	Secrets []string `json:"secrets"`
	// GitRepo is the id of the repository a GitOps import created for the stack.
	GitRepo string `json:"gitRepo,omitempty"`
	// Provider is the plugin a Swarm or Kubernetes stack was recorded in, stopped; Stack is then
	// that plugin's reference for it.
	Provider string `json:"provider,omitempty"`
}

// ApplyResult reports every item an apply touched.
type ApplyResult struct {
	Results []ApplyItemResult `json:"results"`
}

// ScanRequest is the JSON body of the Dockge, Arcane and Portainer API scans; the backup scan
// takes the same fields as multipart form values.
type ScanRequest struct {
	Roots      []string `json:"roots,omitempty"`
	Depth      int      `json:"depth,omitempty"`
	HostFolder bool     `json:"hostFolder,omitempty"`
	URL        string   `json:"url,omitempty"`
	Token      string   `json:"token,omitempty"`
	CAPEM      string   `json:"caPem,omitempty"`
}

// Detection is what GET /imports/detect/{kind} reports before a folder scan: the container,
// its version and the stacks folders, for the operator to confirm.
type Detection struct {
	Found       bool     `json:"found"`
	Container   string   `json:"container,omitempty"`
	Image       string   `json:"image,omitempty"`
	Version     string   `json:"version,omitempty"`
	Running     bool     `json:"running"`
	Roots       []string `json:"roots"`
	Depth       int      `json:"depth"`
	Unsupported string   `json:"unsupported,omitempty"`
}
