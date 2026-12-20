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
	codeChannelRequired    msgCode = "jsm.channel_required"
	codeIssueRequired      msgCode = "jsm.issue_required"
	codeHostTooOld         msgCode = "jsm.host_too_old"
	codeChannelDenied      msgCode = "jsm.channel_denied"
	codeChannelNotFound    msgCode = "jsm.channel_not_found"
	codeChannelUnavailable msgCode = "jsm.channel_unavailable"
	codeNotCloud           msgCode = "jsm.not_cloud"
	codeProviderRefused    msgCode = "jsm.provider_refused"
	codeProviderFailed     msgCode = "jsm.provider_failed"
)

var messages = map[string]map[msgCode]string{
	"en": { //nolint:gosec // G101: message text keyed by a jsm code, not a credential
		codeChannelRequired:    "Name the channel with --channel <id>.",
		codeIssueRequired:      "Name the issue with --issue <key>, such as OPS-42.",
		codeHostTooOld:         "This McHarbor version cannot hand the plugin a channel's settings. Update McHarbor.",
		codeChannelDenied:      "You need the Route alerts to Jira Service Management permission.",
		codeChannelNotFound:    "No communication channel has that id.",
		codeChannelUnavailable: "The channel's settings could not be read. Check the server log.",
		codeNotCloud:           "Only a Jira Cloud site has a Cloud ID.",
		codeProviderRefused:    "Jira refused the request.",
		codeProviderFailed:     "Jira did not answer. Check the server log.",
	},
	"nl": { //nolint:gosec // G101: message text keyed by a jsm code, not a credential
		codeChannelRequired:    "Geef het kanaal op met --channel <id>.",
		codeIssueRequired:      "Geef het issue op met --issue <sleutel>, bijvoorbeeld OPS-42.",
		codeHostTooOld:         "Deze McHarbor-versie kan de plug-in de instellingen van een kanaal niet geven. Werk McHarbor bij.",
		codeChannelDenied:      "Je hebt de machtiging Meldingen naar Jira Service Management sturen nodig.",
		codeChannelNotFound:    "Er is geen communicatiekanaal met dat id.",
		codeChannelUnavailable: "De instellingen van het kanaal konden niet worden gelezen. Bekijk het serverlogboek.",
		codeNotCloud:           "Alleen een Jira Cloud-site heeft een Cloud ID.",
		codeProviderRefused:    "Jira heeft het verzoek geweigerd.",
		codeProviderFailed:     "Jira gaf geen antwoord. Bekijk het serverlogboek.",
	},
	"de": { //nolint:gosec // G101: message text keyed by a jsm code, not a credential
		codeChannelRequired:    "Geben Sie den Kanal mit --channel <id> an.",
		codeIssueRequired:      "Geben Sie den Vorgang mit --issue <Schlüssel> an, etwa OPS-42.",
		codeHostTooOld:         "Diese McHarbor-Version kann dem Plugin die Einstellungen eines Kanals nicht übergeben. Aktualisieren Sie McHarbor.",
		codeChannelDenied:      "Sie benötigen die Berechtigung Alarme an Jira Service Management leiten.",
		codeChannelNotFound:    "Es gibt keinen Kommunikationskanal mit dieser ID.",
		codeChannelUnavailable: "Die Einstellungen des Kanals konnten nicht gelesen werden. Prüfen Sie das Serverprotokoll.",
		codeNotCloud:           "Nur eine Jira-Cloud-Site hat eine Cloud ID.",
		codeProviderRefused:    "Jira hat die Anfrage abgelehnt.",
		codeProviderFailed:     "Jira hat nicht geantwortet. Prüfen Sie das Serverprotokoll.",
	},
	"es": { //nolint:gosec // G101: message text keyed by a jsm code, not a credential
		codeChannelRequired:    "Indica el canal con --channel <id>.",
		codeIssueRequired:      "Indica la incidencia con --issue <clave>, por ejemplo OPS-42.",
		codeHostTooOld:         "Esta versión de McHarbor no puede dar al plugin la configuración de un canal. Actualiza McHarbor.",
		codeChannelDenied:      "Necesitas el permiso Enviar alertas a Jira Service Management.",
		codeChannelNotFound:    "Ningún canal de comunicación tiene ese id.",
		codeChannelUnavailable: "No se pudo leer la configuración del canal. Revisa el registro del servidor.",
		codeNotCloud:           "Solo un sitio de Jira Cloud tiene un Cloud ID.",
		codeProviderRefused:    "Jira rechazó la solicitud.",
		codeProviderFailed:     "Jira no respondió. Revisa el registro del servidor.",
	},
	"fr": { //nolint:gosec // G101: message text keyed by a jsm code, not a credential
		codeChannelRequired:    "Indiquez le canal avec --channel <id>.",
		codeIssueRequired:      "Indiquez le ticket avec --issue <clé>, par exemple OPS-42.",
		codeHostTooOld:         "Cette version de McHarbor ne peut pas transmettre au plugin les réglages d'un canal. Mettez McHarbor à jour.",
		codeChannelDenied:      "Il vous faut l'autorisation Envoyer les alertes vers Jira Service Management.",
		codeChannelNotFound:    "Aucun canal de communication ne porte cet id.",
		codeChannelUnavailable: "Les réglages du canal n'ont pas pu être lus. Consultez le journal du serveur.",
		codeNotCloud:           "Seul un site Jira Cloud possède un Cloud ID.",
		codeProviderRefused:    "Jira a refusé la requête.",
		codeProviderFailed:     "Jira n'a pas répondu. Consultez le journal du serveur.",
	},
	"pt": { //nolint:gosec // G101: message text keyed by a jsm code, not a credential
		codeChannelRequired:    "Indique o canal com --channel <id>.",
		codeIssueRequired:      "Indique o item com --issue <chave>, por exemplo OPS-42.",
		codeHostTooOld:         "Esta versão do McHarbor não consegue entregar ao plugin as definições de um canal. Atualize o McHarbor.",
		codeChannelDenied:      "Precisa da permissão Encaminhar alertas para o Jira Service Management.",
		codeChannelNotFound:    "Nenhum canal de comunicação tem esse id.",
		codeChannelUnavailable: "Não foi possível ler as definições do canal. Consulte o registo do servidor.",
		codeNotCloud:           "Só um site Jira Cloud tem um Cloud ID.",
		codeProviderRefused:    "O Jira recusou o pedido.",
		codeProviderFailed:     "O Jira não respondeu. Consulte o registo do servidor.",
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
