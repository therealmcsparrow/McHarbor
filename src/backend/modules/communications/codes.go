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

	ErrCommChannelLinkScopeDenied     i18n.MsgCode = "err.comm_channel.link_scope_denied"
	ErrCommChannelLinkInvalid         i18n.MsgCode = "err.comm_channel.link_invalid"
	ErrCommChannelLinkAndValue        i18n.MsgCode = "err.comm_channel.link_and_value"
	ErrCommChannelLinkUnresolved      i18n.MsgCode = "err.comm_channel.link_unresolved"
	ErrCommChannelSecretNotFound      i18n.MsgCode = "err.comm_channel.secret_not_found"
	ErrCommChannelLinkedSecretMissing i18n.MsgCode = "err.comm_channel.linked_secret_missing"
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

		ErrCommChannelLinkScopeDenied:     "You may not link this secret to a communication channel",
		ErrCommChannelLinkInvalid:         "This secret cannot be linked to this field: system secrets cannot be linked, and only secret fields accept links",
		ErrCommChannelLinkAndValue:        "Provide a value or a linked secret for a field, not both",
		ErrCommChannelLinkUnresolved:      "A secret reference in a secret field does not match exactly one global secret",
		ErrCommChannelSecretNotFound:      "Secret not found",
		ErrCommChannelLinkedSecretMissing: "A secret linked to this communication channel no longer exists",
	},
	i18n.NL: { //nolint:gosec // G101: i18n message text, not a credential
		ErrCommChannelNotFound:     "Communicatiekanaal niet gevonden",
		ErrCommChannelListFailed:   "Kan communicatiekanalen niet ophalen",
		ErrCommChannelCreateFailed: "Kan communicatiekanaal niet aanmaken",
		ErrCommChannelUpdateFailed: "Kan communicatiekanaal niet bijwerken",
		ErrCommChannelRemoveFailed: "Kan communicatiekanaal niet verwijderen",
		ErrCommChannelNameRequired: "Kanaalnaam is vereist",
		ErrCommChannelTypeInvalid:  "Ongeldig kanaaltype",
		ErrCommChannelTestFailed:   "Kan testmelding niet verzenden",
		MsgCommChannelDefaultSet:   "Standaard communicatiekanaal bijgewerkt",

		ErrCommChannelLinkScopeDenied:     "U mag dit geheim niet aan een communicatiekanaal koppelen",
		ErrCommChannelLinkInvalid:         "Dit geheim kan niet aan dit veld worden gekoppeld: systeemgeheimen kunnen niet worden gekoppeld en alleen geheime velden accepteren koppelingen",
		ErrCommChannelLinkAndValue:        "Geef voor een veld een waarde of een gekoppeld geheim op, niet beide",
		ErrCommChannelLinkUnresolved:      "Een geheimverwijzing in een geheim veld komt niet overeen met precies één globaal geheim",
		ErrCommChannelSecretNotFound:      "Geheim niet gevonden",
		ErrCommChannelLinkedSecretMissing: "Een geheim dat aan dit communicatiekanaal is gekoppeld bestaat niet meer",
	},
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
		ErrCommChannelNotFound:     "Kommunikationskanal nicht gefunden",
		ErrCommChannelListFailed:   "Kommunikationskanäle konnten nicht aufgelistet werden",
		ErrCommChannelCreateFailed: "Kommunikationskanal konnte nicht erstellt werden",
		ErrCommChannelUpdateFailed: "Kommunikationskanal konnte nicht aktualisiert werden",
		ErrCommChannelRemoveFailed: "Kommunikationskanal konnte nicht entfernt werden",
		ErrCommChannelNameRequired: "Kanalname ist erforderlich",
		ErrCommChannelTypeInvalid:  "Ungültiger Kanaltyp",
		ErrCommChannelTestFailed:   "Testbenachrichtigung konnte nicht gesendet werden",
		MsgCommChannelDefaultSet:   "Standard-Kommunikationskanal aktualisiert",

		ErrCommChannelLinkScopeDenied:     "Sie dürfen dieses Secret nicht mit einem Kommunikationskanal verknüpfen",
		ErrCommChannelLinkInvalid:         "Dieses Secret kann mit diesem Feld nicht verknüpft werden: System-Secrets können nicht verknüpft werden, und nur geheime Felder akzeptieren Verknüpfungen",
		ErrCommChannelLinkAndValue:        "Geben Sie für ein Feld einen Wert oder ein verknüpftes Secret an, nicht beides",
		ErrCommChannelLinkUnresolved:      "Ein Secret-Verweis in einem geheimen Feld passt nicht zu genau einem globalen Secret",
		ErrCommChannelSecretNotFound:      "Secret nicht gefunden",
		ErrCommChannelLinkedSecretMissing: "Ein mit diesem Kommunikationskanal verknüpftes Secret existiert nicht mehr",
	},
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
		ErrCommChannelNotFound:     "Canal de comunicación no encontrado",
		ErrCommChannelListFailed:   "No se pudieron enumerar los canales de comunicación",
		ErrCommChannelCreateFailed: "No se pudo crear el canal de comunicación.",
		ErrCommChannelUpdateFailed: "No se pudo actualizar el canal de comunicación",
		ErrCommChannelRemoveFailed: "No se pudo eliminar el canal de comunicación",
		ErrCommChannelNameRequired: "El nombre del canal es obligatorio.",
		ErrCommChannelTypeInvalid:  "Tipo de canal no válido",
		ErrCommChannelTestFailed:   "No se pudo enviar la notificación de prueba",
		MsgCommChannelDefaultSet:   "Canal de comunicación predeterminado actualizado",

		ErrCommChannelLinkScopeDenied:     "No puede vincular este secreto a un canal de comunicación",
		ErrCommChannelLinkInvalid:         "Este secreto no se puede vincular a este campo: los secretos del sistema no se pueden vincular y solo los campos secretos admiten vínculos",
		ErrCommChannelLinkAndValue:        "Indique para un campo un valor o un secreto vinculado, no ambos",
		ErrCommChannelLinkUnresolved:      "Una referencia a un secreto en un campo secreto no coincide con exactamente un secreto global",
		ErrCommChannelSecretNotFound:      "Secreto no encontrado",
		ErrCommChannelLinkedSecretMissing: "Un secreto vinculado a este canal de comunicación ya no existe",
	},
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
		ErrCommChannelNotFound:     "Canal de communication introuvable",
		ErrCommChannelListFailed:   "Échec de la liste des canaux de communication",
		ErrCommChannelCreateFailed: "Échec de la création du canal de communication",
		ErrCommChannelUpdateFailed: "Échec de la mise à jour du canal de communication",
		ErrCommChannelRemoveFailed: "Échec de la suppression du canal de communication",
		ErrCommChannelNameRequired: "Le nom de la chaîne est obligatoire",
		ErrCommChannelTypeInvalid:  "Type de canal invalide",
		ErrCommChannelTestFailed:   "Échec de l'envoi de la notification de test",
		MsgCommChannelDefaultSet:   "Canal de communication par défaut mis à jour",

		ErrCommChannelLinkScopeDenied:     "Vous ne pouvez pas lier ce secret à un canal de communication",
		ErrCommChannelLinkInvalid:         "Ce secret ne peut pas être lié à ce champ : les secrets système ne peuvent pas être liés et seuls les champs secrets acceptent des liens",
		ErrCommChannelLinkAndValue:        "Indiquez pour un champ une valeur ou un secret lié, pas les deux",
		ErrCommChannelLinkUnresolved:      "Une référence de secret dans un champ secret ne correspond pas à exactement un secret global",
		ErrCommChannelSecretNotFound:      "Secret introuvable",
		ErrCommChannelLinkedSecretMissing: "Un secret lié à ce canal de communication n'existe plus",
	},
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
		ErrCommChannelNotFound:     "Canal de comunicação não encontrado",
		ErrCommChannelListFailed:   "Falha ao listar canais de comunicação",
		ErrCommChannelCreateFailed: "Falha ao criar canal de comunicação",
		ErrCommChannelUpdateFailed: "Falha ao atualizar o canal de comunicação",
		ErrCommChannelRemoveFailed: "Falha ao remover canal de comunicação",
		ErrCommChannelNameRequired: "O nome do canal é obrigatório",
		ErrCommChannelTypeInvalid:  "Tipo de canal inválido",
		ErrCommChannelTestFailed:   "Falha ao enviar notificação de teste",
		MsgCommChannelDefaultSet:   "Canal de comunicação padrão atualizado",

		ErrCommChannelLinkScopeDenied:     "Você não pode vincular este segredo a um canal de comunicação",
		ErrCommChannelLinkInvalid:         "Este segredo não pode ser vinculado a este campo: segredos do sistema não podem ser vinculados e apenas campos secretos aceitam vínculos",
		ErrCommChannelLinkAndValue:        "Informe para um campo um valor ou um segredo vinculado, não ambos",
		ErrCommChannelLinkUnresolved:      "Uma referência de segredo em um campo secreto não corresponde a exatamente um segredo global",
		ErrCommChannelSecretNotFound:      "Segredo não encontrado",
		ErrCommChannelLinkedSecretMissing: "Um segredo vinculado a este canal de comunicação não existe mais",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("communications", communicationsMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
