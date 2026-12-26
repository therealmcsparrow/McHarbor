// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this module returns.
const (
	// ErrAvailabilityEnvRequired refuses a read with no ?env=, since every span belongs to one.
	ErrAvailabilityEnvRequired i18n.MsgCode = "err.availability.env_required"
	// ErrAvailabilitySubjectType refuses a subject type no source records.
	ErrAvailabilitySubjectType i18n.MsgCode = "err.availability.subject_type"
	// ErrAvailabilitySubjectRequired refuses an uptime or timeline read with no subject id.
	ErrAvailabilitySubjectRequired i18n.MsgCode = "err.availability.subject_required"
	// ErrAvailabilityWindow refuses a window that is unparseable, inverted or too long.
	ErrAvailabilityWindow i18n.MsgCode = "err.availability.window"
	// ErrAvailabilityReadFailed reports a failed history read.
	ErrAvailabilityReadFailed i18n.MsgCode = "err.availability.read_failed"
	// ErrAvailabilityRetention refuses a retention outside 7 to 730 days.
	ErrAvailabilityRetention i18n.MsgCode = "err.availability.retention"
	// ErrAvailabilitySettingsFailed reports a settings write that did not land.
	ErrAvailabilitySettingsFailed i18n.MsgCode = "err.availability.settings_failed"
	// MsgAvailabilitySettingsSaved confirms a saved retention.
	MsgAvailabilitySettingsSaved i18n.MsgCode = "msg.availability.settings_saved"
	// ErrAvailabilityTarget refuses a target that is no percentage, or a write naming neither figure.
	ErrAvailabilityTarget i18n.MsgCode = "err.availability.target"
	// ErrAvailabilityTargetFailed reports a target write that did not land.
	ErrAvailabilityTargetFailed i18n.MsgCode = "err.availability.target_failed"
	// ErrAvailabilityTargetMissing answers a removal where no target is set.
	ErrAvailabilityTargetMissing i18n.MsgCode = "err.availability.target_missing"
	// MsgAvailabilityTargetSaved confirms a saved target.
	MsgAvailabilityTargetSaved i18n.MsgCode = "msg.availability.target_saved"
	// MsgAvailabilityTargetRemoved confirms a removed target.
	MsgAvailabilityTargetRemoved i18n.MsgCode = "msg.availability.target_removed"
)

// availabilityMessages holds the six translations of every code above.
var availabilityMessages = i18n.Messages{
	i18n.EN: {
		ErrAvailabilityEnvRequired:     "Choose an environment to read availability for",
		ErrAvailabilitySubjectType:     "This subject type has no availability history",
		ErrAvailabilitySubjectRequired: "Name the subject to read availability for",
		ErrAvailabilityWindow:          "The time window is invalid or longer than a year",
		ErrAvailabilityReadFailed:      "Could not read the availability history",
		ErrAvailabilityRetention:       "Availability retention must be between 7 and 730 days",
		ErrAvailabilitySettingsFailed:  "Could not save the availability settings",
		MsgAvailabilitySettingsSaved:   "Availability settings saved",
		ErrAvailabilityTarget:          "A target is a percentage above 0 and up to 100; set at least one",
		ErrAvailabilityTargetFailed:    "Could not save the SLA target",
		ErrAvailabilityTargetMissing:   "No SLA target is set here",
		MsgAvailabilityTargetSaved:     "SLA target saved",
		MsgAvailabilityTargetRemoved:   "SLA target removed",
	},
	i18n.NL: {
		ErrAvailabilityEnvRequired:     "Kies een omgeving om de beschikbaarheid van te lezen",
		ErrAvailabilitySubjectType:     "Voor dit type onderwerp is geen beschikbaarheidsgeschiedenis",
		ErrAvailabilitySubjectRequired: "Geef het onderwerp op waarvan je de beschikbaarheid wilt lezen",
		ErrAvailabilityWindow:          "Het tijdvenster is ongeldig of langer dan een jaar",
		ErrAvailabilityReadFailed:      "De beschikbaarheidsgeschiedenis kon niet worden gelezen",
		ErrAvailabilityRetention:       "De bewaartermijn voor beschikbaarheid moet tussen 7 en 730 dagen liggen",
		ErrAvailabilitySettingsFailed:  "De beschikbaarheidsinstellingen konden niet worden opgeslagen",
		MsgAvailabilitySettingsSaved:   "Beschikbaarheidsinstellingen opgeslagen",
		ErrAvailabilityTarget:          "Een doel is een percentage boven 0 en tot en met 100; stel er minstens één in",
		ErrAvailabilityTargetFailed:    "Het SLA-doel kon niet worden opgeslagen",
		ErrAvailabilityTargetMissing:   "Hier is geen SLA-doel ingesteld",
		MsgAvailabilityTargetSaved:     "SLA-doel opgeslagen",
		MsgAvailabilityTargetRemoved:   "SLA-doel verwijderd",
	},
	i18n.DE: {
		ErrAvailabilityEnvRequired:     "Wählen Sie eine Umgebung, deren Verfügbarkeit gelesen werden soll",
		ErrAvailabilitySubjectType:     "Für diesen Objekttyp gibt es keinen Verfügbarkeitsverlauf",
		ErrAvailabilitySubjectRequired: "Geben Sie das Objekt an, dessen Verfügbarkeit gelesen werden soll",
		ErrAvailabilityWindow:          "Das Zeitfenster ist ungültig oder länger als ein Jahr",
		ErrAvailabilityReadFailed:      "Der Verfügbarkeitsverlauf konnte nicht gelesen werden",
		ErrAvailabilityRetention:       "Die Aufbewahrung der Verfügbarkeit muss zwischen 7 und 730 Tagen liegen",
		ErrAvailabilitySettingsFailed:  "Die Verfügbarkeitseinstellungen konnten nicht gespeichert werden",
		MsgAvailabilitySettingsSaved:   "Verfügbarkeitseinstellungen gespeichert",
		ErrAvailabilityTarget:          "Ein Ziel ist ein Prozentwert über 0 und bis 100; legen Sie mindestens eines fest",
		ErrAvailabilityTargetFailed:    "Das SLA-Ziel konnte nicht gespeichert werden",
		ErrAvailabilityTargetMissing:   "Hier ist kein SLA-Ziel festgelegt",
		MsgAvailabilityTargetSaved:     "SLA-Ziel gespeichert",
		MsgAvailabilityTargetRemoved:   "SLA-Ziel entfernt",
	},
	i18n.ES: {
		ErrAvailabilityEnvRequired:     "Elija un entorno del que leer la disponibilidad",
		ErrAvailabilitySubjectType:     "Este tipo de sujeto no tiene historial de disponibilidad",
		ErrAvailabilitySubjectRequired: "Indique el sujeto del que leer la disponibilidad",
		ErrAvailabilityWindow:          "El intervalo de tiempo no es válido o supera un año",
		ErrAvailabilityReadFailed:      "No se pudo leer el historial de disponibilidad",
		ErrAvailabilityRetention:       "La retención de disponibilidad debe estar entre 7 y 730 días",
		ErrAvailabilitySettingsFailed:  "No se pudo guardar la configuración de disponibilidad",
		MsgAvailabilitySettingsSaved:   "Configuración de disponibilidad guardada",
		ErrAvailabilityTarget:          "Un objetivo es un porcentaje mayor que 0 y hasta 100; defina al menos uno",
		ErrAvailabilityTargetFailed:    "No se pudo guardar el objetivo de SLA",
		ErrAvailabilityTargetMissing:   "Aquí no hay ningún objetivo de SLA",
		MsgAvailabilityTargetSaved:     "Objetivo de SLA guardado",
		MsgAvailabilityTargetRemoved:   "Objetivo de SLA eliminado",
	},
	i18n.FR: {
		ErrAvailabilityEnvRequired:     "Choisissez un environnement dont lire la disponibilité",
		ErrAvailabilitySubjectType:     "Ce type de sujet n'a pas d'historique de disponibilité",
		ErrAvailabilitySubjectRequired: "Indiquez le sujet dont lire la disponibilité",
		ErrAvailabilityWindow:          "La période est invalide ou dépasse un an",
		ErrAvailabilityReadFailed:      "Impossible de lire l'historique de disponibilité",
		ErrAvailabilityRetention:       "La conservation de la disponibilité doit être comprise entre 7 et 730 jours",
		ErrAvailabilitySettingsFailed:  "Impossible d'enregistrer les paramètres de disponibilité",
		MsgAvailabilitySettingsSaved:   "Paramètres de disponibilité enregistrés",
		ErrAvailabilityTarget:          "Un objectif est un pourcentage supérieur à 0 et jusqu'à 100 ; définissez-en au moins un",
		ErrAvailabilityTargetFailed:    "Impossible d'enregistrer l'objectif de SLA",
		ErrAvailabilityTargetMissing:   "Aucun objectif de SLA n'est défini ici",
		MsgAvailabilityTargetSaved:     "Objectif de SLA enregistré",
		MsgAvailabilityTargetRemoved:   "Objectif de SLA supprimé",
	},
	i18n.PT: {
		ErrAvailabilityEnvRequired:     "Escolha um ambiente para ler a disponibilidade",
		ErrAvailabilitySubjectType:     "Este tipo de sujeito não tem histórico de disponibilidade",
		ErrAvailabilitySubjectRequired: "Indique o sujeito para ler a disponibilidade",
		ErrAvailabilityWindow:          "O intervalo de tempo é inválido ou superior a um ano",
		ErrAvailabilityReadFailed:      "Não foi possível ler o histórico de disponibilidade",
		ErrAvailabilityRetention:       "A retenção de disponibilidade deve estar entre 7 e 730 dias",
		ErrAvailabilitySettingsFailed:  "Não foi possível guardar as definições de disponibilidade",
		MsgAvailabilitySettingsSaved:   "Definições de disponibilidade guardadas",
		ErrAvailabilityTarget:          "Uma meta é uma porcentagem acima de 0 e até 100; defina pelo menos uma",
		ErrAvailabilityTargetFailed:    "Não foi possível salvar a meta de SLA",
		ErrAvailabilityTargetMissing:   "Nenhuma meta de SLA está definida aqui",
		MsgAvailabilityTargetSaved:     "Meta de SLA salva",
		MsgAvailabilityTargetRemoved:   "Meta de SLA removida",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("availability", availabilityMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
