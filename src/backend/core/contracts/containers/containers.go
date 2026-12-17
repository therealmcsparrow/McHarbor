// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package containers is the contract for container and image lifecycle events the activity
// collector reads off each environment's Docker event stream, so a module reacts to them
// without opening a second stream or importing the collector.
//
// Layer: platform.
package containers

import (
	"time"

	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// StateChanged is a container event that can give a container a new id under an existing
// name: Action is "create", "rename" or "start". EnvironmentID is never empty.
type StateChanged struct {
	EnvironmentID string
	ContainerID   string
	Name          string
	Action        string
}

// ImagePulled is an image pull on an environment; Ref is the image reference.
type ImagePulled struct {
	EnvironmentID string
	Ref           string
	Action        string
}

// StateChangedEvent is the container.state_changed domain event; the activity collector publishes it.
var StateChangedEvent = hooks.NewEvent[StateChanged]("container.state_changed")

// StatusChanged is a container event that can change whether the container serves: Action
// is start, restart, unpause, die, stop, kill, pause, destroy or a health_status change.
type StatusChanged struct {
	EnvironmentID string
	ContainerID   string
	Name          string
	Project       string
	Action        string
	At            time.Time
}

// StatusChangedEvent is the container.status_changed domain event; the activity collector
// publishes it so availability history follows a container without a second event stream.
var StatusChangedEvent = hooks.NewEvent[StatusChanged]("container.status_changed")

// ImagePulledEvent is the image.pulled domain event; the activity collector publishes it.
var ImagePulledEvent = hooks.NewEvent[ImagePulled]("image.pulled")
