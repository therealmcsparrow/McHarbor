// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package audit

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrAuditForwarderListFailed    i18n.MsgCode = "err.audit.forwarder_list_failed"
	ErrAuditForwarderSaveFailed    i18n.MsgCode = "err.audit.forwarder_save_failed"
	ErrAuditForwarderTestFailed    i18n.MsgCode = "err.audit.forwarder_test_failed"
	ErrAuditForwarderHistoryFailed i18n.MsgCode = "err.audit.forwarder_history_failed"
	ErrAuditForwarderUnknown       i18n.MsgCode = "err.audit.forwarder_unknown"
	ErrAuditForwarderTypeRequired  i18n.MsgCode = "err.audit.forwarder_type_required"
	ErrAuditForwarderDeleteFailed  i18n.MsgCode = "err.audit.forwarder_delete_failed"
	ErrAuditForwarderNotConfigured i18n.MsgCode = "err.audit.forwarder_not_configured"
	ErrAuditForwarderFieldRequired i18n.MsgCode = "err.audit.forwarder_field_required"
	ErrAuditForwarderNameRequired  i18n.MsgCode = "err.audit.forwarder_name_required"
	ErrAuditForwarderCreateFailed  i18n.MsgCode = "err.audit.forwarder_create_failed"
	MsgAuditForwarderSaved         i18n.MsgCode = "msg.audit.forwarder_saved"
	MsgAuditForwarderTested        i18n.MsgCode = "msg.audit.forwarder_tested"
	MsgAuditForwarderDeleted       i18n.MsgCode = "msg.audit.forwarder_deleted"
)

// auditMessages holds the six translations of every code above.
var auditMessages = i18n.Messages{
	i18n.EN: {
		ErrAuditForwarderListFailed:    "Failed to list log forwarders",
		ErrAuditForwarderSaveFailed:    "Failed to save the log forwarder",
		ErrAuditForwarderTestFailed:    "The log forwarder test failed",
		ErrAuditForwarderHistoryFailed: "Failed to load the log forwarder history",
		ErrAuditForwarderUnknown:       "Unknown log forwarder",
		ErrAuditForwarderTypeRequired:  "A log forwarder type is required",
		ErrAuditForwarderDeleteFailed:  "Failed to delete the log forwarder",
		ErrAuditForwarderNotConfigured: "The log forwarder is not configured",
		ErrAuditForwarderFieldRequired: "A required log forwarder field is missing",
		ErrAuditForwarderNameRequired:  "A log forwarder name is required",
		ErrAuditForwarderCreateFailed:  "Failed to create the log forwarder",
		MsgAuditForwarderSaved:         "Log forwarder saved",
		MsgAuditForwarderTested:        "Log forwarder tested",
		MsgAuditForwarderDeleted:       "Log forwarder deleted",
	},
	i18n.NL: {
		ErrAuditForwarderListFailed:    "Ophalen van logdoorstuurders mislukt",
		ErrAuditForwarderSaveFailed:    "Opslaan van de logdoorstuurder mislukt",
		ErrAuditForwarderTestFailed:    "Test van de logdoorstuurder mislukt",
		ErrAuditForwarderHistoryFailed: "Laden van de geschiedenis van de logdoorstuurder mislukt",
		ErrAuditForwarderUnknown:       "Onbekende logdoorstuurder",
		ErrAuditForwarderTypeRequired:  "Een type voor de logdoorstuurder is verplicht",
		ErrAuditForwarderDeleteFailed:  "Verwijderen van de logdoorstuurder mislukt",
		ErrAuditForwarderNotConfigured: "De logdoorstuurder is niet geconfigureerd",
		ErrAuditForwarderFieldRequired: "Een verplicht veld van de logdoorstuurder ontbreekt",
		ErrAuditForwarderNameRequired:  "Een naam voor de logdoorstuurder is verplicht",
		ErrAuditForwarderCreateFailed:  "Aanmaken van de logdoorstuurder mislukt",
		MsgAuditForwarderSaved:         "Logdoorstuurder opgeslagen",
		MsgAuditForwarderTested:        "Logdoorstuurder getest",
		MsgAuditForwarderDeleted:       "Logdoorstuurder verwijderd",
	},
	i18n.DE: {
		ErrAuditForwarderListFailed:    "Abrufen der Log-Weiterleitungen fehlgeschlagen",
		ErrAuditForwarderSaveFailed:    "Speichern der Log-Weiterleitung fehlgeschlagen",
		ErrAuditForwarderTestFailed:    "Test der Log-Weiterleitung fehlgeschlagen",
		ErrAuditForwarderHistoryFailed: "Laden des Verlaufs der Log-Weiterleitung fehlgeschlagen",
		ErrAuditForwarderUnknown:       "Unbekannte Log-Weiterleitung",
		ErrAuditForwarderTypeRequired:  "Ein Typ für die Log-Weiterleitung ist erforderlich",
		ErrAuditForwarderDeleteFailed:  "Löschen der Log-Weiterleitung fehlgeschlagen",
		ErrAuditForwarderNotConfigured: "Die Log-Weiterleitung ist nicht konfiguriert",
		ErrAuditForwarderFieldRequired: "Ein erforderliches Feld der Log-Weiterleitung fehlt",
		ErrAuditForwarderNameRequired:  "Ein Name für die Log-Weiterleitung ist erforderlich",
		ErrAuditForwarderCreateFailed:  "Erstellen der Log-Weiterleitung fehlgeschlagen",
		MsgAuditForwarderSaved:         "Log-Weiterleitung gespeichert",
		MsgAuditForwarderTested:        "Log-Weiterleitung getestet",
		MsgAuditForwarderDeleted:       "Log-Weiterleitung gelöscht",
	},
	i18n.ES: {
		ErrAuditForwarderListFailed:    "No se pudieron listar los reenviadores de registros",
		ErrAuditForwarderSaveFailed:    "No se pudo guardar el reenviador de registros",
		ErrAuditForwarderTestFailed:    "La prueba del reenviador de registros falló",
		ErrAuditForwarderHistoryFailed: "No se pudo cargar el historial del reenviador de registros",
		ErrAuditForwarderUnknown:       "Reenviador de registros desconocido",
		ErrAuditForwarderTypeRequired:  "Se requiere un tipo de reenviador de registros",
		ErrAuditForwarderDeleteFailed:  "No se pudo eliminar el reenviador de registros",
		ErrAuditForwarderNotConfigured: "El reenviador de registros no está configurado",
		ErrAuditForwarderFieldRequired: "Falta un campo obligatorio del reenviador de registros",
		ErrAuditForwarderNameRequired:  "Se requiere un nombre para el reenviador de registros",
		ErrAuditForwarderCreateFailed:  "No se pudo crear el reenviador de registros",
		MsgAuditForwarderSaved:         "Reenviador de registros guardado",
		MsgAuditForwarderTested:        "Reenviador de registros probado",
		MsgAuditForwarderDeleted:       "Reenviador de registros eliminado",
	},
	i18n.FR: {
		ErrAuditForwarderListFailed:    "Échec du listage des transferts de journaux",
		ErrAuditForwarderSaveFailed:    "Échec de l’enregistrement du transfert de journaux",
		ErrAuditForwarderTestFailed:    "Le test du transfert de journaux a échoué",
		ErrAuditForwarderHistoryFailed: "Échec du chargement de l'historique du transfert de journaux",
		ErrAuditForwarderUnknown:       "Transfert de journaux inconnu",
		ErrAuditForwarderTypeRequired:  "Un type de transfert de journaux est obligatoire",
		ErrAuditForwarderDeleteFailed:  "Échec de la suppression du transfert de journaux",
		ErrAuditForwarderNotConfigured: "Le transfert de journaux n'est pas configuré",
		ErrAuditForwarderFieldRequired: "Un champ obligatoire du transfert de journaux est manquant",
		ErrAuditForwarderNameRequired:  "Un nom de transfert de journaux est obligatoire",
		ErrAuditForwarderCreateFailed:  "Échec de la création du transfert de journaux",
		MsgAuditForwarderSaved:         "Transfert de journaux enregistré",
		MsgAuditForwarderTested:        "Transfert de journaux testé",
		MsgAuditForwarderDeleted:       "Transfert de journaux supprimé",
	},
	i18n.PT: {
		ErrAuditForwarderListFailed:    "Falha ao listar os encaminhadores de registos",
		ErrAuditForwarderSaveFailed:    "Falha ao guardar o encaminhador de registos",
		ErrAuditForwarderTestFailed:    "O teste do encaminhador de registos falhou",
		ErrAuditForwarderHistoryFailed: "Falha ao carregar o histórico do encaminhador de registos",
		ErrAuditForwarderUnknown:       "Encaminhador de registos desconhecido",
		ErrAuditForwarderTypeRequired:  "É obrigatório indicar um tipo de encaminhador de registos",
		ErrAuditForwarderDeleteFailed:  "Falha ao eliminar o encaminhador de registos",
		ErrAuditForwarderNotConfigured: "O encaminhador de registos não está configurado",
		ErrAuditForwarderFieldRequired: "Falta um campo obrigatório do encaminhador de registos",
		ErrAuditForwarderNameRequired:  "É obrigatório indicar um nome para o encaminhador de registos",
		ErrAuditForwarderCreateFailed:  "Falha ao criar o encaminhador de registos",
		MsgAuditForwarderSaved:         "Encaminhador de registos guardado",
		MsgAuditForwarderTested:        "Encaminhador de registos testado",
		MsgAuditForwarderDeleted:       "Encaminhador de registos eliminado",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("audit", auditMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
