// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scim

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrSCIMFilterInvalid     i18n.MsgCode = "err.scim.filter_invalid"
	ErrSCIMTokenInvalid      i18n.MsgCode = "err.scim.token_invalid"
	MsgSCIMEndpointRemoved   i18n.MsgCode = "msg.scim.endpoint_removed"
	ErrSCIMEndpointNotFound  i18n.MsgCode = "err.scim.endpoint_not_found"
	ErrSCIMEndpointNameTaken i18n.MsgCode = "err.scim.endpoint_name_taken"
	MsgSCIMSynced            i18n.MsgCode = "msg.scim.synced"
)

// scimMessages holds the six translations of every code above.
var scimMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: i18n message text, not a credential
		ErrSCIMFilterInvalid:     "Invalid SCIM filter",
		ErrSCIMTokenInvalid:      "Invalid SCIM token",
		MsgSCIMEndpointRemoved:   "SCIM endpoint removed",
		ErrSCIMEndpointNotFound:  "SCIM endpoint not found",
		ErrSCIMEndpointNameTaken: "That SCIM endpoint name is already taken",
		MsgSCIMSynced:            "SCIM synchronization complete",
	},
	i18n.NL: { //nolint:gosec // G101: i18n message text, not a credential
		ErrSCIMFilterInvalid:     "Ongeldig SCIM-filter",
		ErrSCIMTokenInvalid:      "Ongeldig SCIM-token",
		MsgSCIMEndpointRemoved:   "SCIM-eindpunt verwijderd",
		ErrSCIMEndpointNotFound:  "SCIM-eindpunt niet gevonden",
		ErrSCIMEndpointNameTaken: "Die naam voor het SCIM-eindpunt is al in gebruik",
		MsgSCIMSynced:            "SCIM-synchronisatie voltooid",
	},
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
		ErrSCIMFilterInvalid:     "Ungültiger SCIM-Filter",
		ErrSCIMTokenInvalid:      "Ungültiges SCIM-Token",
		MsgSCIMEndpointRemoved:   "SCIM-Endpunkt entfernt",
		ErrSCIMEndpointNotFound:  "SCIM-Endpunkt nicht gefunden",
		ErrSCIMEndpointNameTaken: "Dieser Name für den SCIM-Endpunkt ist bereits vergeben",
		MsgSCIMSynced:            "SCIM-Synchronisierung abgeschlossen",
	},
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
		ErrSCIMFilterInvalid:     "Filtro SCIM no válido",
		ErrSCIMTokenInvalid:      "Token SCIM no válido",
		MsgSCIMEndpointRemoved:   "Punto de conexión SCIM eliminado",
		ErrSCIMEndpointNotFound:  "Punto de conexión SCIM no encontrado",
		ErrSCIMEndpointNameTaken: "Ese nombre de punto de conexión SCIM ya está en uso",
		MsgSCIMSynced:            "Sincronización SCIM completada",
	},
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
		ErrSCIMFilterInvalid:     "Filtre SCIM invalide",
		ErrSCIMTokenInvalid:      "Jeton SCIM invalide",
		MsgSCIMEndpointRemoved:   "Point de terminaison SCIM supprimé",
		ErrSCIMEndpointNotFound:  "Point de terminaison SCIM introuvable",
		ErrSCIMEndpointNameTaken: "Ce nom de point de terminaison SCIM est déjà utilisé",
		MsgSCIMSynced:            "Synchronisation SCIM terminée",
	},
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
		ErrSCIMFilterInvalid:     "Filtro SCIM inválido",
		ErrSCIMTokenInvalid:      "Token SCIM inválido",
		MsgSCIMEndpointRemoved:   "Ponto final SCIM removido",
		ErrSCIMEndpointNotFound:  "Ponto final SCIM não encontrado",
		ErrSCIMEndpointNameTaken: "Esse nome de ponto final SCIM já está em utilização",
		MsgSCIMSynced:            "Sincronização SCIM concluída",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("scim", scimMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
