// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrAlertListFailed          i18n.MsgCode = "err.alert.list_failed"
	ErrAlertNotFound            i18n.MsgCode = "err.alert.not_found"
	ErrAlertCreateFailed        i18n.MsgCode = "err.alert.create_failed"
	ErrAlertUpdateFailed        i18n.MsgCode = "err.alert.update_failed"
	ErrAlertRemoveFailed        i18n.MsgCode = "err.alert.remove_failed"
	ErrAlertNameRequired        i18n.MsgCode = "err.alert.name_required"
	ErrAlertTypeRequired        i18n.MsgCode = "err.alert.type_required"
	ErrAlertDestinationRequired i18n.MsgCode = "err.alert.destination_required"
	ErrAlertConditionUnknown    i18n.MsgCode = "err.alert.condition_unknown"
	ErrAlertConditionInvalid    i18n.MsgCode = "err.alert.condition_invalid"
	ErrAlertTestFailed          i18n.MsgCode = "err.alert.test_failed"
	ErrAlertEventListFailed     i18n.MsgCode = "err.alert.event_list_failed"
)

// alertsMessages holds the six translations of every code above.
var alertsMessages = i18n.Messages{
	i18n.EN: {
		ErrAlertListFailed:          "Failed to list alerts",
		ErrAlertNotFound:            "Alert not found",
		ErrAlertCreateFailed:        "Failed to create alert",
		ErrAlertUpdateFailed:        "Failed to update alert",
		ErrAlertRemoveFailed:        "Failed to remove alert",
		ErrAlertNameRequired:        "Alert name is required",
		ErrAlertTypeRequired:        "Alert type is required",
		ErrAlertDestinationRequired: "Choose at least one alert destination",
		ErrAlertConditionUnknown:    "Unknown alert condition",
		ErrAlertConditionInvalid:    "Invalid alert condition",
		ErrAlertTestFailed:          "The alert test failed",
		ErrAlertEventListFailed:     "Failed to list alert events",
	},
	i18n.NL: {
		ErrAlertListFailed:          "Kan waarschuwingen niet ophalen",
		ErrAlertNotFound:            "Waarschuwing niet gevonden",
		ErrAlertCreateFailed:        "Kan waarschuwing niet aanmaken",
		ErrAlertUpdateFailed:        "Kan waarschuwing niet bijwerken",
		ErrAlertRemoveFailed:        "Kan waarschuwing niet verwijderen",
		ErrAlertNameRequired:        "Waarschuwingsnaam is vereist",
		ErrAlertTypeRequired:        "Waarschuwingstype is vereist",
		ErrAlertDestinationRequired: "Kies minimaal een waarschuwingbestemming",
		ErrAlertConditionUnknown:    "Onbekende waarschuwingsvoorwaarde",
		ErrAlertConditionInvalid:    "Ongeldige waarschuwingsvoorwaarde",
		ErrAlertTestFailed:          "Waarschuwingstest mislukt",
		ErrAlertEventListFailed:     "Ophalen van waarschuwingsgebeurtenissen mislukt",
	},
	i18n.DE: {
		ErrAlertListFailed:          "Warnungen konnten nicht aufgelistet werden",
		ErrAlertNotFound:            "Warnung nicht gefunden",
		ErrAlertCreateFailed:        "Warnung konnte nicht erstellt werden",
		ErrAlertUpdateFailed:        "Warnung konnte nicht aktualisiert werden",
		ErrAlertRemoveFailed:        "Warnung konnte nicht entfernt werden",
		ErrAlertNameRequired:        "Warnungsname ist erforderlich",
		ErrAlertTypeRequired:        "Warnungstyp ist erforderlich",
		ErrAlertDestinationRequired: "Wählen Sie mindestens ein Warnungsziel aus",
		ErrAlertConditionUnknown:    "Unbekannte Alarmbedingung",
		ErrAlertConditionInvalid:    "Ungültige Alarmbedingung",
		ErrAlertTestFailed:          "Alarmtest fehlgeschlagen",
		ErrAlertEventListFailed:     "Abrufen der Alarmereignisse fehlgeschlagen",
	},
	i18n.ES: {
		ErrAlertListFailed:          "No se pudieron enumerar las alertas",
		ErrAlertNotFound:            "Alerta no encontrada",
		ErrAlertCreateFailed:        "No se pudo crear la alerta",
		ErrAlertUpdateFailed:        "No se pudo actualizar la alerta",
		ErrAlertRemoveFailed:        "No se pudo eliminar la alerta",
		ErrAlertNameRequired:        "El nombre de la alerta es obligatorio.",
		ErrAlertTypeRequired:        "Se requiere tipo de alerta",
		ErrAlertDestinationRequired: "Elija al menos un destino de alerta",
		ErrAlertConditionUnknown:    "Condición de alerta desconocida",
		ErrAlertConditionInvalid:    "Condición de alerta no válida",
		ErrAlertTestFailed:          "La prueba de alerta falló",
		ErrAlertEventListFailed:     "No se pudieron listar los eventos de alerta",
	},
	i18n.FR: {
		ErrAlertListFailed:          "Échec de la liste des alertes",
		ErrAlertNotFound:            "Alerte introuvable",
		ErrAlertCreateFailed:        "Échec de la création de l'alerte",
		ErrAlertUpdateFailed:        "Échec de la mise à jour de l'alerte",
		ErrAlertRemoveFailed:        "Échec de la suppression de l'alerte",
		ErrAlertNameRequired:        "Le nom de l'alerte est obligatoire",
		ErrAlertTypeRequired:        "Le type d'alerte est requis",
		ErrAlertDestinationRequired: "Choisissez au moins une destination d'alerte",
		ErrAlertConditionUnknown:    "Condition d'alerte inconnue",
		ErrAlertConditionInvalid:    "Condition d'alerte invalide",
		ErrAlertTestFailed:          "Le test d'alerte a échoué",
		ErrAlertEventListFailed:     "Échec du listage des événements d'alerte",
	},
	i18n.PT: {
		ErrAlertListFailed:          "Falha ao listar alertas",
		ErrAlertNotFound:            "Alerta não encontrado",
		ErrAlertCreateFailed:        "Falha ao criar alerta",
		ErrAlertUpdateFailed:        "Falha ao atualizar o alerta",
		ErrAlertRemoveFailed:        "Falha ao remover alerta",
		ErrAlertNameRequired:        "O nome do alerta é obrigatório",
		ErrAlertTypeRequired:        "O tipo de alerta é obrigatório",
		ErrAlertDestinationRequired: "Escolha pelo menos um destino de alerta",
		ErrAlertConditionUnknown:    "Condição de alerta desconhecida",
		ErrAlertConditionInvalid:    "Condição de alerta inválida",
		ErrAlertTestFailed:          "O teste de alerta falhou",
		ErrAlertEventListFailed:     "Falha ao listar os eventos de alerta",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("alerts", alertsMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
