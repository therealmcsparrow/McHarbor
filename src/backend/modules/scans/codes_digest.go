// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Scan digest codes: the scheduled summary an operator configures.
const (
	ErrDigestFailed           i18n.MsgCode = "err.scan_digest.failed"
	ErrDigestNotFound         i18n.MsgCode = "err.scan_digest.not_found"
	ErrDigestNameRequired     i18n.MsgCode = "err.scan_digest.name_required"
	ErrDigestCronInvalid      i18n.MsgCode = "err.scan_digest.cron_invalid"
	ErrDigestIntervalTooShort i18n.MsgCode = "err.scan_digest.interval_too_short"
	ErrDigestSeverityInvalid  i18n.MsgCode = "err.scan_digest.severity_invalid"
	ErrDigestChannelRequired  i18n.MsgCode = "err.scan_digest.channel_required"
	ErrDigestChannelUnknown   i18n.MsgCode = "err.scan_digest.channel_unknown"
	ErrDigestEnvUnknown       i18n.MsgCode = "err.scan_digest.environment_unknown"
	ErrDigestContentRequired  i18n.MsgCode = "err.scan_digest.content_required"
	ErrDigestTopNInvalid      i18n.MsgCode = "err.scan_digest.top_n_invalid"
	MsgDigestDeleted          i18n.MsgCode = "msg.scan_digest.deleted"
	// MsgDigestMore closes a digest message that had to leave findings out; its %d is how many.
	MsgDigestMore i18n.MsgCode = "msg.scan_digest.more"
	// ErrDigestScopeForbidden refuses a digest that covers an environment its author may not read scans in.
	ErrDigestScopeForbidden i18n.MsgCode = "err.scan_digest.scope_forbidden"
)

// digestMessages holds the six translations of the codes above.
var digestMessages = i18n.Messages{
	i18n.EN: {
		ErrDigestFailed:           "The scan digest could not be processed",
		ErrDigestNotFound:         "Scan digest not found",
		ErrDigestNameRequired:     "A scan digest needs a name of at most 120 characters",
		ErrDigestCronInvalid:      "The schedule is not a valid five-field cron expression",
		ErrDigestIntervalTooShort: "A scan digest must run at most once every 15 minutes",
		ErrDigestSeverityInvalid:  "The severity floor must be critical, high, medium or low",
		ErrDigestChannelRequired:  "Choose at least one notification channel",
		ErrDigestChannelUnknown:   "One of the chosen notification channels does not exist",
		ErrDigestEnvUnknown:       "One of the chosen environments does not exist",
		ErrDigestContentRequired:  "Switch on at least one section of the digest",
		ErrDigestTopNInvalid:      "The number of top images must be between 1 and 100",
		MsgDigestDeleted:          "Scan digest deleted",
		MsgDigestMore:             "…and %d more findings in McHarbor",
		ErrDigestScopeForbidden:   "You need scans.view on every environment a digest covers, or globally for all environments",
	},
	i18n.NL: {
		ErrDigestFailed:           "De scansamenvatting kon niet worden verwerkt",
		ErrDigestNotFound:         "Scansamenvatting niet gevonden",
		ErrDigestNameRequired:     "Een scansamenvatting heeft een naam van hooguit 120 tekens nodig",
		ErrDigestCronInvalid:      "Het schema is geen geldige cron-expressie met vijf velden",
		ErrDigestIntervalTooShort: "Een scansamenvatting mag hooguit elke 15 minuten draaien",
		ErrDigestSeverityInvalid:  "De ernstdrempel moet critical, high, medium of low zijn",
		ErrDigestChannelRequired:  "Kies minstens één meldingskanaal",
		ErrDigestChannelUnknown:   "Een van de gekozen meldingskanalen bestaat niet",
		ErrDigestEnvUnknown:       "Een van de gekozen omgevingen bestaat niet",
		ErrDigestContentRequired:  "Zet minstens één onderdeel van de samenvatting aan",
		ErrDigestTopNInvalid:      "Het aantal topimages moet tussen 1 en 100 liggen",
		MsgDigestDeleted:          "Scansamenvatting verwijderd",
		MsgDigestMore:             "…en nog %d bevindingen in McHarbor",
		ErrDigestScopeForbidden:   "Je hebt scans.view nodig voor elke omgeving die een samenvatting dekt, of globaal voor alle omgevingen",
	},
	i18n.DE: {
		ErrDigestFailed:           "Die Scan-Zusammenfassung konnte nicht verarbeitet werden",
		ErrDigestNotFound:         "Scan-Zusammenfassung nicht gefunden",
		ErrDigestNameRequired:     "Eine Scan-Zusammenfassung braucht einen Namen mit höchstens 120 Zeichen",
		ErrDigestCronInvalid:      "Der Zeitplan ist kein gültiger Cron-Ausdruck mit fünf Feldern",
		ErrDigestIntervalTooShort: "Eine Scan-Zusammenfassung darf höchstens alle 15 Minuten laufen",
		ErrDigestSeverityInvalid:  "Die Schweregrad-Untergrenze muss critical, high, medium oder low sein",
		ErrDigestChannelRequired:  "Wählen Sie mindestens einen Benachrichtigungskanal",
		ErrDigestChannelUnknown:   "Einer der gewählten Benachrichtigungskanäle existiert nicht",
		ErrDigestEnvUnknown:       "Eine der gewählten Umgebungen existiert nicht",
		ErrDigestContentRequired:  "Aktivieren Sie mindestens einen Abschnitt der Zusammenfassung",
		ErrDigestTopNInvalid:      "Die Anzahl der Top-Images muss zwischen 1 und 100 liegen",
		MsgDigestDeleted:          "Scan-Zusammenfassung gelöscht",
		MsgDigestMore:             "…und %d weitere Ergebnisse in McHarbor",
		ErrDigestScopeForbidden:   "Sie benötigen scans.view für jede Umgebung, die eine Zusammenfassung abdeckt, oder global für alle Umgebungen",
	},
	i18n.ES: {
		ErrDigestFailed:           "No se pudo procesar el resumen de escaneos",
		ErrDigestNotFound:         "Resumen de escaneos no encontrado",
		ErrDigestNameRequired:     "Un resumen de escaneos necesita un nombre de 120 caracteres como máximo",
		ErrDigestCronInvalid:      "La programación no es una expresión cron válida de cinco campos",
		ErrDigestIntervalTooShort: "Un resumen de escaneos debe ejecutarse como máximo cada 15 minutos",
		ErrDigestSeverityInvalid:  "El umbral de gravedad debe ser critical, high, medium o low",
		ErrDigestChannelRequired:  "Elija al menos un canal de notificación",
		ErrDigestChannelUnknown:   "Uno de los canales de notificación elegidos no existe",
		ErrDigestEnvUnknown:       "Uno de los entornos elegidos no existe",
		ErrDigestContentRequired:  "Active al menos una sección del resumen",
		ErrDigestTopNInvalid:      "El número de imágenes principales debe estar entre 1 y 100",
		MsgDigestDeleted:          "Resumen de escaneos eliminado",
		MsgDigestMore:             "…y %d hallazgos más en McHarbor",
		ErrDigestScopeForbidden:   "Necesitas scans.view en cada entorno que cubre un resumen, o de forma global para todos los entornos",
	},
	i18n.FR: {
		ErrDigestFailed:           "Le résumé des analyses n'a pas pu être traité",
		ErrDigestNotFound:         "Résumé des analyses introuvable",
		ErrDigestNameRequired:     "Un résumé des analyses a besoin d'un nom de 120 caractères au plus",
		ErrDigestCronInvalid:      "La planification n'est pas une expression cron valide à cinq champs",
		ErrDigestIntervalTooShort: "Un résumé des analyses ne peut s'exécuter qu'une fois toutes les 15 minutes au plus",
		ErrDigestSeverityInvalid:  "Le seuil de gravité doit être critical, high, medium ou low",
		ErrDigestChannelRequired:  "Choisissez au moins un canal de notification",
		ErrDigestChannelUnknown:   "L'un des canaux de notification choisis n'existe pas",
		ErrDigestEnvUnknown:       "L'un des environnements choisis n'existe pas",
		ErrDigestContentRequired:  "Activez au moins une section du résumé",
		ErrDigestTopNInvalid:      "Le nombre d'images principales doit être compris entre 1 et 100",
		MsgDigestDeleted:          "Résumé des analyses supprimé",
		MsgDigestMore:             "…et %d autres résultats dans McHarbor",
		ErrDigestScopeForbidden:   "Vous avez besoin de scans.view sur chaque environnement couvert par un résumé, ou en global pour tous les environnements",
	},
	i18n.PT: {
		ErrDigestFailed:           "Não foi possível processar o resumo de análises",
		ErrDigestNotFound:         "Resumo de análises não encontrado",
		ErrDigestNameRequired:     "Um resumo de análises precisa de um nome com no máximo 120 caracteres",
		ErrDigestCronInvalid:      "O agendamento não é uma expressão cron válida de cinco campos",
		ErrDigestIntervalTooShort: "Um resumo de análises deve correr no máximo a cada 15 minutos",
		ErrDigestSeverityInvalid:  "O limite de gravidade deve ser critical, high, medium ou low",
		ErrDigestChannelRequired:  "Escolha pelo menos um canal de notificação",
		ErrDigestChannelUnknown:   "Um dos canais de notificação escolhidos não existe",
		ErrDigestEnvUnknown:       "Um dos ambientes escolhidos não existe",
		ErrDigestContentRequired:  "Ative pelo menos uma secção do resumo",
		ErrDigestTopNInvalid:      "O número de imagens principais deve estar entre 1 e 100",
		MsgDigestDeleted:          "Resumo de análises eliminado",
		MsgDigestMore:             "…e mais %d resultados no McHarbor",
		ErrDigestScopeForbidden:   "Precisa de scans.view em cada ambiente que um resumo abrange, ou globalmente para todos os ambientes",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("scans", digestMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
