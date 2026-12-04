// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package events

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrEventsFailed i18n.MsgCode = "err.events.failed"
)

// eventsMessages holds the six translations of every code above.
var eventsMessages = i18n.Messages{
	i18n.EN: {
		ErrEventsFailed: "Failed to fetch events",
	},
	i18n.NL: {
		ErrEventsFailed: "Kan gebeurtenissen niet ophalen",
	},
	i18n.DE: {
		ErrEventsFailed: "Ereignisse konnten nicht abgerufen werden",
	},
	i18n.ES: {
		ErrEventsFailed: "No se pudieron recuperar los eventos",
	},
	i18n.FR: {
		ErrEventsFailed: "Échec de la récupération des événements",
	},
	i18n.PT: {
		ErrEventsFailed: "Falha ao buscar eventos",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("events", eventsMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
