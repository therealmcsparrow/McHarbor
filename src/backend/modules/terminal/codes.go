// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package terminal

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrTerminalContainer i18n.MsgCode = "err.terminal.container_required"
)

// terminalMessages holds the six translations of every code above.
var terminalMessages = i18n.Messages{
	i18n.EN: {
		ErrTerminalContainer: "Container ID is required",
	},
	i18n.NL: {
		ErrTerminalContainer: "Container-ID is vereist",
	},
	i18n.DE: {
		ErrTerminalContainer: "Container-ID ist erforderlich",
	},
	i18n.ES: {
		ErrTerminalContainer: "Se requiere identificación del contenedor",
	},
	i18n.FR: {
		ErrTerminalContainer: "L'ID du conteneur est requis",
	},
	i18n.PT: {
		ErrTerminalContainer: "O ID do contêiner é obrigatório",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("terminal", terminalMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
