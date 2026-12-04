// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package communications

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrCommChannelNotFound     i18n.MsgCode = "err.comm_channel.not_found"
	ErrCommChannelListFailed   i18n.MsgCode = "err.comm_channel.list_failed"
	ErrCommChannelCreateFailed i18n.MsgCode = "err.comm_channel.create_failed"
	ErrCommChannelUpdateFailed i18n.MsgCode = "err.comm_channel.update_failed"
	ErrCommChannelRemoveFailed i18n.MsgCode = "err.comm_channel.remove_failed"
	ErrCommChannelNameRequired i18n.MsgCode = "err.comm_channel.name_required"
	ErrCommChannelTypeInvalid  i18n.MsgCode = "err.comm_channel.type_invalid"
	ErrCommChannelTestFailed   i18n.MsgCode = "err.comm_channel.test_failed"
	MsgCommChannelDefaultSet   i18n.MsgCode = "msg.comm_channel.default_set"
)

// communicationsMessages holds the six translations of every code above.
var communicationsMessages = i18n.Messages{
	i18n.EN: {
		ErrCommChannelNotFound:     "Communication channel not found",
		ErrCommChannelListFailed:   "Failed to list communication channels",
		ErrCommChannelCreateFailed: "Failed to create communication channel",
		ErrCommChannelUpdateFailed: "Failed to update communication channel",
		ErrCommChannelRemoveFailed: "Failed to remove communication channel",
		ErrCommChannelNameRequired: "Channel name is required",
		ErrCommChannelTypeInvalid:  "Invalid channel type",
		ErrCommChannelTestFailed:   "Failed to send test notification",
		MsgCommChannelDefaultSet:   "Default communication channel updated",
	},
	i18n.NL: {
		ErrCommChannelNotFound:     "Communicatiekanaal niet gevonden",
		ErrCommChannelListFailed:   "Kan communicatiekanalen niet ophalen",
		ErrCommChannelCreateFailed: "Kan communicatiekanaal niet aanmaken",
		ErrCommChannelUpdateFailed: "Kan communicatiekanaal niet bijwerken",
		ErrCommChannelRemoveFailed: "Kan communicatiekanaal niet verwijderen",
		ErrCommChannelNameRequired: "Kanaalnaam is vereist",
		ErrCommChannelTypeInvalid:  "Ongeldig kanaaltype",
		ErrCommChannelTestFailed:   "Kan testmelding niet verzenden",
		MsgCommChannelDefaultSet:   "Standaard communicatiekanaal bijgewerkt",
	},
	i18n.DE: {
		ErrCommChannelNotFound:     "Kommunikationskanal nicht gefunden",
		ErrCommChannelListFailed:   "Kommunikationskanäle konnten nicht aufgelistet werden",
		ErrCommChannelCreateFailed: "Kommunikationskanal konnte nicht erstellt werden",
		ErrCommChannelUpdateFailed: "Kommunikationskanal konnte nicht aktualisiert werden",
		ErrCommChannelRemoveFailed: "Kommunikationskanal konnte nicht entfernt werden",
		ErrCommChannelNameRequired: "Kanalname ist erforderlich",
		ErrCommChannelTypeInvalid:  "Ungültiger Kanaltyp",
		ErrCommChannelTestFailed:   "Testbenachrichtigung konnte nicht gesendet werden",
		MsgCommChannelDefaultSet:   "Standard-Kommunikationskanal aktualisiert",
	},
	i18n.ES: {
		ErrCommChannelNotFound:     "Canal de comunicación no encontrado",
		ErrCommChannelListFailed:   "No se pudieron enumerar los canales de comunicación",
		ErrCommChannelCreateFailed: "No se pudo crear el canal de comunicación.",
		ErrCommChannelUpdateFailed: "No se pudo actualizar el canal de comunicación",
		ErrCommChannelRemoveFailed: "No se pudo eliminar el canal de comunicación",
		ErrCommChannelNameRequired: "El nombre del canal es obligatorio.",
		ErrCommChannelTypeInvalid:  "Tipo de canal no válido",
		ErrCommChannelTestFailed:   "No se pudo enviar la notificación de prueba",
		MsgCommChannelDefaultSet:   "Canal de comunicación predeterminado actualizado",
	},
	i18n.FR: {
		ErrCommChannelNotFound:     "Canal de communication introuvable",
		ErrCommChannelListFailed:   "Échec de la liste des canaux de communication",
		ErrCommChannelCreateFailed: "Échec de la création du canal de communication",
		ErrCommChannelUpdateFailed: "Échec de la mise à jour du canal de communication",
		ErrCommChannelRemoveFailed: "Échec de la suppression du canal de communication",
		ErrCommChannelNameRequired: "Le nom de la chaîne est obligatoire",
		ErrCommChannelTypeInvalid:  "Type de canal invalide",
		ErrCommChannelTestFailed:   "Échec de l'envoi de la notification de test",
		MsgCommChannelDefaultSet:   "Canal de communication par défaut mis à jour",
	},
	i18n.PT: {
		ErrCommChannelNotFound:     "Canal de comunicação não encontrado",
		ErrCommChannelListFailed:   "Falha ao listar canais de comunicação",
		ErrCommChannelCreateFailed: "Falha ao criar canal de comunicação",
		ErrCommChannelUpdateFailed: "Falha ao atualizar o canal de comunicação",
		ErrCommChannelRemoveFailed: "Falha ao remover canal de comunicação",
		ErrCommChannelNameRequired: "O nome do canal é obrigatório",
		ErrCommChannelTypeInvalid:  "Tipo de canal inválido",
		ErrCommChannelTestFailed:   "Falha ao enviar notificação de teste",
		MsgCommChannelDefaultSet:   "Canal de comunicação padrão atualizado",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("communications", communicationsMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
