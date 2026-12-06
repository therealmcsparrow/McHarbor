// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// Reasons a workload is listed but not movable. Participants and the move plan share them, and
// the move sheet labels exactly this set, so a new reason is added here and nowhere else.
const (
	ReasonComposeProject      = "compose_project"
	ReasonNamedVolume         = "named_volume"
	ReasonBindsRoot           = "binds_root"
	ReasonMultipleFolders     = "multiple_folders"
	ReasonSharedFolder        = "shared_folder"
	ReasonReservedFolder      = "reserved_folder"
	ReasonInvalidFolder       = "invalid_folder"
	ReasonNoFolder            = "no_folder"
	ReasonTargetExists        = "target_exists"
	ReasonComposeUnparsed     = "compose_unparsed"
	ReasonComposeInclude      = "compose_include"
	ReasonComposeInterpolated = "compose_interpolated"
	ReasonMcHarborContainer   = "mcharbor_container"
	ReasonAgentContainer      = "agent_container"
	ReasonAutoRemove          = "auto_remove"
	ReasonBindOptions         = "bind_options"
	ReasonMountUnsupported    = "mount_unsupported"
)

// NotMovableReasons lists every reason above once, for tests and for a client that must label all of them.
var NotMovableReasons = []string{
	ReasonComposeProject, ReasonNamedVolume, ReasonBindsRoot, ReasonMultipleFolders, ReasonSharedFolder,
	ReasonReservedFolder, ReasonInvalidFolder, ReasonNoFolder, ReasonTargetExists, ReasonComposeUnparsed,
	ReasonComposeInclude, ReasonComposeInterpolated, ReasonMcHarborContainer, ReasonAgentContainer,
	ReasonAutoRemove, ReasonBindOptions, ReasonMountUnsupported,
}

// Workload is one thing a move can relocate; Movable is false, with Reason one of the reason
// keys above (or an agent errorCode), when the participant sees it but cannot safely repoint it.
type Workload struct {
	Kind    string
	Ref     string
	Name    string
	Paths   []string
	Movable bool
	Reason  string
}

// Participant is one kind of workload a move can stop, repoint and restart. The copy, verify
// and delete are the engine's; a participant never touches files.
type Participant interface {
	// Kind names the workload kind ("stack", "container"), stamped on every listed Workload.
	Kind() string
	// List returns the workloads on envID with a bind under root, unmovable ones included.
	List(ctx context.Context, envID, root string) ([]Workload, error)
	// Stop stops w so its data is quiescent before the copy.
	Stop(ctx context.Context, envID string, w Workload) error
	// Repoint rewrites every source of w under oldPrefix to newPrefix and redeploys it stopped
	// or running as the participant's runtime requires; it is also how a rollback points back.
	Repoint(ctx context.Context, envID string, w Workload, oldPrefix, newPrefix string) error
	// Start starts w again after the switch or a rollback.
	Start(ctx context.Context, envID string, w Workload) error
	// Healthy samples w once for the health window; false with no error means "not yet".
	Healthy(ctx context.Context, envID string, w Workload) (bool, error)
}

// StacksParticipantKey names the stacks module's participant; the engine takes it Optional.
var StacksParticipantKey = module.NewKey[Participant]("dataroot.participant.stacks")

// ContainersParticipantKey names the containers module's participant; the engine takes it Optional.
var ContainersParticipantKey = module.NewKey[Participant]("dataroot.participant.containers")

// ListWorkloads asks each participant for its workloads in order, skipping a nil (absent) one,
// so an engine with no participants linked plans an empty move instead of panicking.
func ListWorkloads(ctx context.Context, ps []Participant, envID, root string) ([]Workload, error) {
	var out []Workload
	for _, p := range ps {
		if p == nil {
			continue
		}
		ws, err := p.List(ctx, envID, root)
		if err != nil {
			return nil, fmt.Errorf("listing %s workloads: %w", p.Kind(), err)
		}
		for _, w := range ws {
			if w.Kind == "" {
				w.Kind = p.Kind()
			}
			out = append(out, w)
		}
	}
	return out, nil
}
