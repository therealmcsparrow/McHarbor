// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package git

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrGitFailed i18n.MsgCode = "err.git.failed"
	// ErrGitSyncFailed is returned when a clone or fetch fails. The real
	// transport error is logged server-side and never sent to the client.
	ErrGitSyncFailed i18n.MsgCode = "err.git.sync_failed"
	// ErrGitAuthUnsupported names the one failure a user can act on: the
	// repository asks for an auth type the sync does not implement yet.
	ErrGitAuthUnsupported i18n.MsgCode = "err.git.auth_unsupported"
	ErrGitNotFound        i18n.MsgCode = "err.git.not_found"
	ErrGitListFailed      i18n.MsgCode = "err.git.list_failed"
	ErrGitCreateFailed    i18n.MsgCode = "err.git.create_failed"
	ErrGitUpdateFailed    i18n.MsgCode = "err.git.update_failed"
	ErrGitNameRequired    i18n.MsgCode = "err.git.name_required"
	ErrGitUrlRequired     i18n.MsgCode = "err.git.url_required"
)

// gitBaseMessages holds the six translations of every code above.
var gitBaseMessages = i18n.Messages{
	i18n.EN: {
		ErrGitFailed:          "Git operation failed",
		ErrGitSyncFailed:      "Repository sync failed.",
		ErrGitAuthUnsupported: "That authentication type is not supported for sync yet.",
		ErrGitNotFound:        "Git repository not found",
		ErrGitListFailed:      "Failed to list Git repositories",
		ErrGitCreateFailed:    "Failed to create Git repository",
		ErrGitUpdateFailed:    "Failed to update Git repository",
		ErrGitNameRequired:    "Repository name is required",
		ErrGitUrlRequired:     "Repository URL is required",
	},
	i18n.NL: {
		ErrGitFailed:          "Git-bewerking mislukt",
		ErrGitSyncFailed:      "Repository-synchronisatie is mislukt.",
		ErrGitAuthUnsupported: "Dat authenticatietype wordt nog niet ondersteund bij synchroniseren.",
		ErrGitNotFound:        "Git-repository niet gevonden",
		ErrGitListFailed:      "Kan Git-repositories niet ophalen",
		ErrGitCreateFailed:    "Kan Git-repository niet aanmaken",
		ErrGitUpdateFailed:    "Kan Git-repository niet bijwerken",
		ErrGitNameRequired:    "Repositorynaam is vereist",
		ErrGitUrlRequired:     "Repository-URL is vereist",
	},
	i18n.DE: {
		ErrGitFailed:          "Git-Vorgang fehlgeschlagen",
		ErrGitSyncFailed:      "Die Repository-Synchronisation ist fehlgeschlagen.",
		ErrGitAuthUnsupported: "Dieser Authentifizierungstyp wird bei der Synchronisation noch nicht unterstützt.",
		ErrGitNotFound:        "Git-Repository nicht gefunden",
		ErrGitListFailed:      "Git-Repositories konnten nicht aufgelistet werden",
		ErrGitCreateFailed:    "Git-Repository konnte nicht erstellt werden",
		ErrGitUpdateFailed:    "Git-Repository konnte nicht aktualisiert werden",
		ErrGitNameRequired:    "Repository-Name ist erforderlich",
		ErrGitUrlRequired:     "Repository-URL ist erforderlich",
	},
	i18n.ES: {
		ErrGitFailed:          "La operación de Git falló",
		ErrGitSyncFailed:      "La sincronización del repositorio ha fallado.",
		ErrGitAuthUnsupported: "Ese tipo de autenticación todavía no se admite en la sincronización.",
		ErrGitNotFound:        "Repositorio Git no encontrado",
		ErrGitListFailed:      "No se pudieron enumerar los repositorios de Git",
		ErrGitCreateFailed:    "No se pudo crear el repositorio Git",
		ErrGitUpdateFailed:    "No se pudo actualizar el repositorio de Git",
		ErrGitNameRequired:    "El nombre del repositorio es obligatorio.",
		ErrGitUrlRequired:     "La URL del repositorio es obligatoria",
	},
	i18n.FR: {
		ErrGitFailed:          "L'opération Git a échoué",
		ErrGitSyncFailed:      "La synchronisation du dépôt a échoué.",
		ErrGitAuthUnsupported: "Ce type d'authentification n'est pas encore pris en charge pour la synchronisation.",
		ErrGitNotFound:        "Dépôt Git introuvable",
		ErrGitListFailed:      "Échec de la liste des référentiels Git",
		ErrGitCreateFailed:    "Échec de la création du référentiel Git",
		ErrGitUpdateFailed:    "Échec de la mise à jour du référentiel Git",
		ErrGitNameRequired:    "Le nom du référentiel est requis",
		ErrGitUrlRequired:     "L'URL du référentiel est requise",
	},
	i18n.PT: {
		ErrGitFailed:          "Falha na operação do Git",
		ErrGitSyncFailed:      "A sincronização do repositório falhou.",
		ErrGitAuthUnsupported: "Esse tipo de autenticação ainda não é suportado na sincronização.",
		ErrGitNotFound:        "Repositório Git não encontrado",
		ErrGitListFailed:      "Falha ao listar repositórios Git",
		ErrGitCreateFailed:    "Falha ao criar repositório Git",
		ErrGitUpdateFailed:    "Falha ao atualizar o repositório Git",
		ErrGitNameRequired:    "O nome do repositório é obrigatório",
		ErrGitUrlRequired:     "A URL do repositório é obrigatória",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("git", gitBaseMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
