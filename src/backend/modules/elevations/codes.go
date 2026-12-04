// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package elevations

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrPermissionDenied        i18n.MsgCode = "err.permission_denied"
	ErrPermissionNotElevatable i18n.MsgCode = "err.permission_not_elevatable"
)

// elevationsMessages holds the six translations of every code above.
var elevationsMessages = i18n.Messages{
	i18n.EN: {
		ErrPermissionDenied:        "Permission denied",
		ErrPermissionNotElevatable: "This permission cannot be elevated",
	},
	i18n.NL: {
		ErrPermissionDenied:        "Geen toestemming",
		ErrPermissionNotElevatable: "Deze permissie kan niet worden verhoogd",
	},
	i18n.DE: {
		ErrPermissionDenied:        "Zugriff verweigert",
		ErrPermissionNotElevatable: "Diese Berechtigung kann nicht erhöht werden",
	},
	i18n.ES: {
		ErrPermissionDenied:        "Permiso denegado",
		ErrPermissionNotElevatable: "Este permiso no se puede elevar",
	},
	i18n.FR: {
		ErrPermissionDenied:        "Autorisation refusée",
		ErrPermissionNotElevatable: "Cette autorisation ne peut pas être élevée",
	},
	i18n.PT: {
		ErrPermissionDenied:        "Permissão negada",
		ErrPermissionNotElevatable: "Esta permissão não pode ser elevada",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("elevations", elevationsMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
