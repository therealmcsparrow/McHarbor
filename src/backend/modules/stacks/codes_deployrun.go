// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes of a deploy's live output and its cancel.
const (
	// ErrStackDeployCancelled answers a deploy that someone cancelled while it ran.
	ErrStackDeployCancelled i18n.MsgCode = "err.stack.deploy_cancelled"
	// ErrStackDeployNotRunning refuses a cancel of a deploy this server is not running.
	ErrStackDeployNotRunning i18n.MsgCode = "err.stack.deploy_not_running"
	// ErrStackDeployOutputGone answers a request for output this server no longer holds.
	ErrStackDeployOutputGone i18n.MsgCode = "err.stack.deploy_output_unavailable"
	// MsgStackDeployCancelRequested confirms a cancel; the deploy stops within the grace period.
	MsgStackDeployCancelRequested i18n.MsgCode = "msg.stack.deploy_cancel_requested"
)

// deployRunMessages holds the six translations of the codes above.
var deployRunMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by a stack code, not a credential
		ErrStackDeployCancelled:       "The deploy was cancelled",
		ErrStackDeployNotRunning:      "This deploy is not running on this server: it has already ended, or another node runs it",
		ErrStackDeployOutputGone:      "The output of this deploy is no longer available on this server: it ended more than 15 minutes ago, or another node ran it",
		MsgStackDeployCancelRequested: "Cancel requested; the deploy stops within a few seconds",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by a stack code, not a credential
		ErrStackDeployCancelled:       "De uitrol is geannuleerd",
		ErrStackDeployNotRunning:      "Deze uitrol loopt niet op deze server: hij is al klaar, of een andere node voert hem uit",
		ErrStackDeployOutputGone:      "De uitvoer van deze uitrol is niet meer beschikbaar op deze server: hij is meer dan 15 minuten geleden geëindigd, of een andere node voerde hem uit",
		MsgStackDeployCancelRequested: "Annulering aangevraagd; de uitrol stopt binnen enkele seconden",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by a stack code, not a credential
		ErrStackDeployCancelled:       "Das Deployment wurde abgebrochen",
		ErrStackDeployNotRunning:      "Dieses Deployment läuft nicht auf diesem Server: Es ist bereits beendet, oder ein anderer Knoten führt es aus",
		ErrStackDeployOutputGone:      "Die Ausgabe dieses Deployments ist auf diesem Server nicht mehr verfügbar: Es endete vor mehr als 15 Minuten, oder ein anderer Knoten hat es ausgeführt",
		MsgStackDeployCancelRequested: "Abbruch angefordert; das Deployment stoppt innerhalb weniger Sekunden",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by a stack code, not a credential
		ErrStackDeployCancelled:       "El despliegue se canceló",
		ErrStackDeployNotRunning:      "Este despliegue no se está ejecutando en este servidor: ya terminó, u otro nodo lo ejecuta",
		ErrStackDeployOutputGone:      "La salida de este despliegue ya no está disponible en este servidor: terminó hace más de 15 minutos, u otro nodo lo ejecutó",
		MsgStackDeployCancelRequested: "Cancelación solicitada; el despliegue se detiene en unos segundos",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by a stack code, not a credential
		ErrStackDeployCancelled:       "Le déploiement a été annulé",
		ErrStackDeployNotRunning:      "Ce déploiement ne s'exécute pas sur ce serveur : il est déjà terminé, ou un autre nœud l'exécute",
		ErrStackDeployOutputGone:      "La sortie de ce déploiement n'est plus disponible sur ce serveur : il s'est terminé il y a plus de 15 minutes, ou un autre nœud l'a exécuté",
		MsgStackDeployCancelRequested: "Annulation demandée ; le déploiement s'arrête dans quelques secondes",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by a stack code, not a credential
		ErrStackDeployCancelled:       "A implantação foi cancelada",
		ErrStackDeployNotRunning:      "Esta implantação não está em execução neste servidor: já terminou, ou outro nó a executa",
		ErrStackDeployOutputGone:      "A saída desta implantação já não está disponível neste servidor: terminou há mais de 15 minutos, ou outro nó a executou",
		MsgStackDeployCancelRequested: "Cancelamento pedido; a implantação para dentro de alguns segundos",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("stacks-deploy-run", deployRunMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
