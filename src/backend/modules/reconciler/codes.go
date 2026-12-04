// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package reconciler

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrReconcilerFailed        i18n.MsgCode = "err.reconciler.failed"
	ErrReconcilerNotFound      i18n.MsgCode = "err.reconciler.not_found"
	ErrReconcilerListFailed    i18n.MsgCode = "err.reconciler.list_failed"
	ErrReconcilerCreateFailed  i18n.MsgCode = "err.reconciler.create_failed"
	ErrReconcilerUpdateFailed  i18n.MsgCode = "err.reconciler.update_failed"
	ErrReconcilerNameRequired  i18n.MsgCode = "err.reconciler.name_required"
	ErrReconcilerContainerReq  i18n.MsgCode = "err.reconciler.container_required"
	ErrReconcilerImageRequired i18n.MsgCode = "err.reconciler.image_required"
	ErrReconcilerDockerFailed  i18n.MsgCode = "err.reconciler.docker_failed"
)

// reconcilerMessages holds the six translations of every code above.
var reconcilerMessages = i18n.Messages{
	i18n.EN: {
		ErrReconcilerFailed:        "Reconciler operation failed",
		ErrReconcilerNotFound:      "Reconciler rule not found",
		ErrReconcilerListFailed:    "Failed to list reconciler rules",
		ErrReconcilerCreateFailed:  "Failed to create reconciler rule",
		ErrReconcilerUpdateFailed:  "Failed to update reconciler rule",
		ErrReconcilerNameRequired:  "Reconciler rule name is required",
		ErrReconcilerContainerReq:  "Container is required",
		ErrReconcilerImageRequired: "Image is required",
		ErrReconcilerDockerFailed:  "Docker operation failed during reconciliation",
	},
	i18n.NL: {
		ErrReconcilerFailed:        "Reconciler-bewerking mislukt",
		ErrReconcilerNotFound:      "Reconciler-regel niet gevonden",
		ErrReconcilerListFailed:    "Kan reconciler-regels niet ophalen",
		ErrReconcilerCreateFailed:  "Kan reconciler-regel niet aanmaken",
		ErrReconcilerUpdateFailed:  "Kan reconciler-regel niet bijwerken",
		ErrReconcilerNameRequired:  "Naam van reconciler-regel is vereist",
		ErrReconcilerContainerReq:  "Container is vereist",
		ErrReconcilerImageRequired: "Image is vereist",
		ErrReconcilerDockerFailed:  "Docker-bewerking mislukt tijdens reconciliatie",
	},
	i18n.DE: {
		ErrReconcilerFailed:        "Reconciler-Vorgang fehlgeschlagen",
		ErrReconcilerNotFound:      "Reconciler-Regel nicht gefunden",
		ErrReconcilerListFailed:    "Reconciler-Regeln konnten nicht aufgelistet werden",
		ErrReconcilerCreateFailed:  "Reconciler-Regel konnte nicht erstellt werden",
		ErrReconcilerUpdateFailed:  "Reconciler-Regel konnte nicht aktualisiert werden",
		ErrReconcilerNameRequired:  "Name der Reconciler-Regel ist erforderlich",
		ErrReconcilerContainerReq:  "Container ist erforderlich",
		ErrReconcilerImageRequired: "Image ist erforderlich",
		ErrReconcilerDockerFailed:  "Docker-Vorgang während der Reconciliation fehlgeschlagen",
	},
	i18n.ES: {
		ErrReconcilerFailed:        "Error en la operación del conciliador",
		ErrReconcilerNotFound:      "No se encontró la regla del conciliador",
		ErrReconcilerListFailed:    "No se pudieron enumerar las reglas del conciliador",
		ErrReconcilerCreateFailed:  "No se pudo crear la regla del conciliador",
		ErrReconcilerUpdateFailed:  "No se pudo actualizar la regla del conciliador",
		ErrReconcilerNameRequired:  "El nombre de la regla del conciliador es obligatorio",
		ErrReconcilerContainerReq:  "Se requiere contenedor",
		ErrReconcilerImageRequired: "Se requiere imagen",
		ErrReconcilerDockerFailed:  "La operación Docker falló durante la reconciliación",
	},
	i18n.FR: {
		ErrReconcilerFailed:        "L'opération de réconciliation a échoué",
		ErrReconcilerNotFound:      "Règle de réconciliation introuvable",
		ErrReconcilerListFailed:    "Échec de la liste des règles du rapprocheur",
		ErrReconcilerCreateFailed:  "Échec de la création d'une règle de rapprochement",
		ErrReconcilerUpdateFailed:  "Échec de la mise à jour de la règle du rapprochement",
		ErrReconcilerNameRequired:  "Le nom de la règle du réconciliateur est obligatoire",
		ErrReconcilerContainerReq:  "Un conteneur est requis",
		ErrReconcilerImageRequired: "L'image est requise",
		ErrReconcilerDockerFailed:  "L'opération Docker a échoué lors de la réconciliation",
	},
	i18n.PT: {
		ErrReconcilerFailed:        "A operação do reconciliador falhou",
		ErrReconcilerNotFound:      "Regra do reconciliador não encontrada",
		ErrReconcilerListFailed:    "Falha ao listar regras do reconciliador",
		ErrReconcilerCreateFailed:  "Falha ao criar regra do reconciliador",
		ErrReconcilerUpdateFailed:  "Falha ao atualizar a regra do reconciliador",
		ErrReconcilerNameRequired:  "O nome da regra do reconciliador é obrigatório",
		ErrReconcilerContainerReq:  "O contêiner é obrigatório",
		ErrReconcilerImageRequired: "A imagem é obrigatória",
		ErrReconcilerDockerFailed:  "A operação Docker falhou durante a reconciliação",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("reconciler", reconcilerMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
