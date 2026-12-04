// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// GitOps writeback codes: linking a stack to a repository and committing its edits back.
const (
	ErrGitopsWritebackNotLinked     i18n.MsgCode = "err.gitops.writeback.not_linked"
	ErrGitopsWritebackInvalid       i18n.MsgCode = "err.gitops.writeback.invalid"
	ErrGitopsWritebackRepoNotFound  i18n.MsgCode = "err.gitops.writeback.repo_not_found"
	ErrGitopsWritebackStackNotFound i18n.MsgCode = "err.gitops.writeback.stack_not_found"
	ErrGitopsWritebackOff           i18n.MsgCode = "err.gitops.writeback.off"
	ErrGitopsWritebackConflict      i18n.MsgCode = "err.gitops.writeback.conflict"
	ErrGitopsWritebackFailed        i18n.MsgCode = "err.gitops.writeback.failed"
	ErrGitopsWritebackUnavailable   i18n.MsgCode = "err.gitops.writeback.unavailable"
	ErrGitopsWritebackPinnedValue   i18n.MsgCode = "err.gitops.writeback.pinned_value"
	ErrGitopsWritebackSaveFailed    i18n.MsgCode = "err.gitops.writeback.save_failed"
)

// gitopsWritebackMessages holds the six translations of the codes above.
var gitopsWritebackMessages = i18n.Messages{
	i18n.EN: {
		ErrGitopsWritebackNotLinked:     "This stack is not linked to a Git repository",
		ErrGitopsWritebackInvalid:       "The Git source settings are not valid: check the writeback mode, branch and paths",
		ErrGitopsWritebackRepoNotFound:  "That Git repository was not found",
		ErrGitopsWritebackStackNotFound: "That stack was not found or is not managed by McHarbor",
		ErrGitopsWritebackOff:           "Writeback is off for this stack",
		ErrGitopsWritebackConflict:      "The branch moved on the remote since this stack's recorded commit; nothing was pushed",
		ErrGitopsWritebackFailed:        "Committing the change to Git failed",
		ErrGitopsWritebackUnavailable:   "Git writeback is not available on this server",
		ErrGitopsWritebackPinnedValue:   "The compose file contains a McHarbor root-of-trust value and cannot be committed",
		ErrGitopsWritebackSaveFailed:    "Could not save the Git source settings",
	},
	i18n.NL: {
		ErrGitopsWritebackNotLinked:     "Deze stack is niet gekoppeld aan een Git-repository",
		ErrGitopsWritebackInvalid:       "De Git-broninstellingen zijn ongeldig: controleer de terugschrijfmodus, branch en paden",
		ErrGitopsWritebackRepoNotFound:  "Die Git-repository is niet gevonden",
		ErrGitopsWritebackStackNotFound: "Die stack is niet gevonden of wordt niet door McHarbor beheerd",
		ErrGitopsWritebackOff:           "Terugschrijven staat uit voor deze stack",
		ErrGitopsWritebackConflict:      "De branch is op de remote verder gegaan sinds de vastgelegde commit van deze stack; er is niets gepusht",
		ErrGitopsWritebackFailed:        "Het vastleggen van de wijziging in Git is mislukt",
		ErrGitopsWritebackUnavailable:   "Terugschrijven naar Git is op deze server niet beschikbaar",
		ErrGitopsWritebackPinnedValue:   "Het compose-bestand bevat een vertrouwensanker van McHarbor en kan niet worden vastgelegd",
		ErrGitopsWritebackSaveFailed:    "De Git-broninstellingen konden niet worden opgeslagen",
	},
	i18n.DE: {
		ErrGitopsWritebackNotLinked:     "Dieser Stack ist mit keinem Git-Repository verknüpft",
		ErrGitopsWritebackInvalid:       "Die Git-Quelleinstellungen sind ungültig: Rückschreibmodus, Branch und Pfade prüfen",
		ErrGitopsWritebackRepoNotFound:  "Dieses Git-Repository wurde nicht gefunden",
		ErrGitopsWritebackStackNotFound: "Dieser Stack wurde nicht gefunden oder wird nicht von McHarbor verwaltet",
		ErrGitopsWritebackOff:           "Das Zurückschreiben ist für diesen Stack ausgeschaltet",
		ErrGitopsWritebackConflict:      "Der Branch hat sich auf dem Remote seit dem erfassten Commit dieses Stacks bewegt; es wurde nichts gepusht",
		ErrGitopsWritebackFailed:        "Das Committen der Änderung nach Git ist fehlgeschlagen",
		ErrGitopsWritebackUnavailable:   "Das Zurückschreiben nach Git ist auf diesem Server nicht verfügbar",
		ErrGitopsWritebackPinnedValue:   "Die Compose-Datei enthält einen Vertrauensanker von McHarbor und kann nicht committet werden",
		ErrGitopsWritebackSaveFailed:    "Die Git-Quelleinstellungen konnten nicht gespeichert werden",
	},
	i18n.ES: {
		ErrGitopsWritebackNotLinked:     "Esta pila no está vinculada a un repositorio Git",
		ErrGitopsWritebackInvalid:       "La configuración del origen Git no es válida: revisa el modo de escritura, la rama y las rutas",
		ErrGitopsWritebackRepoNotFound:  "No se encontró ese repositorio Git",
		ErrGitopsWritebackStackNotFound: "No se encontró esa pila o no la gestiona McHarbor",
		ErrGitopsWritebackOff:           "La escritura en Git está desactivada para esta pila",
		ErrGitopsWritebackConflict:      "La rama avanzó en el remoto desde el commit registrado de esta pila; no se envió nada",
		ErrGitopsWritebackFailed:        "Falló el commit del cambio en Git",
		ErrGitopsWritebackUnavailable:   "La escritura en Git no está disponible en este servidor",
		ErrGitopsWritebackPinnedValue:   "El archivo compose contiene un valor raíz de confianza de McHarbor y no se puede confirmar",
		ErrGitopsWritebackSaveFailed:    "No se pudo guardar la configuración del origen Git",
	},
	i18n.FR: {
		ErrGitopsWritebackNotLinked:     "Cette pile n'est liée à aucun dépôt Git",
		ErrGitopsWritebackInvalid:       "Les paramètres de la source Git ne sont pas valides : vérifiez le mode de réécriture, la branche et les chemins",
		ErrGitopsWritebackRepoNotFound:  "Ce dépôt Git est introuvable",
		ErrGitopsWritebackStackNotFound: "Cette pile est introuvable ou n'est pas gérée par McHarbor",
		ErrGitopsWritebackOff:           "La réécriture vers Git est désactivée pour cette pile",
		ErrGitopsWritebackConflict:      "La branche a avancé sur le dépôt distant depuis le commit enregistré de cette pile ; rien n'a été poussé",
		ErrGitopsWritebackFailed:        "L'enregistrement de la modification dans Git a échoué",
		ErrGitopsWritebackUnavailable:   "La réécriture vers Git n'est pas disponible sur ce serveur",
		ErrGitopsWritebackPinnedValue:   "Le fichier compose contient une valeur racine de confiance de McHarbor et ne peut pas être enregistré",
		ErrGitopsWritebackSaveFailed:    "Impossible d'enregistrer les paramètres de la source Git",
	},
	i18n.PT: {
		ErrGitopsWritebackNotLinked:     "Esta stack não está vinculada a um repositório Git",
		ErrGitopsWritebackInvalid:       "As configurações da origem Git não são válidas: verifique o modo de gravação, o branch e os caminhos",
		ErrGitopsWritebackRepoNotFound:  "Esse repositório Git não foi encontrado",
		ErrGitopsWritebackStackNotFound: "Essa stack não foi encontrada ou não é gerenciada pelo McHarbor",
		ErrGitopsWritebackOff:           "A gravação no Git está desativada para esta stack",
		ErrGitopsWritebackConflict:      "O branch avançou no remoto desde o commit registrado desta stack; nada foi enviado",
		ErrGitopsWritebackFailed:        "Falha ao registrar a alteração no Git",
		ErrGitopsWritebackUnavailable:   "A gravação no Git não está disponível neste servidor",
		ErrGitopsWritebackPinnedValue:   "O arquivo compose contém um valor raiz de confiança do McHarbor e não pode ser registrado",
		ErrGitopsWritebackSaveFailed:    "Não foi possível salvar as configurações da origem Git",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("gitops", gitopsWritebackMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
