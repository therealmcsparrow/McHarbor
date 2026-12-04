// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package maintenance

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Maintenance mode codes: the per-environment flag, its windows and the drain.
const (
	ErrMaintenanceEnvNotFound    i18n.MsgCode = "err.maintenance.env_not_found"
	ErrMaintenanceInvalidUntil   i18n.MsgCode = "err.maintenance.invalid_until"
	ErrMaintenanceInvalidCron    i18n.MsgCode = "err.maintenance.invalid_cron"
	ErrMaintenanceInvalidLength  i18n.MsgCode = "err.maintenance.invalid_duration"
	ErrMaintenanceNotActive      i18n.MsgCode = "err.maintenance.not_active"
	ErrMaintenanceSaveFailed     i18n.MsgCode = "err.maintenance.save_failed"
	ErrMaintenanceWindowNotFound i18n.MsgCode = "err.maintenance.window_not_found"
	ErrMaintenanceDrainFailed    i18n.MsgCode = "err.maintenance.drain_failed"
	ErrMaintenanceReasonTooLong  i18n.MsgCode = "err.maintenance.reason_too_long"
	ErrMaintenanceInvalidRange   i18n.MsgCode = "err.maintenance.invalid_range"
	MsgMaintenanceEnded          i18n.MsgCode = "msg.maintenance.ended"
)

// maintenanceMessages holds the six translations of the codes above.
var maintenanceMessages = i18n.Messages{
	i18n.EN: {
		ErrMaintenanceEnvNotFound:    "That environment was not found",
		ErrMaintenanceInvalidUntil:   "The end time must be a future date and time",
		ErrMaintenanceInvalidCron:    "The schedule is not a valid five-field cron expression",
		ErrMaintenanceInvalidLength:  "The window length must be between 1 and 10080 minutes",
		ErrMaintenanceNotActive:      "This environment is not in maintenance",
		ErrMaintenanceSaveFailed:     "Could not save the maintenance setting",
		ErrMaintenanceWindowNotFound: "That maintenance window was not found",
		ErrMaintenanceDrainFailed:    "The drain could not be run",
		ErrMaintenanceReasonTooLong:  "The reason must be 500 characters or fewer",
		ErrMaintenanceInvalidRange:   "The from and to filters must be RFC 3339 date-times",
		MsgMaintenanceEnded:          "Maintenance ended",
	},
	i18n.NL: {
		ErrMaintenanceEnvNotFound:    "Die omgeving is niet gevonden",
		ErrMaintenanceInvalidUntil:   "De eindtijd moet een datum en tijd in de toekomst zijn",
		ErrMaintenanceInvalidCron:    "De planning is geen geldige cron-expressie met vijf velden",
		ErrMaintenanceInvalidLength:  "De lengte van het venster moet tussen 1 en 10080 minuten liggen",
		ErrMaintenanceNotActive:      "Deze omgeving staat niet in onderhoud",
		ErrMaintenanceSaveFailed:     "De onderhoudsinstelling kon niet worden opgeslagen",
		ErrMaintenanceWindowNotFound: "Dat onderhoudsvenster is niet gevonden",
		ErrMaintenanceDrainFailed:    "Het leegmaken kon niet worden uitgevoerd",
		ErrMaintenanceReasonTooLong:  "De reden mag maximaal 500 tekens bevatten",
		ErrMaintenanceInvalidRange:   "De filters van en tot moeten RFC 3339-datumtijden zijn",
		MsgMaintenanceEnded:          "Onderhoud beëindigd",
	},
	i18n.DE: {
		ErrMaintenanceEnvNotFound:    "Diese Umgebung wurde nicht gefunden",
		ErrMaintenanceInvalidUntil:   "Die Endzeit muss ein Datum und eine Uhrzeit in der Zukunft sein",
		ErrMaintenanceInvalidCron:    "Der Zeitplan ist kein gültiger Cron-Ausdruck mit fünf Feldern",
		ErrMaintenanceInvalidLength:  "Die Länge des Fensters muss zwischen 1 und 10080 Minuten liegen",
		ErrMaintenanceNotActive:      "Diese Umgebung befindet sich nicht in Wartung",
		ErrMaintenanceSaveFailed:     "Die Wartungseinstellung konnte nicht gespeichert werden",
		ErrMaintenanceWindowNotFound: "Dieses Wartungsfenster wurde nicht gefunden",
		ErrMaintenanceDrainFailed:    "Das Entleeren konnte nicht ausgeführt werden",
		ErrMaintenanceReasonTooLong:  "Der Grund darf höchstens 500 Zeichen lang sein",
		ErrMaintenanceInvalidRange:   "Die Filter von und bis müssen RFC-3339-Zeitangaben sein",
		MsgMaintenanceEnded:          "Wartung beendet",
	},
	i18n.ES: {
		ErrMaintenanceEnvNotFound:    "No se encontró ese entorno",
		ErrMaintenanceInvalidUntil:   "La hora de finalización debe ser una fecha y hora futuras",
		ErrMaintenanceInvalidCron:    "La programación no es una expresión cron válida de cinco campos",
		ErrMaintenanceInvalidLength:  "La duración de la ventana debe estar entre 1 y 10080 minutos",
		ErrMaintenanceNotActive:      "Este entorno no está en mantenimiento",
		ErrMaintenanceSaveFailed:     "No se pudo guardar el ajuste de mantenimiento",
		ErrMaintenanceWindowNotFound: "No se encontró esa ventana de mantenimiento",
		ErrMaintenanceDrainFailed:    "No se pudo ejecutar el vaciado",
		ErrMaintenanceReasonTooLong:  "El motivo debe tener 500 caracteres o menos",
		ErrMaintenanceInvalidRange:   "Los filtros desde y hasta deben ser fechas y horas RFC 3339",
		MsgMaintenanceEnded:          "Mantenimiento finalizado",
	},
	i18n.FR: {
		ErrMaintenanceEnvNotFound:    "Cet environnement est introuvable",
		ErrMaintenanceInvalidUntil:   "L'heure de fin doit être une date et une heure futures",
		ErrMaintenanceInvalidCron:    "La planification n'est pas une expression cron valide à cinq champs",
		ErrMaintenanceInvalidLength:  "La durée de la fenêtre doit être comprise entre 1 et 10080 minutes",
		ErrMaintenanceNotActive:      "Cet environnement n'est pas en maintenance",
		ErrMaintenanceSaveFailed:     "Impossible d'enregistrer le réglage de maintenance",
		ErrMaintenanceWindowNotFound: "Cette fenêtre de maintenance est introuvable",
		ErrMaintenanceDrainFailed:    "Le drainage n'a pas pu être exécuté",
		ErrMaintenanceReasonTooLong:  "Le motif doit comporter 500 caractères ou moins",
		ErrMaintenanceInvalidRange:   "Les filtres de début et de fin doivent être des dates RFC 3339",
		MsgMaintenanceEnded:          "Maintenance terminée",
	},
	i18n.PT: {
		ErrMaintenanceEnvNotFound:    "Esse ambiente não foi encontrado",
		ErrMaintenanceInvalidUntil:   "A hora de término deve ser uma data e hora futuras",
		ErrMaintenanceInvalidCron:    "O agendamento não é uma expressão cron válida de cinco campos",
		ErrMaintenanceInvalidLength:  "A duração da janela deve estar entre 1 e 10080 minutos",
		ErrMaintenanceNotActive:      "Este ambiente não está em manutenção",
		ErrMaintenanceSaveFailed:     "Não foi possível guardar a definição de manutenção",
		ErrMaintenanceWindowNotFound: "Essa janela de manutenção não foi encontrada",
		ErrMaintenanceDrainFailed:    "Não foi possível executar o esvaziamento",
		ErrMaintenanceReasonTooLong:  "O motivo deve ter 500 caracteres ou menos",
		ErrMaintenanceInvalidRange:   "Os filtros de início e fim devem ser datas e horas RFC 3339",
		MsgMaintenanceEnded:          "Manutenção terminada",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("maintenance", maintenanceMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
