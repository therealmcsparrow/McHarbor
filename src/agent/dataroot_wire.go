// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

// The bodies of the data_root_request ops. The host carries the same structs in
// src/backend/modules/dataroot/wire.go (family agent-dataroot-wire); core/agent sees only opaque JSON,
// so a field added here never touches a plugin-linked package.

// Op names of DataRootPayload.Op.
const (
	OpConfig   = "config"
	OpValidate = "validate"
	OpMkdir    = "mkdir"
	OpPlan     = "plan"
	OpCopy     = "copy"
	OpVerify   = "verify"
	OpSeal     = "seal"
	OpSwitched = "switched"
	OpDelete   = "delete"
	OpRollback = "rollback"
	OpJournal  = "journal"
	OpCancel   = "cancel"
	OpProbe    = "probe"
	OpBrowse   = "browse"
)

// Journal phases of one move item, in order; rolled_back ends an item from any phase before
// deleting. A phase is written durably before its effect becomes visible, so after a crash the
// host rolls back any item before switched and finishes any item from switched on.
const (
	PhaseCopying    = "copying"
	PhaseCopied     = "copied"
	PhaseVerified   = "verified"
	PhaseSealed     = "sealed"
	PhaseSwitched   = "switched"
	PhaseDeleting   = "deleting"
	PhaseDone       = "done"
	PhaseRolledBack = "rolled_back"
)

// Check is one validation finding: a code from the agent's closed errorCode set and an
// optional detail such as the offending path.
type Check struct {
	Code   string `json:"code"`
	Detail string `json:"detail,omitempty"`
}

// ConfigBody pushes the active root; an empty Root clears it.
type ConfigBody struct {
	Root       string `json:"root"`
	GraceHours int    `json:"graceHours"`
}

// ConfigResult confirms what the agent now applies.
type ConfigResult struct {
	Active   bool   `json:"active"`
	Resolved string `json:"resolved"`
}

// ValidateBody asks the agent to check a candidate root.
type ValidateBody struct {
	Path string `json:"path"`
}

// ValidateResult is the outcome of every check on the resolved path.
type ValidateResult struct {
	Resolved    string  `json:"resolved"`
	OK          bool    `json:"ok"`
	Errors      []Check `json:"errors"`
	Warnings    []Check `json:"warnings"`
	FsType      string  `json:"fsType"`
	FreeBytes   int64   `json:"freeBytes"`
	InstallKind string  `json:"installKind"`
}

// MkdirBody creates one folder, Rel, directly beneath Root.
type MkdirBody struct {
	Root string `json:"root"`
	Rel  string `json:"rel"`
}

// MkdirResult names the folder that now exists.
type MkdirResult struct {
	Path string `json:"path"`
}

// BrowseBody asks for the sub-folders of Path on the host; the op reads names only and writes nothing.
type BrowseBody struct {
	Path string `json:"path"`
}

// BrowseEntry is one sub-folder; Link marks a symbolic link that leads to a folder.
type BrowseEntry struct {
	Name string `json:"name"`
	Link bool   `json:"link,omitempty"`
}

// BrowseResult lists Path's sub-folders by name. Path is the resolved folder, Parent is empty at
// "/", and Truncated is set when the folder held more names than the agent reads. ContainerView
// marks an agent running in a container: it sees its own filesystem plus what is mounted into it.
type BrowseResult struct {
	Path          string        `json:"path"`
	Parent        string        `json:"parent"`
	Entries       []BrowseEntry `json:"entries"`
	Truncated     bool          `json:"truncated"`
	ContainerView bool          `json:"containerView"`
}

// PlanItem names one workload folder, a single path component beneath the source root, to be measured.
type PlanItem struct {
	ID  string `json:"id"`
	Rel string `json:"rel"`
}

// PlanBody asks what moving Items from From to To would take.
type PlanBody struct {
	From  string     `json:"from"`
	To    string     `json:"to"`
	Items []PlanItem `json:"items"`
}

// PlanItemResult is the measurement of one item.
type PlanItemResult struct {
	ID           string   `json:"id"`
	Bytes        int64    `json:"bytes"`
	AllocBytes   int64    `json:"allocBytes"`
	Entries      int64    `json:"entries"`
	Skipped      []string `json:"skipped"`
	TargetExists bool     `json:"targetExists"`
	// ErrorCode is set when this item alone could not be measured (a symlinked or missing folder).
	ErrorCode string `json:"errorCode,omitempty"`
}

// PlanResult carries the per-item measurements and the target's capacity and speed.
type PlanResult struct {
	Items         []PlanItemResult `json:"items"`
	FreeBytes     int64            `json:"freeBytes"`
	SameFS        bool             `json:"sameFS"`
	FsType        string           `json:"fsType"`
	ThroughputBps int64            `json:"throughputBps"`
}

// ProbeBody asks a local helper, after a read-only validation passed, to write the probe into the
// resolved root bound read-write at Path; Throughput adds the plan's timed probe. One-shot only.
type ProbeBody struct {
	Path       string `json:"path"`
	Throughput bool   `json:"throughput"`
}

// ProbeResult carries what the write probe found (not_writable and the like) and the measured
// throughput, zero when it was not asked for or could not run.
type ProbeResult struct {
	Errors        []Check `json:"errors"`
	ThroughputBps int64   `json:"throughputBps"`
}

// MoveRef addresses one item of one move; every move op after plan takes it.
type MoveRef struct {
	MoveID string `json:"moveId"`
	ItemID string `json:"itemId"`
}

// CopyBody copies From/Rel to To/Rel for one item. From and To are the old and new roots, as in
// PlanBody; Rel is one path component, so the item can never sit outside either root.
type CopyBody struct {
	MoveRef
	From string `json:"from"`
	To   string `json:"to"`
	Rel  string `json:"rel"`
}

// Progress is the body of a data_root_progress frame.
type Progress struct {
	Bytes   int64 `json:"bytes"`
	Entries int64 `json:"entries"`
}

// CopyResult summarises a finished copy; Skipped lists devices, FIFOs and sockets left behind.
// Stripped lists the files whose file capability or setuid/setgid bit the copy dropped, and
// Warnings what the agent could not check from where it runs (trusted.* xattrs in the helper).
type CopyResult struct {
	Entries  int64    `json:"entries"`
	Bytes    int64    `json:"bytes"`
	Skipped  []string `json:"skipped"`
	Stripped []string `json:"stripped"`
	Warnings []Check  `json:"warnings"`
}

// VerifyResult reports the manifest digest and every difference found.
type VerifyResult struct {
	ManifestSha256 string   `json:"manifestSha256"`
	Entries        int64    `json:"entries"`
	Mismatches     []string `json:"mismatches"`
}

// DeleteBody removes an old copy once it still matches its manifest; NewRoot lets the agent
// refuse a delete that would reach into the live root.
type DeleteBody struct {
	MoveRef
	NewRoot string `json:"newRoot"`
}

// DeleteResult counts what the delete removed.
type DeleteResult struct {
	Removed int64 `json:"removed"`
}

// JournalItem is one move item as the agent's journal remembers it; From and To are the roots
// and Rel the item folder, exactly as the copy that opened it named them. Created is set once
// the copy itself created To/Rel, and only then may a rollback remove it.
type JournalItem struct {
	MoveRef
	Phase          string `json:"phase"`
	From           string `json:"from"`
	To             string `json:"to"`
	Rel            string `json:"rel"`
	ManifestSha256 string `json:"manifestSha256"`
	Created        bool   `json:"created"`
}

// JournalResult lists every item the agent's journal still holds.
type JournalResult struct {
	Items []JournalItem `json:"items"`
}

// Hello is the handshake body carried in AuthPayload.DataRootHello: the root the agent
// applies now, the NAS suggestion it detected, and where it runs.
type Hello struct {
	Active      string `json:"active"`
	Suggested   string `json:"suggested"`
	Platform    string `json:"platform"`
	InstallKind string `json:"installKind"`
}
