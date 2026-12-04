// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrGitOpsPipelineNotFound     i18n.MsgCode = "err.gitops.pipeline_not_found"
	ErrGitOpsStageNotFound        i18n.MsgCode = "err.gitops.stage_not_found"
	ErrGitOpsApprovalNotFound     i18n.MsgCode = "err.gitops.approval_not_found"
	ErrGitOpsPreviewNotFound      i18n.MsgCode = "err.gitops.preview_not_found"
	ErrGitOpsListFailed           i18n.MsgCode = "err.gitops.list_failed"
	ErrGitOpsCreateFailed         i18n.MsgCode = "err.gitops.create_failed"
	ErrGitOpsUpdateFailed         i18n.MsgCode = "err.gitops.update_failed"
	ErrGitOpsRemoveFailed         i18n.MsgCode = "err.gitops.remove_failed"
	ErrGitOpsPromoteFailed        i18n.MsgCode = "err.gitops.promote_failed"
	ErrGitOpsApproveFailed        i18n.MsgCode = "err.gitops.approve_failed"
	ErrGitOpsRejectFailed         i18n.MsgCode = "err.gitops.reject_failed"
	ErrGitOpsWebhookFailed        i18n.MsgCode = "err.gitops.webhook_failed"
	ErrGitOpsNameRequired         i18n.MsgCode = "err.gitops.name_required"
	ErrGitOpsRepoMissing          i18n.MsgCode = "err.gitops.repo_missing"
	ErrGitOpsWebhookSignatureBad  i18n.MsgCode = "err.gitops.webhook_signature_bad"
	ErrGitOpsPreviewDestroyFailed i18n.MsgCode = "err.gitops.preview_destroy_failed"
	MsgGitOpsWebhookIgnored       i18n.MsgCode = "msg.gitops.webhook_ignored"
)

// gitopsMessages holds the six translations of every code above.
var gitopsMessages = i18n.Messages{
	i18n.EN: {
		ErrGitOpsPipelineNotFound:     "GitOps pipeline not found",
		ErrGitOpsStageNotFound:        "GitOps stage not found",
		ErrGitOpsApprovalNotFound:     "GitOps approval request not found",
		ErrGitOpsPreviewNotFound:      "GitOps PR preview not found",
		ErrGitOpsListFailed:           "Failed to list GitOps pipelines",
		ErrGitOpsCreateFailed:         "Failed to create GitOps pipeline",
		ErrGitOpsUpdateFailed:         "Failed to update GitOps pipeline",
		ErrGitOpsRemoveFailed:         "Failed to delete GitOps pipeline",
		ErrGitOpsPromoteFailed:        "Failed to promote deployment to next stage",
		ErrGitOpsApproveFailed:        "Failed to approve pipeline stage",
		ErrGitOpsRejectFailed:         "Failed to reject pipeline stage",
		ErrGitOpsWebhookFailed:        "Failed to process Git webhook payload",
		ErrGitOpsNameRequired:         "Pipeline name is required",
		ErrGitOpsRepoMissing:          "Repository does not exist or was deleted",
		ErrGitOpsWebhookSignatureBad:  "Webhook signature verification failed",
		ErrGitOpsPreviewDestroyFailed: "Destroying the preview environment failed",
		MsgGitOpsWebhookIgnored:       "Webhook received",
	},
	i18n.NL: {
		ErrGitOpsPipelineNotFound:     "GitOps-pipeline niet gevonden",
		ErrGitOpsStageNotFound:        "GitOps-fase niet gevonden",
		ErrGitOpsApprovalNotFound:     "GitOps-goedkeuringsverzoek niet gevonden",
		ErrGitOpsPreviewNotFound:      "GitOps-PR-preview niet gevonden",
		ErrGitOpsListFailed:           "Kan GitOps-pipelines niet ophalen",
		ErrGitOpsCreateFailed:         "Kan GitOps-pipeline niet aanmaken",
		ErrGitOpsUpdateFailed:         "Kan GitOps-pipeline niet bijwerken",
		ErrGitOpsRemoveFailed:         "Kan GitOps-pipeline niet verwijderen",
		ErrGitOpsPromoteFailed:        "Kan deployment niet promoveren naar de volgende fase",
		ErrGitOpsApproveFailed:        "Kan pipeline-fase niet goedkeuren",
		ErrGitOpsRejectFailed:         "Kan pipeline-fase niet afwijzen",
		ErrGitOpsWebhookFailed:        "Kan Git-webhook-payload niet verwerken",
		ErrGitOpsNameRequired:         "Pipelinenaam is vereist",
		ErrGitOpsRepoMissing:          "Repository bestaat niet of is verwijderd",
		ErrGitOpsWebhookSignatureBad:  "Webhook-handtekeningverificatie mislukt",
		ErrGitOpsPreviewDestroyFailed: "Destroying the preview environment failed",
		MsgGitOpsWebhookIgnored:       "Webhook received",
	},
	i18n.DE: {
		ErrGitOpsPipelineNotFound:     "GitOps-Pipeline nicht gefunden",
		ErrGitOpsStageNotFound:        "GitOps-Phase nicht gefunden",
		ErrGitOpsApprovalNotFound:     "GitOps-Genehmigungsanfrage nicht gefunden",
		ErrGitOpsPreviewNotFound:      "GitOps-PR-Vorschau nicht gefunden",
		ErrGitOpsListFailed:           "GitOps-Pipelines konnten nicht aufgelistet werden",
		ErrGitOpsCreateFailed:         "GitOps-Pipeline konnte nicht erstellt werden",
		ErrGitOpsUpdateFailed:         "GitOps-Pipeline konnte nicht aktualisiert werden",
		ErrGitOpsRemoveFailed:         "GitOps-Pipeline konnte nicht gelöscht werden",
		ErrGitOpsPromoteFailed:        "Deployment konnte nicht in die nächste Phase hochgestuft werden",
		ErrGitOpsApproveFailed:        "Pipeline-Phase konnte nicht genehmigt werden",
		ErrGitOpsRejectFailed:         "Pipeline-Phase konnte nicht abgelehnt werden",
		ErrGitOpsWebhookFailed:        "Git-Webhook-Payload konnte nicht verarbeitet werden",
		ErrGitOpsNameRequired:         "Pipeline-Name ist erforderlich",
		ErrGitOpsRepoMissing:          "Repository existiert nicht oder wurde gelöscht",
		ErrGitOpsWebhookSignatureBad:  "Webhook-Signaturprüfung fehlgeschlagen",
		ErrGitOpsPreviewDestroyFailed: "Destroying the preview environment failed",
		MsgGitOpsWebhookIgnored:       "Webhook received",
	},
	i18n.ES: {
		ErrGitOpsPipelineNotFound:     "Pipeline de GitOps no encontrado",
		ErrGitOpsStageNotFound:        "Etapa de GitOps no encontrada",
		ErrGitOpsApprovalNotFound:     "Solicitud de aprobación de GitOps no encontrada",
		ErrGitOpsPreviewNotFound:      "Vista previa de PR de GitOps no encontrada",
		ErrGitOpsListFailed:           "No se pudieron listar las pipelines de GitOps",
		ErrGitOpsCreateFailed:         "No se pudo crear la pipeline de GitOps",
		ErrGitOpsUpdateFailed:         "No se pudo actualizar la pipeline de GitOps",
		ErrGitOpsRemoveFailed:         "No se pudo eliminar la pipeline de GitOps",
		ErrGitOpsPromoteFailed:        "No se pudo promover el despliegue a la siguiente etapa",
		ErrGitOpsApproveFailed:        "No se pudo aprobar la etapa de la pipeline",
		ErrGitOpsRejectFailed:         "No se pudo rechazar la etapa de la pipeline",
		ErrGitOpsWebhookFailed:        "No se pudo procesar el payload del webhook de Git",
		ErrGitOpsNameRequired:         "El nombre de la pipeline es obligatorio",
		ErrGitOpsRepoMissing:          "El repositorio no existe o fue eliminado",
		ErrGitOpsWebhookSignatureBad:  "Falló la verificación de la firma del webhook",
		ErrGitOpsPreviewDestroyFailed: "Destroying the preview environment failed",
		MsgGitOpsWebhookIgnored:       "Webhook received",
	},
	i18n.FR: {
		ErrGitOpsPipelineNotFound:     "Pipeline GitOps introuvable",
		ErrGitOpsStageNotFound:        "Étape GitOps introuvable",
		ErrGitOpsApprovalNotFound:     "Demande d'approbation GitOps introuvable",
		ErrGitOpsPreviewNotFound:      "Aperçu RP GitOps introuvable",
		ErrGitOpsListFailed:           "Échec de la liste des pipelines GitOps",
		ErrGitOpsCreateFailed:         "Échec de la création de la pipeline GitOps",
		ErrGitOpsUpdateFailed:         "Échec de la mise à jour de la pipeline GitOps",
		ErrGitOpsRemoveFailed:         "Échec de la suppression de la pipeline GitOps",
		ErrGitOpsPromoteFailed:        "Échec de la promotion du déploiement à l'étape suivante",
		ErrGitOpsApproveFailed:        "Échec de l'approbation de l'étape de la pipeline",
		ErrGitOpsRejectFailed:         "Échec du rejet de l'étape de la pipeline",
		ErrGitOpsWebhookFailed:        "Échec du traitement de la charge utile du webhook Git",
		ErrGitOpsNameRequired:         "Le nom de la pipeline est requis",
		ErrGitOpsRepoMissing:          "Le référentiel n'existe pas ou a été supprimé",
		ErrGitOpsWebhookSignatureBad:  "Échec de la vérification de la signature du webhook",
		ErrGitOpsPreviewDestroyFailed: "Destroying the preview environment failed",
		MsgGitOpsWebhookIgnored:       "Webhook received",
	},
	i18n.PT: {
		ErrGitOpsPipelineNotFound:     "Pipeline do GitOps não encontrada",
		ErrGitOpsStageNotFound:        "Estágio do GitOps não encontrado",
		ErrGitOpsApprovalNotFound:     "Solicitação de aprovação do GitOps não encontrada",
		ErrGitOpsPreviewNotFound:      "Pré-visualização de PR do GitOps não encontrada",
		ErrGitOpsListFailed:           "Falha ao listar pipelines do GitOps",
		ErrGitOpsCreateFailed:         "Falha ao criar pipeline do GitOps",
		ErrGitOpsUpdateFailed:         "Falha ao atualizar pipeline do GitOps",
		ErrGitOpsRemoveFailed:         "Falha ao excluir pipeline do GitOps",
		ErrGitOpsPromoteFailed:        "Falha ao promover implantação para o próximo estágio",
		ErrGitOpsApproveFailed:        "Falha ao aprovar estágio da pipeline",
		ErrGitOpsRejectFailed:         "Falha ao rejeitar estágio da pipeline",
		ErrGitOpsWebhookFailed:        "Falha ao processar payload do webhook do Git",
		ErrGitOpsNameRequired:         "O nome da pipeline é obrigatório",
		ErrGitOpsRepoMissing:          "Repositório não existe ou foi excluído",
		ErrGitOpsWebhookSignatureBad:  "Falha na verificação da assinatura do webhook",
		ErrGitOpsPreviewDestroyFailed: "Destroying the preview environment failed",
		MsgGitOpsWebhookIgnored:       "Webhook received",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("gitops", gitopsMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
