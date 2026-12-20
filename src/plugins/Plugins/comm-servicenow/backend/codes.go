// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"net/http"
	"strings"
)

// msgCode is a stable, translatable message identifier the CLI routes answer with.
type msgCode string

// The codes of the CLI routes.
const (
	codeChannelRequired    msgCode = "servicenow.channel_required"
	codeHostTooOld         msgCode = "servicenow.host_too_old"
	codeChannelDenied      msgCode = "servicenow.channel_denied"
	codeChannelNotFound    msgCode = "servicenow.channel_not_found"
	codeChannelUnavailable msgCode = "servicenow.channel_unavailable"
	codeEventMode          msgCode = "servicenow.event_mode"
	codeProviderRefused    msgCode = "servicenow.provider_refused"
	codeProviderFailed     msgCode = "servicenow.provider_failed"
)

var messages = map[string]map[msgCode]string{
	"en": { //nolint:gosec // G101: message text keyed by a servicenow code, not a credential
		codeChannelRequired:    "Name the channel with --channel <id>.",
		codeHostTooOld:         "This McHarbor version cannot hand the plugin a channel's settings. Update McHarbor.",
		codeChannelDenied:      "You need the Route alerts to ServiceNow permission.",
		codeChannelNotFound:    "No communication channel has that id.",
		codeChannelUnavailable: "The channel's settings could not be read. Check the server log.",
		codeEventMode:          "The channel sends Event Management events, so it has no incidents.",
		codeProviderRefused:    "ServiceNow refused the request.",
		codeProviderFailed:     "ServiceNow did not answer. Check the server log.",
	},
	"nl": { //nolint:gosec // G101: message text keyed by a servicenow code, not a credential
		codeChannelRequired:    "Geef het kanaal op met --channel <id>.",
		codeHostTooOld:         "Deze McHarbor-versie kan de plug-in de instellingen van een kanaal niet geven. Werk McHarbor bij.",
		codeChannelDenied:      "Je hebt de machtiging Meldingen naar ServiceNow sturen nodig.",
		codeChannelNotFound:    "Er is geen communicatiekanaal met dat id.",
		codeChannelUnavailable: "De instellingen van het kanaal konden niet worden gelezen. Bekijk het serverlogboek.",
		codeEventMode:          "Het kanaal stuurt Event Management-events en heeft dus geen incidenten.",
		codeProviderRefused:    "ServiceNow heeft het verzoek geweigerd.",
		codeProviderFailed:     "ServiceNow gaf geen antwoord. Bekijk het serverlogboek.",
	},
	"de": { //nolint:gosec // G101: message text keyed by a servicenow code, not a credential
		codeChannelRequired:    "Geben Sie den Kanal mit --channel <id> an.",
		codeHostTooOld:         "Diese McHarbor-Version kann dem Plugin die Einstellungen eines Kanals nicht übergeben. Aktualisieren Sie McHarbor.",
		codeChannelDenied:      "Sie benötigen die Berechtigung Alarme an ServiceNow leiten.",
		codeChannelNotFound:    "Es gibt keinen Kommunikationskanal mit dieser ID.",
		codeChannelUnavailable: "Die Einstellungen des Kanals konnten nicht gelesen werden. Prüfen Sie das Serverprotokoll.",
		codeEventMode:          "Der Kanal sendet Event-Management-Ereignisse und hat daher keine Incidents.",
		codeProviderRefused:    "ServiceNow hat die Anfrage abgelehnt.",
		codeProviderFailed:     "ServiceNow hat nicht geantwortet. Prüfen Sie das Serverprotokoll.",
	},
	"es": { //nolint:gosec // G101: message text keyed by a servicenow code, not a credential
		codeChannelRequired:    "Indica el canal con --channel <id>.",
		codeHostTooOld:         "Esta versión de McHarbor no puede dar al plugin la configuración de un canal. Actualiza McHarbor.",
		codeChannelDenied:      "Necesitas el permiso Enviar alertas a ServiceNow.",
		codeChannelNotFound:    "Ningún canal de comunicación tiene ese id.",
		codeChannelUnavailable: "No se pudo leer la configuración del canal. Revisa el registro del servidor.",
		codeEventMode:          "El canal envía eventos de Event Management, así que no tiene incidentes.",
		codeProviderRefused:    "ServiceNow rechazó la solicitud.",
		codeProviderFailed:     "ServiceNow no respondió. Revisa el registro del servidor.",
	},
	"fr": { //nolint:gosec // G101: message text keyed by a servicenow code, not a credential
		codeChannelRequired:    "Indiquez le canal avec --channel <id>.",
		codeHostTooOld:         "Cette version de McHarbor ne peut pas transmettre au plugin les réglages d'un canal. Mettez McHarbor à jour.",
		codeChannelDenied:      "Il vous faut l'autorisation Envoyer les alertes vers ServiceNow.",
		codeChannelNotFound:    "Aucun canal de communication ne porte cet id.",
		codeChannelUnavailable: "Les réglages du canal n'ont pas pu être lus. Consultez le journal du serveur.",
		codeEventMode:          "Le canal envoie des événements Event Management : il n'a donc pas d'incidents.",
		codeProviderRefused:    "ServiceNow a refusé la requête.",
		codeProviderFailed:     "ServiceNow n'a pas répondu. Consultez le journal du serveur.",
	},
	"pt": { //nolint:gosec // G101: message text keyed by a servicenow code, not a credential
		codeChannelRequired:    "Indique o canal com --channel <id>.",
		codeHostTooOld:         "Esta versão do McHarbor não consegue entregar ao plugin as definições de um canal. Atualize o McHarbor.",
		codeChannelDenied:      "Precisa da permissão Encaminhar alertas para o ServiceNow.",
		codeChannelNotFound:    "Nenhum canal de comunicação tem esse id.",
		codeChannelUnavailable: "Não foi possível ler as definições do canal. Consulte o registo do servidor.",
		codeEventMode:          "O canal envia eventos do Event Management, por isso não tem incidentes.",
		codeProviderRefused:    "O ServiceNow recusou o pedido.",
		codeProviderFailed:     "O ServiceNow não respondeu. Consulte o registo do servidor.",
	},
}

// translate picks the first Accept-Language the plugin speaks, falling back to English.
func translate(r *http.Request, code msgCode) string {
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		lang := strings.ToLower(strings.TrimSpace(part))
		if i := strings.IndexAny(lang, "-;"); i >= 0 {
			lang = lang[:i]
		}
		if m, ok := messages[lang]; ok {
			if msg, ok := m[code]; ok {
				return msg
			}
		}
	}
	return messages["en"][code]
}
