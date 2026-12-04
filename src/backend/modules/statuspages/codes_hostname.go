// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Status page custom hostname codes.
const (
	ErrStatusPageInvalidHostname     i18n.MsgCode = "err.status_page.invalid_hostname"
	ErrStatusPageHostnameTaken       i18n.MsgCode = "err.status_page.hostname_taken"
	ErrStatusPageHostnameUnavailable i18n.MsgCode = "err.status_page.hostname_unavailable"
	ErrStatusPageHostnameFailed      i18n.MsgCode = "err.status_page.hostname_failed"
)

// statusPageHostnameMessages holds the six translations of the codes above.
var statusPageHostnameMessages = i18n.Messages{
	i18n.EN: {
		ErrStatusPageInvalidHostname:     "Enter a full domain name such as status.example.com",
		ErrStatusPageHostnameTaken:       "Another status page already uses that hostname",
		ErrStatusPageHostnameUnavailable: "No installed plugin can publish a hostname",
		ErrStatusPageHostnameFailed:      "The hostname could not be set up",
	},
	i18n.NL: {
		ErrStatusPageInvalidHostname:     "Voer een volledige domeinnaam in, zoals status.example.com",
		ErrStatusPageHostnameTaken:       "Een andere statuspagina gebruikt die hostnaam al",
		ErrStatusPageHostnameUnavailable: "Geen geïnstalleerde plugin kan een hostnaam publiceren",
		ErrStatusPageHostnameFailed:      "De hostnaam kon niet worden ingesteld",
	},
	i18n.DE: {
		ErrStatusPageInvalidHostname:     "Geben Sie einen vollständigen Domainnamen wie status.example.com ein",
		ErrStatusPageHostnameTaken:       "Eine andere Statusseite verwendet diesen Hostnamen bereits",
		ErrStatusPageHostnameUnavailable: "Kein installiertes Plugin kann einen Hostnamen veröffentlichen",
		ErrStatusPageHostnameFailed:      "Der Hostname konnte nicht eingerichtet werden",
	},
	i18n.ES: {
		ErrStatusPageInvalidHostname:     "Introduce un nombre de dominio completo, como status.example.com",
		ErrStatusPageHostnameTaken:       "Otra página de estado ya usa ese nombre de host",
		ErrStatusPageHostnameUnavailable: "Ningún plugin instalado puede publicar un nombre de host",
		ErrStatusPageHostnameFailed:      "No se pudo configurar el nombre de host",
	},
	i18n.FR: {
		ErrStatusPageInvalidHostname:     "Saisissez un nom de domaine complet, par exemple status.example.com",
		ErrStatusPageHostnameTaken:       "Une autre page d'état utilise déjà ce nom d'hôte",
		ErrStatusPageHostnameUnavailable: "Aucun plugin installé ne peut publier un nom d'hôte",
		ErrStatusPageHostnameFailed:      "Le nom d'hôte n'a pas pu être configuré",
	},
	i18n.PT: {
		ErrStatusPageInvalidHostname:     "Introduza um nome de domínio completo, como status.example.com",
		ErrStatusPageHostnameTaken:       "Outra página de estado já usa esse nome de anfitrião",
		ErrStatusPageHostnameUnavailable: "Nenhum plugin instalado consegue publicar um nome de anfitrião",
		ErrStatusPageHostnameFailed:      "Não foi possível configurar o nome de anfitrião",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("statuspages", statusPageHostnameMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
