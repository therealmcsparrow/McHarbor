// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrCodeStackNotFound       i18n.MsgCode = "err.stack.not_found"
	ErrStackCreateFailed       i18n.MsgCode = "err.stack.create_failed"
	ErrStackUpdateFailed       i18n.MsgCode = "err.stack.update_failed"
	ErrStackRemoveFailed       i18n.MsgCode = "err.stack.remove_failed"
	ErrStackDeployFailed       i18n.MsgCode = "err.stack.deploy_failed"
	ErrStackStopFailed         i18n.MsgCode = "err.stack.stop_failed"
	ErrStackDownFailed         i18n.MsgCode = "err.stack.down_failed"
	ErrStackRestartFailed      i18n.MsgCode = "err.stack.restart_failed"
	ErrStackLogsFailed         i18n.MsgCode = "err.stack.logs_failed"
	ErrStackComposeFailed      i18n.MsgCode = "err.stack.compose_not_found"
	ErrStackComposeRequired    i18n.MsgCode = "err.stack.compose_required"
	ErrCodeStackAlreadyManaged i18n.MsgCode = "err.stack.already_managed"
	ErrStackAdoptFailed        i18n.MsgCode = "err.stack.adopt_failed"
	ErrStackPreviewFailed      i18n.MsgCode = "err.stack.preview_failed"
	ErrStackLinkFailed         i18n.MsgCode = "err.stack.link_failed"
	ErrStackWebhookNotFound    i18n.MsgCode = "err.stack.webhook_not_found"
	ErrStackWebhookFailed      i18n.MsgCode = "err.stack.webhook_failed"
	ErrStackPruneFailed        i18n.MsgCode = "err.stack.prune_failed"
	ErrStackEnvVarsFailed      i18n.MsgCode = "err.stack.env_vars_failed"
	MsgStackRemoved            i18n.MsgCode = "msg.stack.removed"
	MsgStackEnvVarsUpdated     i18n.MsgCode = "msg.stack.env_vars_updated"
	ErrStackUpdateCheckFailed  i18n.MsgCode = "err.stack.update_check_failed"
)

// stacksBaseMessages holds the six translations of every code above.
var stacksBaseMessages = i18n.Messages{
	i18n.EN: {
		ErrCodeStackNotFound:       "Stack not found",
		ErrStackCreateFailed:       "Failed to create stack",
		ErrStackUpdateFailed:       "Failed to update stack",
		ErrStackRemoveFailed:       "Failed to remove stack",
		ErrStackDeployFailed:       "Failed to deploy stack",
		ErrStackStopFailed:         "Failed to stop stack",
		ErrStackDownFailed:         "Failed to bring down stack",
		ErrStackRestartFailed:      "Failed to restart stack",
		ErrStackLogsFailed:         "Failed to fetch stack logs",
		ErrStackComposeFailed:      "Compose file not found",
		ErrStackComposeRequired:    "Compose content is required",
		ErrCodeStackAlreadyManaged: "Stack is already managed",
		ErrStackAdoptFailed:        "Failed to adopt stack",
		ErrStackPreviewFailed:      "Failed to generate compose preview",
		ErrStackLinkFailed:         "Failed to link container to stack",
		ErrStackWebhookNotFound:    "Stack webhook not found",
		ErrStackWebhookFailed:      "Failed to deliver webhook",
		ErrStackPruneFailed:        "Failed to prune orphaned services",
		ErrStackEnvVarsFailed:      "Failed to update environment variables",
		MsgStackRemoved:            "Stack removed",
		MsgStackEnvVarsUpdated:     "Environment variables updated",
		ErrStackUpdateCheckFailed:  "Failed to check for stack image updates",
	},
	i18n.NL: {
		ErrCodeStackNotFound:       "Stack niet gevonden",
		ErrStackCreateFailed:       "Kan stack niet aanmaken",
		ErrStackUpdateFailed:       "Kan stack niet bijwerken",
		ErrStackRemoveFailed:       "Kan stack niet verwijderen",
		ErrStackDeployFailed:       "Kan stack niet deployen",
		ErrStackStopFailed:         "Kan stack niet stoppen",
		ErrStackDownFailed:         "Kan stack niet afsluiten",
		ErrStackRestartFailed:      "Kan stack niet herstarten",
		ErrStackLogsFailed:         "Kan stacklogboeken niet ophalen",
		ErrStackComposeFailed:      "Compose-bestand niet gevonden",
		ErrStackComposeRequired:    "Compose-inhoud is vereist",
		ErrCodeStackAlreadyManaged: "Stack wordt al beheerd",
		ErrStackAdoptFailed:        "Kan stack niet overnemen",
		ErrStackPreviewFailed:      "Kan compose-voorbeeld niet genereren",
		ErrStackLinkFailed:         "Kan container niet aan stack koppelen",
		ErrStackWebhookNotFound:    "Stack-webhook niet gevonden",
		ErrStackWebhookFailed:      "Kan webhook niet afleveren",
		ErrStackPruneFailed:        "Kan verweesde services niet opruimen",
		ErrStackEnvVarsFailed:      "Kan omgevingsvariabelen niet bijwerken",
		MsgStackRemoved:            "Stack verwijderd",
		MsgStackEnvVarsUpdated:     "Omgevingsvariabelen bijgewerkt",
		ErrStackUpdateCheckFailed:  "Kan stack image updates niet controleren",
	},
	i18n.DE: {
		ErrCodeStackNotFound:       "Stack nicht gefunden",
		ErrStackCreateFailed:       "Stack konnte nicht erstellt werden",
		ErrStackUpdateFailed:       "Stack konnte nicht aktualisiert werden",
		ErrStackRemoveFailed:       "Stack konnte nicht entfernt werden",
		ErrStackDeployFailed:       "Stack konnte nicht bereitgestellt werden",
		ErrStackStopFailed:         "Stack konnte nicht gestoppt werden",
		ErrStackDownFailed:         "Stack konnte nicht heruntergefahren werden",
		ErrStackRestartFailed:      "Stack konnte nicht neu gestartet werden",
		ErrStackLogsFailed:         "Stack-Protokolle konnten nicht abgerufen werden",
		ErrStackComposeFailed:      "Compose-Datei nicht gefunden",
		ErrStackComposeRequired:    "Compose-Inhalt ist erforderlich",
		ErrCodeStackAlreadyManaged: "Stack wird bereits verwaltet",
		ErrStackAdoptFailed:        "Stack konnte nicht übernommen werden",
		ErrStackPreviewFailed:      "Compose-Vorschau konnte nicht erstellt werden",
		ErrStackLinkFailed:         "Container konnte nicht mit Stack verknüpft werden",
		ErrStackWebhookNotFound:    "Stack-Webhook nicht gefunden",
		ErrStackWebhookFailed:      "Webhook konnte nicht zugestellt werden",
		ErrStackPruneFailed:        "Verwaiste Dienste konnten nicht bereinigt werden",
		ErrStackEnvVarsFailed:      "Umgebungsvariablen konnten nicht aktualisiert werden",
		MsgStackRemoved:            "Stack entfernt",
		MsgStackEnvVarsUpdated:     "Umgebungsvariablen aktualisiert",
		ErrStackUpdateCheckFailed:  "Überprüfung auf Stack-Image-Updates fehlgeschlagen",
	},
	i18n.ES: {
		ErrCodeStackNotFound:       "Pila no encontrada",
		ErrStackCreateFailed:       "No se pudo crear la pila",
		ErrStackUpdateFailed:       "No se pudo actualizar la pila",
		ErrStackRemoveFailed:       "No se pudo eliminar la pila",
		ErrStackDeployFailed:       "No se pudo implementar la pila",
		ErrStackStopFailed:         "No se pudo detener la pila",
		ErrStackDownFailed:         "No se pudo bajar la pila",
		ErrStackRestartFailed:      "No se pudo reiniciar la pila",
		ErrStackLogsFailed:         "No se pudieron recuperar los registros de la pila",
		ErrStackComposeFailed:      "Archivo Compose no encontrado",
		ErrStackComposeRequired:    "Se requiere contenido Compose",
		ErrCodeStackAlreadyManaged: "La pila ya está administrada",
		ErrStackAdoptFailed:        "No se pudo adoptar la pila",
		ErrStackPreviewFailed:      "No se pudo generar la vista previa de redacción",
		ErrStackLinkFailed:         "No se pudo vincular el contenedor a la pila",
		ErrStackWebhookNotFound:    "Webhook de pila no encontrado",
		ErrStackWebhookFailed:      "No se pudo entregar el webhook",
		ErrStackPruneFailed:        "No se pudieron eliminar los servicios huérfanos",
		ErrStackEnvVarsFailed:      "No se pudieron actualizar las variables de entorno",
		MsgStackRemoved:            "Pila eliminada",
		MsgStackEnvVarsUpdated:     "Variables de entorno actualizadas",
		ErrStackUpdateCheckFailed:  "No se pudieron verificar las actualizaciones de la imagen de la pila",
	},
	i18n.FR: {
		ErrCodeStackNotFound:       "Pile introuvable",
		ErrStackCreateFailed:       "Échec de la création de la pile",
		ErrStackUpdateFailed:       "Échec de la mise à jour de la pile",
		ErrStackRemoveFailed:       "Échec de la suppression de la pile",
		ErrStackDeployFailed:       "Échec du déploiement de la pile",
		ErrStackStopFailed:         "Échec de l'arrêt de la pile",
		ErrStackDownFailed:         "Échec de la suppression de la pile",
		ErrStackRestartFailed:      "Échec du redémarrage de la pile",
		ErrStackLogsFailed:         "Échec de la récupération des journaux de pile",
		ErrStackComposeFailed:      "Fichier Compose introuvable",
		ErrStackComposeRequired:    "Le contenu Compose est requis",
		ErrCodeStackAlreadyManaged: "La pile est déjà gérée",
		ErrStackAdoptFailed:        "Échec de l'adoption de la pile",
		ErrStackPreviewFailed:      "Échec de la génération de l'aperçu de la composition",
		ErrStackLinkFailed:         "Échec de la liaison du conteneur à la pile",
		ErrStackWebhookNotFound:    "Webhook de pile introuvable",
		ErrStackWebhookFailed:      "Échec de la livraison du webhook",
		ErrStackPruneFailed:        "Échec de l'élagage des services orphelins",
		ErrStackEnvVarsFailed:      "Échec de la mise à jour des variables d'environnement",
		MsgStackRemoved:            "Pile supprimée",
		MsgStackEnvVarsUpdated:     "Variables d'environnement mises à jour",
		ErrStackUpdateCheckFailed:  "Échec de la vérification des mises à jour des images de pile",
	},
	i18n.PT: {
		ErrCodeStackNotFound:       "Pilha não encontrada",
		ErrStackCreateFailed:       "Falha ao criar pilha",
		ErrStackUpdateFailed:       "Falha ao atualizar a pilha",
		ErrStackRemoveFailed:       "Falha ao remover pilha",
		ErrStackDeployFailed:       "Falha ao implantar a pilha",
		ErrStackStopFailed:         "Falha ao parar a pilha",
		ErrStackDownFailed:         "Falha ao derrubar a pilha",
		ErrStackRestartFailed:      "Falha ao reiniciar a pilha",
		ErrStackLogsFailed:         "Falha ao buscar logs de pilha",
		ErrStackComposeFailed:      "Arquivo Compose não encontrado",
		ErrStackComposeRequired:    "O conteúdo Compose é obrigatório",
		ErrCodeStackAlreadyManaged: "A pilha já está gerenciada",
		ErrStackAdoptFailed:        "Falha ao adotar pilha",
		ErrStackPreviewFailed:      "Falha ao gerar visualização da composição",
		ErrStackLinkFailed:         "Falha ao vincular o contêiner à pilha",
		ErrStackWebhookNotFound:    "Webhook de pilha não encontrado",
		ErrStackWebhookFailed:      "Falha ao entregar o webhook",
		ErrStackPruneFailed:        "Falha ao remover serviços órfãos",
		ErrStackEnvVarsFailed:      "Falha ao atualizar variáveis de ambiente",
		MsgStackRemoved:            "Pilha removida",
		MsgStackEnvVarsUpdated:     "Variáveis de ambiente atualizadas",
		ErrStackUpdateCheckFailed:  "Falha ao verificar atualizações de imagens de pilha",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("stacks", stacksBaseMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
