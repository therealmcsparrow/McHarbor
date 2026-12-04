// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-swarm/backend/internal/i18n"
	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-swarm/backend/internal/response"
	"github.com/therealmcsparrow/mcharbor/core/auth"

	"github.com/moby/moby/api/types/swarm"
)

// The host's maintenance mode drains this plugin's services through the two routes its
// maintenance-drain capability names. The environment is one Swarm node, so draining it sets
// that node to drain and lets the Swarm scheduler move its tasks.

// drainMarkerLabel is the node label McHarbor sets when it drains a node, so the restore at the
// end of maintenance undoes only its own drain and never an operator's manual one.
const drainMarkerLabel = "io.mcharbor.maintenance-drain"

// claimDrain marks spec as drained by McHarbor and reports whether it did. A node already in
// drain was put there by someone else, so it is left unmarked and the restore will not touch it.
func claimDrain(spec *swarm.NodeSpec) bool {
	if spec.Availability == swarm.NodeAvailabilityDrain {
		return false
	}
	spec.Availability = swarm.NodeAvailabilityDrain
	if spec.Labels == nil {
		spec.Labels = map[string]string{}
	}
	spec.Labels[drainMarkerLabel] = "true"
	return true
}

// releaseDrain removes McHarbor's marker from spec and, only when the node is still draining,
// sets it back to active. It reports whether availability changed.
func releaseDrain(spec *swarm.NodeSpec) bool {
	if _, ok := spec.Labels[drainMarkerLabel]; !ok {
		return false
	}
	delete(spec.Labels, drainMarkerLabel)
	if spec.Availability != swarm.NodeAvailabilityDrain {
		return false
	}
	spec.Availability = swarm.NodeAvailabilityActive
	return true
}

// schedulerTarget names where a moved service goes: Swarm picks the node, not McHarbor.
const schedulerTarget = "the Swarm scheduler"

// maintenanceDrainItem is one service with tasks on the environment's node.
type maintenanceDrainItem struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Movable bool   `json:"movable"`
	Target  string `json:"target,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// maintenanceDrainPlan is the answer of the plan route.
type maintenanceDrainPlan struct {
	Items []maintenanceDrainItem `json:"items"`
}

// maintenanceMoved and maintenanceFailed are the two lists of a drain's answer.
type maintenanceMoved struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Target string `json:"target"`
}

type maintenanceFailed struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// maintenanceDrainResult is the answer of the drain route.
type maintenanceDrainResult struct {
	Moved  []maintenanceMoved  `json:"moved"`
	Failed []maintenanceFailed `json:"failed"`
}

// classifyDrainItem decides whether the scheduler can move a service's tasks off the node.
// otherActive counts the other nodes that are ready and accept new tasks.
func classifyDrainItem(name, mode string, otherActive int) maintenanceDrainItem {
	item := maintenanceDrainItem{Name: name}
	switch {
	case strings.HasPrefix(mode, "global"):
		item.Reason = "A global service runs one task on every node, so its task here stops instead of moving."
	case otherActive == 0:
		item.Reason = "No other ready, active node can take this service's tasks."
	default:
		item.Movable = true
		item.Target = schedulerTarget
	}
	return item
}

// MaintenanceDrainPlan lists the services with running tasks on envID's node and whether each
// can move. An environment that is not part of a Swarm has nothing to drain.
func (s *Service) MaintenanceDrainPlan(ctx context.Context, envID string) (string, []maintenanceDrainItem, error) {
	capability, err := s.Capability(ctx, envID)
	if err != nil {
		return "", nil, err
	}
	if !capability.Capable {
		return "", []maintenanceDrainItem{}, nil
	}
	selfID := capability.NodeID
	tasks, err := s.ListTasks(ctx, envID, TaskFilter{NodeID: selfID, DesiredState: "running"})
	if err != nil {
		return "", nil, err
	}
	nodes, err := s.ListNodes(ctx, envID)
	if err != nil {
		return "", nil, err
	}
	otherActive := 0
	for _, n := range nodes {
		if n.ID != selfID && n.State == "ready" && n.Availability == "active" {
			otherActive++
		}
	}
	services, err := s.ListServices(ctx, envID)
	if err != nil {
		return "", nil, err
	}
	modes := make(map[string]string, len(services))
	for _, svc := range services {
		modes[svc.ID] = svc.Mode
	}
	seen := map[string]bool{}
	items := []maintenanceDrainItem{}
	for _, t := range tasks {
		if seen[t.ServiceID] {
			continue
		}
		seen[t.ServiceID] = true
		item := classifyDrainItem(t.ServiceName, modes[t.ServiceID], otherActive)
		item.ID = t.ServiceID
		items = append(items, item)
	}
	return selfID, items, nil
}

// drainRefusal is the operator-facing reason a node could not be set to drain. A raw Docker
// error is logged by the caller and never returned, since it can carry daemon detail.
func drainRefusal(err error) string {
	switch {
	case errors.Is(err, ErrLastManager):
		return "This is the last reachable manager; draining it would leave the cluster without a control plane."
	case errors.Is(err, ErrNotManager):
		return "This node is a worker; the drain must be run against a manager."
	case errors.Is(err, ErrVersionConflict):
		return "The node changed while it was being drained; run the drain again."
	}
	return "The node could not be set to drain; see the McHarbor log for the cause."
}

// MaintenanceDrain sets envID's node to drain so the scheduler moves its tasks, then reports
// each service as moved or, when it cannot move, why not.
func (s *Service) MaintenanceDrain(ctx context.Context, envID string) (maintenanceDrainResult, error) {
	result := maintenanceDrainResult{Moved: []maintenanceMoved{}, Failed: []maintenanceFailed{}}
	selfID, items, err := s.MaintenanceDrainPlan(ctx, envID)
	if err != nil {
		return result, err
	}
	if selfID == "" {
		return result, nil
	}
	if err := s.drainNode(ctx, envID, selfID); err != nil {
		s.logger.Error("swarm maintenance drain failed", "env", envID, "node", selfID, "error", err)
		reason := drainRefusal(err)
		for _, it := range items {
			result.Failed = append(result.Failed, maintenanceFailed{ID: it.ID, Name: it.Name, Reason: reason})
		}
		if len(items) == 0 {
			result.Failed = append(result.Failed, maintenanceFailed{ID: selfID, Name: "node", Reason: reason})
		}
		return result, nil
	}
	for _, it := range items {
		if it.Movable {
			result.Moved = append(result.Moved, maintenanceMoved{ID: it.ID, Name: it.Name, Target: it.Target})
			continue
		}
		result.Failed = append(result.Failed, maintenanceFailed{ID: it.ID, Name: it.Name, Reason: it.Reason})
	}
	return result, nil
}

// drainNode sets a node to drain and marks it as McHarbor's drain, refusing to drain the last
// reachable manager the way an ordinary availability change does.
func (s *Service) drainNode(ctx context.Context, envID, id string) error {
	return s.updateNode(ctx, envID, id, func(spec *swarm.NodeSpec, node swarm.Node) error {
		if spec.Availability != swarm.NodeAvailabilityDrain && node.Spec.Role == swarm.NodeRoleManager {
			if err := s.guardLastManager(ctx, envID, node.ID); err != nil {
				return err
			}
		}
		claimDrain(spec)
		return nil
	})
}

// MaintenanceRestore sets envID's node back to active when McHarbor's own maintenance drain
// left it in drain, and reports that as one moved item. A node an operator drained by hand,
// or one already active, is left alone and nothing is reported.
func (s *Service) MaintenanceRestore(ctx context.Context, envID string) (maintenanceDrainResult, error) {
	result := maintenanceDrainResult{Moved: []maintenanceMoved{}, Failed: []maintenanceFailed{}}
	capability, err := s.Capability(ctx, envID)
	if err != nil {
		return result, err
	}
	if !capability.Capable || capability.NodeID == "" {
		return result, nil
	}
	id := capability.NodeID
	restored := false
	err = s.updateNode(ctx, envID, id, func(spec *swarm.NodeSpec, _ swarm.Node) error {
		restored = releaseDrain(spec)
		return nil
	})
	if err != nil {
		s.logger.Error("swarm maintenance restore failed", "env", envID, "node", id, "error", err)
		result.Failed = append(result.Failed, maintenanceFailed{ID: id, Name: "node", Reason: "The node could not be set back to active; see the McHarbor log for the cause."})
		return result, nil
	}
	if restored {
		result.Moved = append(result.Moved, maintenanceMoved{ID: id, Name: "node", Target: "active"})
	}
	return result, nil
}

// HandleMaintenanceRestore undoes the maintenance drain of the environment's node.
// POST /swarm/maintenance-drain/restore?env=envId
func (h *Handler) HandleMaintenanceRestore(w http.ResponseWriter, r *http.Request) {
	if user := auth.RequireAuth(r); user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID := response.ParseEnvID(r)
	result, err := h.svc.MaintenanceRestore(r.Context(), envID)
	if err != nil {
		h.logger.Error("swarm maintenance restore failed", "env", envID, "error", err)
		h.respondSwarmErr(w, r, err, i18n.ErrSwarmNodeUpdateFailed)
		return
	}
	if len(result.Moved) > 0 {
		h.audit(r, auditEntry{
			Action:        "restored",
			EntityType:    "swarm_node",
			EnvironmentID: envID,
			Details:       "maintenance restore",
		})
	}
	response.OK(w, result)
}

// HandleMaintenanceDrainPlan previews what a maintenance drain would move.
// GET /swarm/maintenance-drain?env=envId
func (h *Handler) HandleMaintenanceDrainPlan(w http.ResponseWriter, r *http.Request) {
	if user := auth.RequireAuth(r); user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID := response.ParseEnvID(r)
	_, items, err := h.svc.MaintenanceDrainPlan(r.Context(), envID)
	if err != nil {
		h.logRead(err, "swarm maintenance drain plan failed", "env", envID, "error", err)
		h.respondSwarmErr(w, r, err, i18n.ErrSwarmNodeListFailed)
		return
	}
	response.OK(w, maintenanceDrainPlan{Items: items})
}

// HandleMaintenanceDrain drains the environment's node.
// POST /swarm/maintenance-drain?env=envId
func (h *Handler) HandleMaintenanceDrain(w http.ResponseWriter, r *http.Request) {
	if user := auth.RequireAuth(r); user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID := response.ParseEnvID(r)
	result, err := h.svc.MaintenanceDrain(r.Context(), envID)
	if err != nil {
		h.logger.Error("swarm maintenance drain failed", "env", envID, "error", err)
		h.respondSwarmErr(w, r, err, i18n.ErrSwarmNodeUpdateFailed)
		return
	}
	h.audit(r, auditEntry{
		Action:        "drained",
		EntityType:    "swarm_node",
		EnvironmentID: envID,
		Details:       "maintenance drain",
	})
	response.OK(w, result)
}
