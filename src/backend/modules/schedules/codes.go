// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package schedules

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrScheduleListFailed     i18n.MsgCode = "err.schedule.list_failed"
	ErrScheduleNotFound       i18n.MsgCode = "err.schedule.not_found"
	ErrScheduleCreateFailed   i18n.MsgCode = "err.schedule.create_failed"
	ErrScheduleUpdateFailed   i18n.MsgCode = "err.schedule.update_failed"
	ErrScheduleRemoveFailed   i18n.MsgCode = "err.schedule.remove_failed"
	ErrScheduleNameRequired   i18n.MsgCode = "err.schedule.name_required"
	ErrScheduleCronRequired   i18n.MsgCode = "err.schedule.cron_required"
	ErrScheduleActionRequired i18n.MsgCode = "err.schedule.action_required"
	ErrScheduleTargetRequired i18n.MsgCode = "err.schedule.target_required"
)

// schedulesMessages holds the six translations of every code above.
var schedulesMessages = i18n.Messages{
	i18n.EN: {
		ErrScheduleListFailed:     "Failed to list schedules",
		ErrScheduleNotFound:       "Schedule not found",
		ErrScheduleCreateFailed:   "Failed to create schedule",
		ErrScheduleUpdateFailed:   "Failed to update schedule",
		ErrScheduleRemoveFailed:   "Failed to remove schedule",
		ErrScheduleNameRequired:   "Schedule name is required",
		ErrScheduleCronRequired:   "Cron expression is required",
		ErrScheduleActionRequired: "Schedule action is required",
		ErrScheduleTargetRequired: "Schedule target is required",
	},
	i18n.NL: {
		ErrScheduleListFailed:     "Kan planningen niet ophalen",
		ErrScheduleNotFound:       "Planning niet gevonden",
		ErrScheduleCreateFailed:   "Kan planning niet aanmaken",
		ErrScheduleUpdateFailed:   "Kan planning niet bijwerken",
		ErrScheduleRemoveFailed:   "Kan planning niet verwijderen",
		ErrScheduleNameRequired:   "Planningsnaam is vereist",
		ErrScheduleCronRequired:   "Cron-expressie is vereist",
		ErrScheduleActionRequired: "Planningsactie is vereist",
		ErrScheduleTargetRequired: "Planningsdoel is vereist",
	},
	i18n.DE: {
		ErrScheduleListFailed:     "Zeitpläne konnten nicht aufgelistet werden",
		ErrScheduleNotFound:       "Zeitplan nicht gefunden",
		ErrScheduleCreateFailed:   "Zeitplan konnte nicht erstellt werden",
		ErrScheduleUpdateFailed:   "Zeitplan konnte nicht aktualisiert werden",
		ErrScheduleRemoveFailed:   "Zeitplan konnte nicht entfernt werden",
		ErrScheduleNameRequired:   "Zeitplanname ist erforderlich",
		ErrScheduleCronRequired:   "Cron-Ausdruck ist erforderlich",
		ErrScheduleActionRequired: "Zeitplan-Aktion ist erforderlich",
		ErrScheduleTargetRequired: "Zeitplan-Ziel ist erforderlich",
	},
	i18n.ES: {
		ErrScheduleListFailed:     "No se han podido enumerar los horarios",
		ErrScheduleNotFound:       "Horario no encontrado",
		ErrScheduleCreateFailed:   "No se pudo crear el horario",
		ErrScheduleUpdateFailed:   "No se pudo actualizar el cronograma",
		ErrScheduleRemoveFailed:   "No se pudo eliminar el cronograma",
		ErrScheduleNameRequired:   "El nombre del horario es obligatorio",
		ErrScheduleCronRequired:   "Se requiere expresión cron",
		ErrScheduleActionRequired: "Se requiere una acción programada",
		ErrScheduleTargetRequired: "Se requiere un objetivo de programación",
	},
	i18n.FR: {
		ErrScheduleListFailed:     "Échec de la liste des plannings",
		ErrScheduleNotFound:       "Horaire introuvable",
		ErrScheduleCreateFailed:   "Échec de la création du planning",
		ErrScheduleUpdateFailed:   "Échec de la mise à jour du calendrier",
		ErrScheduleRemoveFailed:   "Échec de la suppression du planning",
		ErrScheduleNameRequired:   "Le nom de l'horaire est obligatoire",
		ErrScheduleCronRequired:   "L'expression Cron est requise",
		ErrScheduleActionRequired: "Une action planifiée est requise",
		ErrScheduleTargetRequired: "L'objectif de planification est requis",
	},
	i18n.PT: {
		ErrScheduleListFailed:     "Falha ao listar programações",
		ErrScheduleNotFound:       "Agenda não encontrada",
		ErrScheduleCreateFailed:   "Falha ao criar agendamento",
		ErrScheduleUpdateFailed:   "Falha ao atualizar a programação",
		ErrScheduleRemoveFailed:   "Falha ao remover a programação",
		ErrScheduleNameRequired:   "O nome do agendamento é obrigatório",
		ErrScheduleCronRequired:   "A expressão Cron é obrigatória",
		ErrScheduleActionRequired: "É necessária uma ação de agendamento",
		ErrScheduleTargetRequired: "A meta de agendamento é obrigatória",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("schedules", schedulesMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
