// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package environments

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Environment public host codes: the address service links use for {{host}}.
const (
	ErrEnvInvalidPublicHost i18n.MsgCode = "err.env.invalid_public_host"
)

// envPublicHostMessages holds the six translations of the code above.
var envPublicHostMessages = i18n.Messages{
	i18n.EN: {
		ErrEnvInvalidPublicHost: "The public host must be a host name or IP address with an optional port, without a scheme or path",
	},
	i18n.NL: {
		ErrEnvInvalidPublicHost: "De publieke host moet een hostnaam of IP-adres zijn met optioneel een poort, zonder schema of pad",
	},
	i18n.DE: {
		ErrEnvInvalidPublicHost: "Der öffentliche Host muss ein Hostname oder eine IP-Adresse mit optionalem Port sein, ohne Schema oder Pfad",
	},
	i18n.ES: {
		ErrEnvInvalidPublicHost: "El host público debe ser un nombre de host o una dirección IP con un puerto opcional, sin esquema ni ruta",
	},
	i18n.FR: {
		ErrEnvInvalidPublicHost: "L'hôte public doit être un nom d'hôte ou une adresse IP avec un port facultatif, sans schéma ni chemin",
	},
	i18n.PT: {
		ErrEnvInvalidPublicHost: "O anfitrião público deve ser um nome de anfitrião ou endereço IP com porta opcional, sem esquema nem caminho",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("environments", envPublicHostMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
