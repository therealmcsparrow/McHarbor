// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// ErrStackMigrating refuses a deploy, restart, scale, sleep or wake of a stack an environment migration holds.
const ErrStackMigrating i18n.MsgCode = "err.stack.migrating"

// ErrStackRecordElsewhere refuses restarting a stack's containers in an environment its record left:
// after a migration those are the stale copy.
const ErrStackRecordElsewhere i18n.MsgCode = "err.stack.record_elsewhere"

// migrateMessages holds the six translations of both codes.
var migrateMessages = i18n.Messages{
	i18n.EN: {
		ErrStackMigrating:       "This stack is being moved to another host. Deploys, restarts, scaling, sleep and wake are refused until the move of this stack has finished or was rolled back.",
		ErrStackRecordElsewhere: "This stack now lives in another environment. The containers of that name here are the old copy and are not restarted.",
	},
	i18n.NL: {
		ErrStackMigrating:       "Deze stack wordt naar een andere host verhuisd. Uitrollen, herstarten, schalen, slapen en wekken worden geweigerd tot de verhuizing van deze stack klaar is of is teruggedraaid.",
		ErrStackRecordElsewhere: "Deze stack staat nu in een andere omgeving. De containers met die naam hier zijn de oude kopie en worden niet herstart.",
	},
	i18n.DE: {
		ErrStackMigrating:       "Dieser Stack zieht gerade auf einen anderen Host um. Deployments, Neustarts, Skalieren, Schlafen und Aufwecken werden abgelehnt, bis der Umzug dieses Stacks fertig ist oder zurückgesetzt wurde.",
		ErrStackRecordElsewhere: "Dieser Stack liegt jetzt in einer anderen Umgebung. Die Container dieses Namens hier sind die alte Kopie und werden nicht neu gestartet.",
	},
	i18n.ES: {
		ErrStackMigrating:       "Esta stack se está moviendo a otro host. Los despliegues, reinicios, el escalado, la suspensión y la reactivación se rechazan hasta que el traslado de esta stack termine o se revierta.",
		ErrStackRecordElsewhere: "Esta stack vive ahora en otro entorno. Los contenedores con ese nombre aquí son la copia antigua y no se reinician.",
	},
	i18n.FR: {
		ErrStackMigrating:       "Cette stack est en cours de déplacement vers un autre hôte. Déploiements, redémarrages, mise à l'échelle, mise en veille et réveil sont refusés jusqu'à la fin ou au retour arrière du déplacement de cette stack.",
		ErrStackRecordElsewhere: "Cette stack vit désormais dans un autre environnement. Les conteneurs de ce nom ici sont l'ancienne copie et ne sont pas redémarrés.",
	},
	i18n.PT: {
		ErrStackMigrating:       "Esta stack está a ser movida para outro host. Implementações, reinícios, escalamento, suspensão e reativação são recusados até a mudança desta stack terminar ou ser revertida.",
		ErrStackRecordElsewhere: "Esta stack vive agora noutro ambiente. Os contentores com esse nome aqui são a cópia antiga e não são reiniciados.",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("stacks-migrate", migrateMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
