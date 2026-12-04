// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrWorkflowNotFound         i18n.MsgCode = "err.workflow.not_found"
	ErrWorkflowNameRequired     i18n.MsgCode = "err.workflow.name_required"
	ErrLinkOutputListFailed     i18n.MsgCode = "err.workflow.link_output_list_failed"
	ErrWorkflowNodeListFailed   i18n.MsgCode = "err.workflow_node.list_failed"
	ErrWorkflowNodeUpdateFailed i18n.MsgCode = "err.workflow_node.update_failed"
	ErrWorkflowNodeKeyRequired  i18n.MsgCode = "err.workflow_node.key_required"
)

// workflowsMessages holds the six translations of every code above.
var workflowsMessages = i18n.Messages{
	i18n.EN: {
		ErrWorkflowNotFound:         "Workflow not found",
		ErrWorkflowNameRequired:     "Name is required",
		ErrLinkOutputListFailed:     "Failed to list link outputs",
		ErrWorkflowNodeListFailed:   "Failed to list workflow node availability",
		ErrWorkflowNodeUpdateFailed: "Failed to update workflow node availability",
		ErrWorkflowNodeKeyRequired:  "Workflow node key is required",
	},
	i18n.NL: {
		ErrWorkflowNotFound:         "Workflow niet gevonden",
		ErrWorkflowNameRequired:     "Naam is vereist",
		ErrLinkOutputListFailed:     "Kan link-uitvoeren niet ophalen",
		ErrWorkflowNodeListFailed:   "Kan workflow-nodebeschikbaarheid niet ophalen",
		ErrWorkflowNodeUpdateFailed: "Kan workflow-nodebeschikbaarheid niet bijwerken",
		ErrWorkflowNodeKeyRequired:  "Workflow-nodesleutel is vereist",
	},
	i18n.DE: {
		ErrWorkflowNotFound:         "Workflow nicht gefunden",
		ErrWorkflowNameRequired:     "Name ist erforderlich",
		ErrLinkOutputListFailed:     "Link-Ausgaben konnten nicht aufgelistet werden",
		ErrWorkflowNodeListFailed:   "Workflow-Knotenverfugbarkeit konnte nicht aufgelistet werden",
		ErrWorkflowNodeUpdateFailed: "Workflow-Knotenverfugbarkeit konnte nicht aktualisiert werden",
		ErrWorkflowNodeKeyRequired:  "Workflow-Knotenschlussel ist erforderlich",
	},
	i18n.ES: {
		ErrWorkflowNotFound:         "Flujo de trabajo no encontrado",
		ErrWorkflowNameRequired:     "El nombre es obligatorio",
		ErrLinkOutputListFailed:     "No se pudieron enumerar las salidas del enlace",
		ErrWorkflowNodeListFailed:   "No se pudo enumerar la disponibilidad del nodo de flujo de trabajo",
		ErrWorkflowNodeUpdateFailed: "No se pudo actualizar la disponibilidad del nodo de flujo de trabajo",
		ErrWorkflowNodeKeyRequired:  "Se requiere la clave del nodo de flujo de trabajo",
	},
	i18n.FR: {
		ErrWorkflowNotFound:         "Flux de travail introuvable",
		ErrWorkflowNameRequired:     "Le nom est requis",
		ErrLinkOutputListFailed:     "Échec de la liste des sorties du lien",
		ErrWorkflowNodeListFailed:   "Échec de la liste de la disponibilité des nœuds de workflow",
		ErrWorkflowNodeUpdateFailed: "Échec de la mise à jour de la disponibilité du nœud de workflow",
		ErrWorkflowNodeKeyRequired:  "La clé du nœud de workflow est requise",
	},
	i18n.PT: {
		ErrWorkflowNotFound:         "Fluxo de trabalho não encontrado",
		ErrWorkflowNameRequired:     "O nome é obrigatório",
		ErrLinkOutputListFailed:     "Falha ao listar as saídas do link",
		ErrWorkflowNodeListFailed:   "Falha ao listar a disponibilidade do nó do fluxo de trabalho",
		ErrWorkflowNodeUpdateFailed: "Falha ao atualizar a disponibilidade do nó do fluxo de trabalho",
		ErrWorkflowNodeKeyRequired:  "A chave do nó do fluxo de trabalho é obrigatória",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("workflows", workflowsMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
