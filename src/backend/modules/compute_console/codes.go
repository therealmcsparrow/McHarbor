// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package compute_console

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	// Compute: the core half of KVM virtual machines and LXC system
	// containers. Only the codes core itself returns live here — the console
	// gateway's and the version gate's. Everything the compute plugins
	// surface (per-guest, per-pool, per-image errors) belongs to their own
	// i18n namespaces, because the plugins own those features.
	ErrComputeAgentRequired  i18n.MsgCode = "err.compute.agent_required"
	ErrComputeAgentOffline   i18n.MsgCode = "err.compute.agent_offline"
	ErrComputeAgentTooOld    i18n.MsgCode = "err.compute.agent_too_old"
	ErrConsoleTicketInvalid  i18n.MsgCode = "err.compute.console_ticket_invalid"
	ErrConsoleTooManyViewers i18n.MsgCode = "err.compute.console_too_many_viewers"
	ErrConsoleKindInvalid    i18n.MsgCode = "err.compute.console_kind_invalid"
)

// compute_consoleMessages holds the six translations of every code above.
var compute_consoleMessages = i18n.Messages{
	i18n.EN: {
		ErrComputeAgentRequired:  "Virtual machines and system containers run on an agent host. This environment is not connected through an agent, so it cannot host guests.",
		ErrComputeAgentOffline:   "The agent for this environment is offline. Compute operations are never queued for later — reconnect the agent and try again.",
		ErrComputeAgentTooOld:    "This agent is too old to run virtual machines or system containers. Update it and try again.",
		ErrConsoleTicketInvalid:  "This console link is no longer valid. Open the console again.",
		ErrConsoleTooManyViewers: "This guest already has the maximum number of console viewers.",
		ErrConsoleKindInvalid:    "That is not a valid console type for this kind of guest.",
	},
	i18n.NL: {
		ErrComputeAgentRequired:  "Virtual machines and system containers run on an agent host. This environment is not connected through an agent, so it cannot host guests.",
		ErrComputeAgentOffline:   "The agent for this environment is offline. Compute operations are never queued for later — reconnect the agent and try again.",
		ErrComputeAgentTooOld:    "This agent is too old to run virtual machines or system containers. Update it and try again.",
		ErrConsoleTicketInvalid:  "This console link is no longer valid. Open the console again.",
		ErrConsoleTooManyViewers: "This guest already has the maximum number of console viewers.",
		ErrConsoleKindInvalid:    "That is not a valid console type for this kind of guest.",
	},
	i18n.DE: {
		ErrComputeAgentRequired:  "Virtual machines and system containers run on an agent host. This environment is not connected through an agent, so it cannot host guests.",
		ErrComputeAgentOffline:   "The agent for this environment is offline. Compute operations are never queued for later — reconnect the agent and try again.",
		ErrComputeAgentTooOld:    "This agent is too old to run virtual machines or system containers. Update it and try again.",
		ErrConsoleTicketInvalid:  "This console link is no longer valid. Open the console again.",
		ErrConsoleTooManyViewers: "This guest already has the maximum number of console viewers.",
		ErrConsoleKindInvalid:    "That is not a valid console type for this kind of guest.",
	},
	i18n.ES: {
		ErrComputeAgentRequired:  "Virtual machines and system containers run on an agent host. This environment is not connected through an agent, so it cannot host guests.",
		ErrComputeAgentOffline:   "The agent for this environment is offline. Compute operations are never queued for later — reconnect the agent and try again.",
		ErrComputeAgentTooOld:    "This agent is too old to run virtual machines or system containers. Update it and try again.",
		ErrConsoleTicketInvalid:  "This console link is no longer valid. Open the console again.",
		ErrConsoleTooManyViewers: "This guest already has the maximum number of console viewers.",
		ErrConsoleKindInvalid:    "That is not a valid console type for this kind of guest.",
	},
	i18n.FR: {
		ErrComputeAgentRequired:  "Virtual machines and system containers run on an agent host. This environment is not connected through an agent, so it cannot host guests.",
		ErrComputeAgentOffline:   "The agent for this environment is offline. Compute operations are never queued for later — reconnect the agent and try again.",
		ErrComputeAgentTooOld:    "This agent is too old to run virtual machines or system containers. Update it and try again.",
		ErrConsoleTicketInvalid:  "This console link is no longer valid. Open the console again.",
		ErrConsoleTooManyViewers: "This guest already has the maximum number of console viewers.",
		ErrConsoleKindInvalid:    "That is not a valid console type for this kind of guest.",
	},
	i18n.PT: {
		ErrComputeAgentRequired:  "Virtual machines and system containers run on an agent host. This environment is not connected through an agent, so it cannot host guests.",
		ErrComputeAgentOffline:   "The agent for this environment is offline. Compute operations are never queued for later — reconnect the agent and try again.",
		ErrComputeAgentTooOld:    "This agent is too old to run virtual machines or system containers. Update it and try again.",
		ErrConsoleTicketInvalid:  "This console link is no longer valid. Open the console again.",
		ErrConsoleTooManyViewers: "This guest already has the maximum number of console viewers.",
		ErrConsoleKindInvalid:    "That is not a valid console type for this kind of guest.",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("compute_console", compute_consoleMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
