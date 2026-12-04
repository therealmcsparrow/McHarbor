// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dockerinfo

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrDockerInfoFailed i18n.MsgCode = "err.docker_info.failed"
)

// dockerinfoMessages holds the six translations of every code above.
var dockerinfoMessages = i18n.Messages{
	i18n.EN: {
		ErrDockerInfoFailed: "Failed to fetch Docker system information",
	},
	i18n.NL: {
		ErrDockerInfoFailed: "Kan Docker-systeeminformatie niet ophalen",
	},
	i18n.DE: {
		ErrDockerInfoFailed: "Docker-Systeminformationen konnten nicht abgerufen werden",
	},
	i18n.ES: {
		ErrDockerInfoFailed: "No se pudo recuperar la información del sistema Docker",
	},
	i18n.FR: {
		ErrDockerInfoFailed: "Échec de la récupération des informations système Docker",
	},
	i18n.PT: {
		ErrDockerInfoFailed: "Falha ao buscar informações do sistema Docker",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("docker_info", dockerinfoMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
