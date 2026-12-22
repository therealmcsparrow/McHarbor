// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// GitOps push-redeploy codes: the push webhook, its delivery history and the per-stack opt-in.
const (
	ErrGitopsPushReplay      i18n.MsgCode = "err.gitops.push.replay"
	ErrGitopsPushPayload     i18n.MsgCode = "err.gitops.push.payload"
	ErrGitopsPushFailed      i18n.MsgCode = "err.gitops.push.failed"
	ErrGitopsPushListFailed  i18n.MsgCode = "err.gitops.push.list_failed"
	ErrGitopsPushNeedsStacks i18n.MsgCode = "err.gitops.push.needs_stacks_manage"
	// ErrGitopsPushSelfTarget and ErrGitopsPushSecretNeedsStacks refuse Redeploy on push for a stack
	// that runs McHarbor, and a secret change that would let a push deploy stacks its editor cannot.
	ErrGitopsPushSelfTarget        i18n.MsgCode = "err.gitops.push.self_target"
	ErrGitopsPushSecretNeedsStacks i18n.MsgCode = "err.gitops.push.secret_needs_stacks_manage"
	MsgGitopsPushReceived          i18n.MsgCode = "msg.gitops.push.received"
)

// gitopsPushMessages holds the six translations of the codes above.
var gitopsPushMessages = i18n.Messages{
	i18n.EN: {
		ErrGitopsPushReplay:            "This push delivery was already received",
		ErrGitopsPushPayload:           "The push payload could not be read",
		ErrGitopsPushFailed:            "Processing the push failed",
		ErrGitopsPushListFailed:        "Could not list the push deliveries",
		ErrGitopsPushNeedsStacks:       "Changing Redeploy on push needs the stacks.manage permission on this stack",
		ErrGitopsPushSelfTarget:        "Redeploy on push cannot be turned on for a stack that runs McHarbor itself",
		ErrGitopsPushSecretNeedsStacks: "Changing this webhook secret needs the stacks.manage permission on every stack of the repository that redeploys on push",
		MsgGitopsPushReceived:          "Push received",
	},
	i18n.NL: { //nolint:gosec // G101: i18n message text, not a credential
		ErrGitopsPushReplay:            "Deze push-aflevering is al ontvangen",
		ErrGitopsPushPayload:           "De push-payload kon niet worden gelezen",
		ErrGitopsPushFailed:            "Het verwerken van de push is mislukt",
		ErrGitopsPushListFailed:        "De push-afleveringen konden niet worden opgehaald",
		ErrGitopsPushNeedsStacks:       "Redeploy bij push wijzigen vraagt de machtiging stacks.manage op deze stack",
		ErrGitopsPushSelfTarget:        "Redeploy bij push kan niet worden aangezet voor een stack waarin McHarbor zelf draait",
		ErrGitopsPushSecretNeedsStacks: "Dit webhookgeheim wijzigen vraagt de machtiging stacks.manage op elke stack van de repository die bij push opnieuw uitrolt",
		MsgGitopsPushReceived:          "Push ontvangen",
	},
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
		ErrGitopsPushReplay:            "Diese Push-Zustellung wurde bereits empfangen",
		ErrGitopsPushPayload:           "Die Push-Nutzdaten konnten nicht gelesen werden",
		ErrGitopsPushFailed:            "Die Verarbeitung des Push ist fehlgeschlagen",
		ErrGitopsPushListFailed:        "Die Push-Zustellungen konnten nicht aufgelistet werden",
		ErrGitopsPushNeedsStacks:       "Zum Ändern von Redeploy bei Push ist die Berechtigung stacks.manage für diesen Stack nötig",
		ErrGitopsPushSelfTarget:        "Bei Push neu bereitstellen kann für einen Stack, in dem McHarbor selbst läuft, nicht eingeschaltet werden",
		ErrGitopsPushSecretNeedsStacks: "Zum Ändern dieses Webhook-Geheimnisses ist die Berechtigung stacks.manage für jeden Stack des Repositorys nötig, der bei Push neu bereitgestellt wird",
		MsgGitopsPushReceived:          "Push empfangen",
	},
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
		ErrGitopsPushReplay:            "Esta entrega de push ya se recibió",
		ErrGitopsPushPayload:           "No se pudo leer la carga del push",
		ErrGitopsPushFailed:            "Falló el procesamiento del push",
		ErrGitopsPushListFailed:        "No se pudieron listar las entregas de push",
		ErrGitopsPushNeedsStacks:       "Cambiar Redeploy al hacer push requiere el permiso stacks.manage sobre este stack",
		ErrGitopsPushSelfTarget:        "No se puede activar Redesplegar al hacer push en un stack donde se ejecuta McHarbor",
		ErrGitopsPushSecretNeedsStacks: "Cambiar este secreto de webhook requiere el permiso stacks.manage sobre cada stack del repositorio que se redespliega al hacer push",
		MsgGitopsPushReceived:          "Push recibido",
	},
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
		ErrGitopsPushReplay:            "Cette livraison de push a déjà été reçue",
		ErrGitopsPushPayload:           "Le contenu du push n'a pas pu être lu",
		ErrGitopsPushFailed:            "Le traitement du push a échoué",
		ErrGitopsPushListFailed:        "Impossible de lister les livraisons de push",
		ErrGitopsPushNeedsStacks:       "Modifier Redéployer au push exige la permission stacks.manage sur cette stack",
		ErrGitopsPushSelfTarget:        "Redéployer au push ne peut pas être activé pour une stack où McHarbor s'exécute lui-même",
		ErrGitopsPushSecretNeedsStacks: "Modifier ce secret de webhook exige la permission stacks.manage sur chaque stack du dépôt qui se redéploie au push",
		MsgGitopsPushReceived:          "Push reçu",
	},
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
		ErrGitopsPushReplay:            "Esta entrega de push já foi recebida",
		ErrGitopsPushPayload:           "Não foi possível ler o conteúdo do push",
		ErrGitopsPushFailed:            "Falha ao processar o push",
		ErrGitopsPushListFailed:        "Não foi possível listar as entregas de push",
		ErrGitopsPushNeedsStacks:       "Alterar Redeploy no push requer a permissão stacks.manage nesta stack",
		ErrGitopsPushSelfTarget:        "Reimplantar no push não pode ser ativado para uma stack em que o próprio McHarbor executa",
		ErrGitopsPushSecretNeedsStacks: "Alterar este segredo de webhook requer a permissão stacks.manage em cada stack do repositório que é reimplantada no push",
		MsgGitopsPushReceived:          "Push recebido",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("gitops", gitopsPushMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
