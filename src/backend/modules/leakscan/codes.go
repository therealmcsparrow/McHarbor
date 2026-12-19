// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package leakscan

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes of the leak scanner.
const (
	ErrLeakscanFailed          i18n.MsgCode = "err.leakscan.failed"
	ErrLeakscanRunning         i18n.MsgCode = "err.leakscan.running"
	ErrLeakscanUnavailable     i18n.MsgCode = "err.leakscan.unavailable"
	ErrLeakscanCronInvalid     i18n.MsgCode = "err.leakscan.cron_invalid"
	ErrLeakscanSourceInvalid   i18n.MsgCode = "err.leakscan.source_invalid"
	ErrLeakscanFindingNotFound i18n.MsgCode = "err.leakscan.finding_not_found"
	ErrLeakscanReasonRequired  i18n.MsgCode = "err.leakscan.reason_required"
	ErrLeakscanStatusInvalid   i18n.MsgCode = "err.leakscan.status_invalid"
	MsgLeakscanAcknowledged    i18n.MsgCode = "msg.leakscan.acknowledged"
	MsgLeakscanSaved           i18n.MsgCode = "msg.leakscan.saved"
)

// messages holds the six translations of every code above.
var messages = i18n.Messages{
	i18n.EN: {
		ErrLeakscanFailed:          "The leak scan request failed",
		ErrLeakscanRunning:         "A leak scan is already running; wait for it to finish",
		ErrLeakscanUnavailable:     "The leak scanner needs the vault's encryption key, which is not loaded",
		ErrLeakscanCronInvalid:     "The schedule is not a valid five-field cron expression",
		ErrLeakscanSourceInvalid:   "Each source names a known kind, an optional existing environment and a byte limit between 0 and 64 MiB",
		ErrLeakscanFindingNotFound: "Finding not found",
		ErrLeakscanReasonRequired:  "Give a reason of at least 10 characters for the acknowledgement",
		ErrLeakscanStatusInvalid:   "The status filter is open, acknowledged or resolved",
		MsgLeakscanAcknowledged:    "Finding acknowledged",
		MsgLeakscanSaved:           "Leak scan settings saved",
	},
	i18n.NL: {
		ErrLeakscanFailed:          "Het lekscanverzoek is mislukt",
		ErrLeakscanRunning:         "Er loopt al een lekscan; wacht tot die klaar is",
		ErrLeakscanUnavailable:     "De lekscanner heeft de versleutelingssleutel van de kluis nodig, en die is niet geladen",
		ErrLeakscanCronInvalid:     "Het schema is geen geldige cron-expressie met vijf velden",
		ErrLeakscanSourceInvalid:   "Elke bron noemt een bekende soort, eventueel een bestaande omgeving en een bytelimiet tussen 0 en 64 MiB",
		ErrLeakscanFindingNotFound: "Bevinding niet gevonden",
		ErrLeakscanReasonRequired:  "Geef voor de bevestiging een reden van minstens 10 tekens",
		ErrLeakscanStatusInvalid:   "Het statusfilter is open, bevestigd of opgelost",
		MsgLeakscanAcknowledged:    "Bevinding bevestigd",
		MsgLeakscanSaved:           "Instellingen van de lekscan opgeslagen",
	},
	i18n.DE: {
		ErrLeakscanFailed:          "Die Leck-Scan-Anfrage ist fehlgeschlagen",
		ErrLeakscanRunning:         "Ein Leck-Scan läuft bereits; warte, bis er fertig ist",
		ErrLeakscanUnavailable:     "Der Leck-Scanner braucht den Verschlüsselungsschlüssel des Tresors, der nicht geladen ist",
		ErrLeakscanCronInvalid:     "Der Zeitplan ist kein gültiger Cron-Ausdruck mit fünf Feldern",
		ErrLeakscanSourceInvalid:   "Jede Quelle nennt eine bekannte Art, optional eine bestehende Umgebung und ein Bytelimit zwischen 0 und 64 MiB",
		ErrLeakscanFindingNotFound: "Befund nicht gefunden",
		ErrLeakscanReasonRequired:  "Gib für die Bestätigung einen Grund mit mindestens 10 Zeichen an",
		ErrLeakscanStatusInvalid:   "Der Statusfilter ist offen, bestätigt oder behoben",
		MsgLeakscanAcknowledged:    "Befund bestätigt",
		MsgLeakscanSaved:           "Einstellungen des Leck-Scans gespeichert",
	},
	i18n.ES: {
		ErrLeakscanFailed:          "La solicitud del análisis de fugas ha fallado",
		ErrLeakscanRunning:         "Ya hay un análisis de fugas en curso; espera a que termine",
		ErrLeakscanUnavailable:     "El analizador de fugas necesita la clave de cifrado de la bóveda, que no está cargada",
		ErrLeakscanCronInvalid:     "La programación no es una expresión cron válida de cinco campos",
		ErrLeakscanSourceInvalid:   "Cada origen indica un tipo conocido, opcionalmente un entorno existente y un límite de bytes entre 0 y 64 MiB",
		ErrLeakscanFindingNotFound: "Hallazgo no encontrado",
		ErrLeakscanReasonRequired:  "Indica un motivo de al menos 10 caracteres para el reconocimiento",
		ErrLeakscanStatusInvalid:   "El filtro de estado es abierto, reconocido o resuelto",
		MsgLeakscanAcknowledged:    "Hallazgo reconocido",
		MsgLeakscanSaved:           "Ajustes del análisis de fugas guardados",
	},
	i18n.FR: {
		ErrLeakscanFailed:          "La requête d'analyse des fuites a échoué",
		ErrLeakscanRunning:         "Une analyse des fuites est déjà en cours ; attendez qu'elle se termine",
		ErrLeakscanUnavailable:     "L'analyseur de fuites a besoin de la clé de chiffrement du coffre, qui n'est pas chargée",
		ErrLeakscanCronInvalid:     "La planification n'est pas une expression cron valide à cinq champs",
		ErrLeakscanSourceInvalid:   "Chaque source indique un type connu, éventuellement un environnement existant et une limite d'octets entre 0 et 64 Mio",
		ErrLeakscanFindingNotFound: "Constat introuvable",
		ErrLeakscanReasonRequired:  "Indiquez une raison d'au moins 10 caractères pour la prise en compte",
		ErrLeakscanStatusInvalid:   "Le filtre d'état est ouvert, pris en compte ou résolu",
		MsgLeakscanAcknowledged:    "Constat pris en compte",
		MsgLeakscanSaved:           "Paramètres de l'analyse des fuites enregistrés",
	},
	i18n.PT: {
		ErrLeakscanFailed:          "O pedido da análise de fugas falhou",
		ErrLeakscanRunning:         "Já está a decorrer uma análise de fugas; aguarde que termine",
		ErrLeakscanUnavailable:     "O analisador de fugas precisa da chave de cifragem do cofre, que não está carregada",
		ErrLeakscanCronInvalid:     "O agendamento não é uma expressão cron válida de cinco campos",
		ErrLeakscanSourceInvalid:   "Cada origem indica um tipo conhecido, opcionalmente um ambiente existente e um limite de bytes entre 0 e 64 MiB",
		ErrLeakscanFindingNotFound: "Constatação não encontrada",
		ErrLeakscanReasonRequired:  "Indique um motivo com pelo menos 10 caracteres para o reconhecimento",
		ErrLeakscanStatusInvalid:   "O filtro de estado é aberto, reconhecido ou resolvido",
		MsgLeakscanAcknowledged:    "Constatação reconhecida",
		MsgLeakscanSaved:           "Definições da análise de fugas guardadas",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("leakscan", messages); err != nil {
		panic(err) // panic-ok: a code two owners claim must abort start-up with its named error
	}
}
