// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// GitOps pull-request merge codes: merging the pull request a write-back opened.
const (
	ErrGitopsMergeNoPullRequest i18n.MsgCode = "err.gitops.merge.no_pull_request"
	ErrGitopsMergeRefused       i18n.MsgCode = "err.gitops.merge.refused"
	ErrGitopsMergeForgeDenied   i18n.MsgCode = "err.gitops.merge.forge_denied"
	ErrGitopsMergeFailed        i18n.MsgCode = "err.gitops.merge.failed"
)

// gitopsMergeMessages holds the six translations of the codes above.
var gitopsMergeMessages = i18n.Messages{
	i18n.EN: {
		ErrGitopsMergeNoPullRequest: "This stack has no open pull request to merge",
		ErrGitopsMergeRefused:       "The Git host refused to merge the pull request",
		ErrGitopsMergeForgeDenied:   "The Git host rejected the repository's token for merging",
		ErrGitopsMergeFailed:        "Merging the pull request failed",
	},
	i18n.NL: {
		ErrGitopsMergeNoPullRequest: "Deze stack heeft geen openstaande pull request om samen te voegen",
		ErrGitopsMergeRefused:       "De Git-host weigerde de pull request samen te voegen",
		ErrGitopsMergeForgeDenied:   "De Git-host wees het token van de repository af voor het samenvoegen",
		ErrGitopsMergeFailed:        "Het samenvoegen van de pull request is mislukt",
	},
	i18n.DE: {
		ErrGitopsMergeNoPullRequest: "Dieser Stack hat keinen offenen Pull Request zum Mergen",
		ErrGitopsMergeRefused:       "Der Git-Host hat das Mergen des Pull Requests abgelehnt",
		ErrGitopsMergeForgeDenied:   "Der Git-Host hat das Token des Repositorys für das Mergen abgelehnt",
		ErrGitopsMergeFailed:        "Das Mergen des Pull Requests ist fehlgeschlagen",
	},
	i18n.ES: {
		ErrGitopsMergeNoPullRequest: "Esta pila no tiene ningún pull request abierto para fusionar",
		ErrGitopsMergeRefused:       "El host de Git rechazó fusionar el pull request",
		ErrGitopsMergeForgeDenied:   "El host de Git rechazó el token del repositorio para fusionar",
		ErrGitopsMergeFailed:        "No se pudo fusionar el pull request",
	},
	i18n.FR: {
		ErrGitopsMergeNoPullRequest: "Cette pile n'a aucune pull request ouverte à fusionner",
		ErrGitopsMergeRefused:       "L'hébergeur Git a refusé de fusionner la pull request",
		ErrGitopsMergeForgeDenied:   "L'hébergeur Git a rejeté le jeton du dépôt pour la fusion",
		ErrGitopsMergeFailed:        "La fusion de la pull request a échoué",
	},
	i18n.PT: {
		ErrGitopsMergeNoPullRequest: "Esta stack não tem nenhum pull request aberto para fazer merge",
		ErrGitopsMergeRefused:       "O host Git recusou fazer merge do pull request",
		ErrGitopsMergeForgeDenied:   "O host Git rejeitou o token do repositório para o merge",
		ErrGitopsMergeFailed:        "Falha ao fazer merge do pull request",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("gitops", gitopsMergeMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
