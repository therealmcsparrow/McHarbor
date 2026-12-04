// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package webhooks

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrWebhookNotFound     i18n.MsgCode = "err.webhook.not_found"
	ErrWebhookListFailed   i18n.MsgCode = "err.webhook.list_failed"
	ErrWebhookCreateFailed i18n.MsgCode = "err.webhook.create_failed"
	ErrWebhookUpdateFailed i18n.MsgCode = "err.webhook.update_failed"
	ErrWebhookNameRequired i18n.MsgCode = "err.webhook.name_required"
	ErrWebhookUrlRequired  i18n.MsgCode = "err.webhook.url_required"
)

// webhooksMessages holds the six translations of every code above.
var webhooksMessages = i18n.Messages{
	i18n.EN: {
		ErrWebhookNotFound:     "Webhook not found",
		ErrWebhookListFailed:   "Failed to list webhooks",
		ErrWebhookCreateFailed: "Failed to create webhook",
		ErrWebhookUpdateFailed: "Failed to update webhook",
		ErrWebhookNameRequired: "Webhook name is required",
		ErrWebhookUrlRequired:  "Webhook URL is required",
	},
	i18n.NL: {
		ErrWebhookNotFound:     "Webhook niet gevonden",
		ErrWebhookListFailed:   "Kan webhooks niet ophalen",
		ErrWebhookCreateFailed: "Kan webhook niet aanmaken",
		ErrWebhookUpdateFailed: "Kan webhook niet bijwerken",
		ErrWebhookNameRequired: "Webhooknaam is vereist",
		ErrWebhookUrlRequired:  "Webhook-URL is vereist",
	},
	i18n.DE: {
		ErrWebhookNotFound:     "Webhook nicht gefunden",
		ErrWebhookListFailed:   "Webhooks konnten nicht aufgelistet werden",
		ErrWebhookCreateFailed: "Webhook konnte nicht erstellt werden",
		ErrWebhookUpdateFailed: "Webhook konnte nicht aktualisiert werden",
		ErrWebhookNameRequired: "Webhook-Name ist erforderlich",
		ErrWebhookUrlRequired:  "Webhook-URL ist erforderlich",
	},
	i18n.ES: {
		ErrWebhookNotFound:     "Webhook no encontrado",
		ErrWebhookListFailed:   "No se pudieron enumerar los webhooks",
		ErrWebhookCreateFailed: "No se pudo crear el webhook",
		ErrWebhookUpdateFailed: "No se pudo actualizar el webhook",
		ErrWebhookNameRequired: "El nombre del webhook es obligatorio.",
		ErrWebhookUrlRequired:  "Se requiere la URL del webhook",
	},
	i18n.FR: {
		ErrWebhookNotFound:     "Webhook introuvable",
		ErrWebhookListFailed:   "Échec de la liste des webhooks",
		ErrWebhookCreateFailed: "Échec de la création du webhook",
		ErrWebhookUpdateFailed: "Échec de la mise à jour du webhook",
		ErrWebhookNameRequired: "Le nom du webhook est requis",
		ErrWebhookUrlRequired:  "L'URL du webhook est obligatoire",
	},
	i18n.PT: {
		ErrWebhookNotFound:     "Webhook não encontrado",
		ErrWebhookListFailed:   "Falha ao listar webhooks",
		ErrWebhookCreateFailed: "Falha ao criar webhook",
		ErrWebhookUpdateFailed: "Falha ao atualizar o webhook",
		ErrWebhookNameRequired: "O nome do webhook é obrigatório",
		ErrWebhookUrlRequired:  "O URL do webhook é obrigatório",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("webhooks", webhooksMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
