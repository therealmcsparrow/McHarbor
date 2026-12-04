// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package versions

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrSystemSelfUpdateFailed    i18n.MsgCode = "err.system.self_update_failed"
	ErrSystemSelfUpdateNotLocal  i18n.MsgCode = "err.system.self_update_not_local"
	MsgSystemSelfUpdateScheduled i18n.MsgCode = "msg.system.self_update_scheduled"
)

// versionsMessages holds the six translations of every code above.
var versionsMessages = i18n.Messages{
	i18n.EN: {
		ErrSystemSelfUpdateFailed:    "McHarbor self-update failed",
		ErrSystemSelfUpdateNotLocal:  "Self-update is only supported when McHarbor runs as a local Docker container",
		MsgSystemSelfUpdateScheduled: "McHarbor self-update scheduled",
	},
	i18n.NL: {
		ErrSystemSelfUpdateFailed:    "McHarbor-zelfupdate mislukt",
		ErrSystemSelfUpdateNotLocal:  "Zelfupdate wordt alleen ondersteund wanneer McHarbor als lokale Docker-container draait",
		MsgSystemSelfUpdateScheduled: "McHarbor-zelfupdate ingepland",
	},
	i18n.DE: {
		ErrSystemSelfUpdateFailed:    "McHarbor-Selbstaktualisierung fehlgeschlagen",
		ErrSystemSelfUpdateNotLocal:  "Selbstaktualisierung wird nur unterstützt, wenn McHarbor als lokaler Docker-Container läuft",
		MsgSystemSelfUpdateScheduled: "McHarbor-Selbstaktualisierung geplant",
	},
	i18n.ES: {
		ErrSystemSelfUpdateFailed:    "La autoactualización de McHarbor falló",
		ErrSystemSelfUpdateNotLocal:  "La autoactualización solo es compatible cuando McHarbor se ejecuta como un contenedor Docker local",
		MsgSystemSelfUpdateScheduled: "Autoactualización de McHarbor programada",
	},
	i18n.FR: {
		ErrSystemSelfUpdateFailed:    "L'auto-mise à jour de McHarbor a échoué",
		ErrSystemSelfUpdateNotLocal:  "L'auto-mise à jour n'est prise en charge que lorsque McHarbor s'exécute en tant que conteneur Docker local",
		MsgSystemSelfUpdateScheduled: "Auto-mise à jour de McHarbor planifiée",
	},
	i18n.PT: {
		ErrSystemSelfUpdateFailed:    "A autoatualização do McHarbor falhou",
		ErrSystemSelfUpdateNotLocal:  "A autoatualização só é compatível quando o McHarbor roda como contêiner Docker local",
		MsgSystemSelfUpdateScheduled: "Autoatualização do McHarbor agendada",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("versions", versionsMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
