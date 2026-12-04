// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package itsm is the contract for what the ITSM lifecycle tells the rest of the host: a
// remote ticket status it applied, which workflows trigger on without importing ITSM.
//
// Layer: platform.
package itsm

import "github.com/therealmcsparrow/mcharbor/core/hooks"

// StatusChanged is one remote ticket status the ITSM service applied. Payload is the
// workflow trigger message (channelId, channelType, externalId, number, url, dedupKey,
// state, assignee, note).
type StatusChanged struct {
	ChannelID string
	State     string
	Payload   map[string]any
}

// StatusChangedEvent is the itsm.status_changed domain event; the ITSM service publishes it.
var StatusChangedEvent = hooks.NewEvent[StatusChanged]("itsm.status_changed")
