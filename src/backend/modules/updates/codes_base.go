// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrAgentUpdateFailed    i18n.MsgCode = "err.agent.update_failed"
	ErrUpdateNotFound       i18n.MsgCode = "err.update.not_found"
	ErrUpdateListFailed     i18n.MsgCode = "err.update.list_failed"
	ErrUpdateCreateFailed   i18n.MsgCode = "err.update.create_failed"
	ErrUpdateRemoveFailed   i18n.MsgCode = "err.update.remove_failed"
	ErrUpdateNameRequired   i18n.MsgCode = "err.update.name_required"
	MsgAgentUpdateTriggered i18n.MsgCode = "msg.agent.update_triggered"
)

// updatesBaseMessages holds the six translations of every code above.
var updatesBaseMessages = i18n.Messages{
	i18n.EN: {
		ErrAgentUpdateFailed:    "Agent update could not be started",
		ErrUpdateNotFound:       "Update not found",
		ErrUpdateListFailed:     "Failed to list updates",
		ErrUpdateCreateFailed:   "Failed to create update",
		ErrUpdateRemoveFailed:   "Failed to remove update",
		ErrUpdateNameRequired:   "Update name is required",
		MsgAgentUpdateTriggered: "Agent update sweep finished",
	},
	i18n.NL: {
		ErrAgentUpdateFailed:    "Agent-update kon niet worden gestart",
		ErrUpdateNotFound:       "Update niet gevonden",
		ErrUpdateListFailed:     "Kan updates niet ophalen",
		ErrUpdateCreateFailed:   "Kan update niet aanmaken",
		ErrUpdateRemoveFailed:   "Kan update niet verwijderen",
		ErrUpdateNameRequired:   "Updatenaam is vereist",
		MsgAgentUpdateTriggered: "Agent-updateronde afgerond",
	},
	i18n.DE: {
		ErrAgentUpdateFailed:    "Agent-Aktualisierung konnte nicht gestartet werden",
		ErrUpdateNotFound:       "Update nicht gefunden",
		ErrUpdateListFailed:     "Updates konnten nicht aufgelistet werden",
		ErrUpdateCreateFailed:   "Update konnte nicht erstellt werden",
		ErrUpdateRemoveFailed:   "Update konnte nicht entfernt werden",
		ErrUpdateNameRequired:   "Update-Name ist erforderlich",
		MsgAgentUpdateTriggered: "Agent-Aktualisierungslauf abgeschlossen",
	},
	i18n.ES: {
		ErrAgentUpdateFailed:    "No se pudo iniciar la actualización del agente",
		ErrUpdateNotFound:       "Actualización no encontrada",
		ErrUpdateListFailed:     "No se pudieron enumerar las actualizaciones",
		ErrUpdateCreateFailed:   "No se pudo crear la actualización",
		ErrUpdateRemoveFailed:   "No se pudo eliminar la actualización",
		ErrUpdateNameRequired:   "El nombre de la actualización es obligatorio.",
		MsgAgentUpdateTriggered: "Ronda de actualización de agentes finalizada",
	},
	i18n.FR: {
		ErrAgentUpdateFailed:    "La mise à jour de l'agent n'a pas pu démarrer",
		ErrUpdateNotFound:       "Mise à jour introuvable",
		ErrUpdateListFailed:     "Échec de la liste des mises à jour",
		ErrUpdateCreateFailed:   "Échec de la création de la mise à jour",
		ErrUpdateRemoveFailed:   "Échec de la suppression de la mise à jour",
		ErrUpdateNameRequired:   "Le nom de la mise à jour est requis",
		MsgAgentUpdateTriggered: "Cycle de mise à jour des agents terminé",
	},
	i18n.PT: {
		ErrAgentUpdateFailed:    "Não foi possível iniciar a atualização do agente",
		ErrUpdateNotFound:       "Atualização não encontrada",
		ErrUpdateListFailed:     "Falha ao listar atualizações",
		ErrUpdateCreateFailed:   "Falha ao criar atualização",
		ErrUpdateRemoveFailed:   "Falha ao remover a atualização",
		ErrUpdateNameRequired:   "O nome da atualização é obrigatório",
		MsgAgentUpdateTriggered: "Ciclo de atualização de agentes concluído",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("updates", updatesBaseMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
