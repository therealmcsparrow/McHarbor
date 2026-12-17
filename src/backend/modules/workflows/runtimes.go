// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import (
	"context"
	"fmt"
	"log/slog"
	"maps"

	itsmc "github.com/therealmcsparrow/mcharbor/core/contracts/itsm"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// CustomNodeBridge runs user-authored custom nodes; the customnodes module provides it.
type CustomNodeBridge interface {
	ExecuteCustom(ctx context.Context, nodeKey string, config, msg map[string]interface{}, timeout float64) (string, map[string]interface{}, error)
	IsCustomNode(key string) bool
}

// Runtimes are the adapters workflow nodes run through, handed to MountWithTriggerService
// by the composition root. A nil field leaves its nodes refusing, as on a host without
// the providing module.
type Runtimes struct {
	ImageScanner    ImageScanner
	SBOM            SBOMGenerator
	ContainerBackup ContainerBackupRunner
	StackLinker     StackContainerLinker
	// StackDeployer is what the stack-deploy node deploys through, so a workflow's deploy fires
	// the stack's events and hooks like any other.
	StackDeployer    stacksc.WorkflowDeployer
	StorageLocations StorageLocationReader
	StorageObjects   StorageObjectOperator
	Custom           CustomNodeBridge
	PluginNodes      PluginNodeExecutor
	// ITSM is what the ITSM action nodes open, update and resolve tickets through.
	ITSM ITSMEmitter
}

// attach hands every non-nil runtime to the trigger service and the handler's service.
func (ts *TriggerService) attach(rt Runtimes) {
	if rt.ImageScanner != nil {
		ts.SetImageScanner(rt.ImageScanner)
	}
	if rt.SBOM != nil {
		ts.SetSBOMGenerator(rt.SBOM)
	}
	if rt.ContainerBackup != nil {
		ts.SetContainerBackupRuntime(rt.ContainerBackup)
	}
	if rt.StackLinker != nil {
		ts.SetStackContainerLinkerRuntime(rt.StackLinker)
	}
	if rt.StackDeployer != nil {
		ts.SetStackDeployerRuntime(rt.StackDeployer)
	}
	if rt.StorageLocations != nil {
		ts.SetStorageLocationRuntime(rt.StorageLocations)
	}
	if rt.StorageObjects != nil {
		ts.SetStorageObjectRuntime(rt.StorageObjects)
	}
	if rt.Custom != nil {
		ts.SetCustomExecutor(rt.Custom)
	}
	if rt.PluginNodes != nil {
		ts.SetPluginNodeExecutor(rt.PluginNodes)
	}
	if rt.ITSM != nil {
		setITSMEmitter(rt.ITSM)
	}
}

// SubscribeITSMStatus fires the ITSM status trigger on itsm.status_changed, for the
// workflows whose trigger matches the event's channel and state.
func SubscribeITSMStatus(bus *hooks.Bus, ts *TriggerService, logger *slog.Logger) error {
	_, err := hooks.Subscribe(bus, itsmc.StatusChangedEvent, func(ctx context.Context, ev itsmc.StatusChanged) {
		// A run mutates its msg on its own goroutine while other subscribers (plugin hooks) still
		// read the event's map, so each run gets its own copy.
		if _, err := ts.FirePluginTrigger(ctx, NodeITSMStatus, maps.Clone(ev.Payload), func(b PluginTriggerBinding) bool {
			return ITSMStatusMatches(b.Config, ev.ChannelID, ev.State)
		}); err != nil {
			logger.Error("itsm: firing workflow status trigger failed", "error", err)
		}
	})
	if err != nil {
		return fmt.Errorf("subscribing to %s: %w", itsmc.StatusChangedEvent.Name(), err)
	}
	return nil
}
