// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package logs

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrLogsContainerReq i18n.MsgCode = "err.logs.container_required"
)

// logsMessages holds the six translations of every code above.
var logsMessages = i18n.Messages{
	i18n.EN: {
		ErrLogsContainerReq: "Container ID is required",
	},
	i18n.NL: {
		ErrLogsContainerReq: "Container-ID is vereist",
	},
	i18n.DE: {
		ErrLogsContainerReq: "Container-ID ist erforderlich",
	},
	i18n.ES: {
		ErrLogsContainerReq: "Se requiere identificación del contenedor",
	},
	i18n.FR: {
		ErrLogsContainerReq: "L'ID du conteneur est requis",
	},
	i18n.PT: {
		ErrLogsContainerReq: "O ID do contêiner é obrigatório",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("logs", logsMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
