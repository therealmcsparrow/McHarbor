// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package users

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrUserListFailed                 i18n.MsgCode = "err.user.list_failed"
	ErrUserCreateFailed               i18n.MsgCode = "err.user.create_failed"
	ErrUserCreateNoDefault            i18n.MsgCode = "err.user.create_no_default_role"
	ErrUserUpdateFailed               i18n.MsgCode = "err.user.update_failed"
	ErrUserSelfDelete                 i18n.MsgCode = "err.user.self_delete"
	ErrUserPasswordRequired           i18n.MsgCode = "err.user.password_required"
	ErrUserPasswordIncorrect          i18n.MsgCode = "err.user.password_incorrect"
	MsgUserPasswordUpdated            i18n.MsgCode = "msg.user.password_updated"
	ErrUserRoleAssignFailed           i18n.MsgCode = "err.user_role.assign_failed"
	ErrUserRoleUnassignFailed         i18n.MsgCode = "err.user_role.unassign_failed"
	ErrUserRoleListFailed             i18n.MsgCode = "err.user_role.list_failed"
	MsgUserRoleAssigned               i18n.MsgCode = "msg.user_role.assigned"
	MsgUserRoleUnassigned             i18n.MsgCode = "msg.user_role.unassigned"
	ErrUserGroupListFailed            i18n.MsgCode = "err.user_group.list_failed"
	ErrPasswordResetInvalid           i18n.MsgCode = "err.password_reset.invalid"
	ErrPasswordResetExpired           i18n.MsgCode = "err.password_reset.expired"
	ErrPasswordResetConsumed          i18n.MsgCode = "err.password_reset.consumed"
	ErrPasswordResetFailed            i18n.MsgCode = "err.password_reset.failed"
	ErrCodeUserAlreadyDisabled        i18n.MsgCode = "err.user.already_disabled"
	ErrCodeUserNotDisabled            i18n.MsgCode = "err.user.not_disabled"
	ErrUserLastAdmin                  i18n.MsgCode = "err.user.last_admin"
	ErrCodeUserIdentityProviderLocked i18n.MsgCode = "err.user.identity_provider_locked"
	ErrUserSessionListFailed          i18n.MsgCode = "err.user.session_list_failed"
	ErrUserSessionRevokeFailed        i18n.MsgCode = "err.user.session_revoke_failed"
	ErrUserSignInListFailed           i18n.MsgCode = "err.user.signin_list_failed"
	MsgUserDisabled                   i18n.MsgCode = "msg.user.disabled"
	MsgUserEnabled                    i18n.MsgCode = "msg.user.enabled"
	MsgUserUnlocked                   i18n.MsgCode = "msg.user.unlocked"
	MsgUserForceReset                 i18n.MsgCode = "msg.user.force_reset"
	MsgUserSessionRevoked             i18n.MsgCode = "msg.user.session_revoked"
)

// usersMessages holds the six translations of every code above.
var usersMessages = i18n.Messages{
	i18n.EN: {
		ErrUserListFailed:                 "Failed to list users",
		ErrUserCreateFailed:               "Failed to create user",
		ErrUserCreateNoDefault:            "No default role is configured",
		ErrUserUpdateFailed:               "Failed to update user",
		ErrUserSelfDelete:                 "Cannot delete your own account",
		ErrUserPasswordRequired:           "New password is required",
		ErrUserPasswordIncorrect:          "Current password is incorrect",
		MsgUserPasswordUpdated:            "Password updated",
		ErrUserRoleAssignFailed:           "Failed to assign role",
		ErrUserRoleUnassignFailed:         "Failed to unassign role",
		ErrUserRoleListFailed:             "Failed to list user roles",
		MsgUserRoleAssigned:               "Role assigned to user",
		MsgUserRoleUnassigned:             "Role unassigned from user",
		ErrUserGroupListFailed:            "Failed to list user groups",
		ErrPasswordResetInvalid:           "This password reset link is not valid",
		ErrPasswordResetExpired:           "This password reset link has expired",
		ErrPasswordResetConsumed:          "This password reset link has already been used",
		ErrPasswordResetFailed:            "Could not reset the password. Please request a new link",
		ErrCodeUserAlreadyDisabled:        "The user is already disabled",
		ErrCodeUserNotDisabled:            "The user is not disabled",
		ErrUserLastAdmin:                  "The last administrator cannot be removed",
		ErrCodeUserIdentityProviderLocked: "This account is managed by an identity provider",
		ErrUserSessionListFailed:          "Failed to list the sessions",
		ErrUserSessionRevokeFailed:        "Failed to revoke the session",
		ErrUserSignInListFailed:           "Failed to list the sign-in history",
		MsgUserDisabled:                   "User disabled",
		MsgUserEnabled:                    "User enabled",
		MsgUserUnlocked:                   "User unlocked",
		MsgUserForceReset:                 "The user must reset their password at next sign-in",
		MsgUserSessionRevoked:             "Session revoked",
	},
	i18n.NL: { //nolint:gosec // G101: i18n message text, not a credential
		ErrUserListFailed:                 "Kan gebruikers niet ophalen",
		ErrUserCreateFailed:               "Kan gebruiker niet aanmaken",
		ErrUserCreateNoDefault:            "Er is geen standaardrol geconfigureerd",
		ErrUserUpdateFailed:               "Kan gebruiker niet bijwerken",
		ErrUserSelfDelete:                 "Kan uw eigen account niet verwijderen",
		ErrUserPasswordRequired:           "Nieuw wachtwoord is vereist",
		ErrUserPasswordIncorrect:          "Huidig wachtwoord is onjuist",
		MsgUserPasswordUpdated:            "Wachtwoord bijgewerkt",
		ErrUserRoleAssignFailed:           "Kan rol niet toewijzen",
		ErrUserRoleUnassignFailed:         "Kan rol niet ontkoppelen",
		ErrUserRoleListFailed:             "Kan gebruikersrollen niet ophalen",
		MsgUserRoleAssigned:               "Rol toegewezen aan gebruiker",
		MsgUserRoleUnassigned:             "Rol ontkoppeld van gebruiker",
		ErrUserGroupListFailed:            "Kan gebruikersgroepen niet ophalen",
		ErrPasswordResetInvalid:           "Deze link voor wachtwoordherstel is ongeldig",
		ErrPasswordResetExpired:           "Deze link voor wachtwoordherstel is verlopen",
		ErrPasswordResetConsumed:          "Deze link voor wachtwoordherstel is al gebruikt",
		ErrPasswordResetFailed:            "Wachtwoord opnieuw instellen mislukt. Vraag een nieuwe link aan",
		ErrCodeUserAlreadyDisabled:        "De gebruiker is al uitgeschakeld",
		ErrCodeUserNotDisabled:            "De gebruiker is niet uitgeschakeld",
		ErrUserLastAdmin:                  "De laatste beheerder kan niet worden verwijderd",
		ErrCodeUserIdentityProviderLocked: "Dit account wordt beheerd door een identiteitsprovider",
		ErrUserSessionListFailed:          "Ophalen van de sessies mislukt",
		ErrUserSessionRevokeFailed:        "Intrekken van de sessie mislukt",
		ErrUserSignInListFailed:           "Ophalen van de aanmeldgeschiedenis mislukt",
		MsgUserDisabled:                   "Gebruiker uitgeschakeld",
		MsgUserEnabled:                    "Gebruiker ingeschakeld",
		MsgUserUnlocked:                   "Gebruiker ontgrendeld",
		MsgUserForceReset:                 "De gebruiker moet bij de volgende aanmelding het wachtwoord opnieuw instellen",
		MsgUserSessionRevoked:             "Sessie ingetrokken",
	},
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
		ErrUserListFailed:                 "Benutzer konnten nicht aufgelistet werden",
		ErrUserCreateFailed:               "Benutzer konnte nicht erstellt werden",
		ErrUserCreateNoDefault:            "Es ist keine Standardrolle konfiguriert",
		ErrUserUpdateFailed:               "Benutzer konnte nicht aktualisiert werden",
		ErrUserSelfDelete:                 "Das eigene Konto kann nicht gel\u00f6scht werden",
		ErrUserPasswordRequired:           "Neues Passwort ist erforderlich",
		ErrUserPasswordIncorrect:          "Aktuelles Passwort ist falsch",
		MsgUserPasswordUpdated:            "Passwort aktualisiert",
		ErrUserRoleAssignFailed:           "Rolle konnte nicht zugewiesen werden",
		ErrUserRoleUnassignFailed:         "Rolle konnte nicht entfernt werden",
		ErrUserRoleListFailed:             "Benutzerrollen konnten nicht aufgelistet werden",
		MsgUserRoleAssigned:               "Rolle dem Benutzer zugewiesen",
		MsgUserRoleUnassigned:             "Rolle vom Benutzer entfernt",
		ErrUserGroupListFailed:            "Benutzergruppen konnten nicht aufgelistet werden",
		ErrPasswordResetInvalid:           "Dieser Link zum Zurücksetzen des Passworts ist ungültig",
		ErrPasswordResetExpired:           "Dieser Link zum Zurücksetzen des Passworts ist abgelaufen",
		ErrPasswordResetConsumed:          "Dieser Link zum Zurücksetzen des Passworts wurde bereits verwendet",
		ErrPasswordResetFailed:            "Das Passwort konnte nicht zurückgesetzt werden. Bitte fordern Sie einen neuen Link an",
		ErrCodeUserAlreadyDisabled:        "Der Benutzer ist bereits deaktiviert",
		ErrCodeUserNotDisabled:            "Der Benutzer ist nicht deaktiviert",
		ErrUserLastAdmin:                  "Der letzte Administrator kann nicht entfernt werden",
		ErrCodeUserIdentityProviderLocked: "Dieses Konto wird von einem Identitätsanbieter verwaltet",
		ErrUserSessionListFailed:          "Abrufen der Sitzungen fehlgeschlagen",
		ErrUserSessionRevokeFailed:        "Widerrufen der Sitzung fehlgeschlagen",
		ErrUserSignInListFailed:           "Abrufen des Anmeldeverlaufs fehlgeschlagen",
		MsgUserDisabled:                   "Benutzer deaktiviert",
		MsgUserEnabled:                    "Benutzer aktiviert",
		MsgUserUnlocked:                   "Benutzer entsperrt",
		MsgUserForceReset:                 "Der Benutzer muss das Passwort bei der nächsten Anmeldung zurücksetzen",
		MsgUserSessionRevoked:             "Sitzung widerrufen",
	},
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
		ErrUserListFailed:                 "No se pudieron enumerar los usuarios",
		ErrUserCreateFailed:               "No se pudo crear el usuario",
		ErrUserCreateNoDefault:            "No hay un rol predeterminado configurado",
		ErrUserUpdateFailed:               "No se pudo actualizar el usuario",
		ErrUserSelfDelete:                 "No puedes eliminar tu propia cuenta",
		ErrUserPasswordRequired:           "Se requiere nueva contraseña",
		ErrUserPasswordIncorrect:          "La contraseña actual es incorrecta",
		MsgUserPasswordUpdated:            "Contraseña actualizada",
		ErrUserRoleAssignFailed:           "No se pudo asignar el rol",
		ErrUserRoleUnassignFailed:         "No se pudo cancelar la asignación del rol",
		ErrUserRoleListFailed:             "No se pudieron enumerar los roles de usuario",
		MsgUserRoleAssigned:               "Rol asignado al usuario",
		MsgUserRoleUnassigned:             "Rol no asignado al usuario",
		ErrUserGroupListFailed:            "No se pudieron enumerar los grupos de usuarios",
		ErrPasswordResetInvalid:           "Este enlace para restablecer la contraseña no es válido",
		ErrPasswordResetExpired:           "Este enlace para restablecer la contraseña ha caducado",
		ErrPasswordResetConsumed:          "Este enlace para restablecer la contraseña ya se ha utilizado",
		ErrPasswordResetFailed:            "No se pudo restablecer la contraseña. Solicite un enlace nuevo",
		ErrCodeUserAlreadyDisabled:        "El usuario ya está desactivado",
		ErrCodeUserNotDisabled:            "El usuario no está desactivado",
		ErrUserLastAdmin:                  "No se puede eliminar al último administrador",
		ErrCodeUserIdentityProviderLocked: "Esta cuenta la gestiona un proveedor de identidad",
		ErrUserSessionListFailed:          "No se pudieron listar las sesiones",
		ErrUserSessionRevokeFailed:        "No se pudo revocar la sesión",
		ErrUserSignInListFailed:           "No se pudo listar el historial de inicios de sesión",
		MsgUserDisabled:                   "Usuario desactivado",
		MsgUserEnabled:                    "Usuario activado",
		MsgUserUnlocked:                   "Usuario desbloqueado",
		MsgUserForceReset:                 "El usuario deberá restablecer su contraseña en el próximo inicio de sesión",
		MsgUserSessionRevoked:             "Sesión revocada",
	},
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
		ErrUserListFailed:                 "Échec de la liste des utilisateurs",
		ErrUserCreateFailed:               "Échec de la création de l'utilisateur",
		ErrUserCreateNoDefault:            "Aucun rôle par défaut n’est configuré",
		ErrUserUpdateFailed:               "Échec de la mise à jour de l'utilisateur",
		ErrUserSelfDelete:                 "Impossible de supprimer votre propre compte",
		ErrUserPasswordRequired:           "Un nouveau mot de passe est requis",
		ErrUserPasswordIncorrect:          "Le mot de passe actuel est incorrect",
		MsgUserPasswordUpdated:            "Mot de passe mis à jour",
		ErrUserRoleAssignFailed:           "Échec de l'attribution du rôle",
		ErrUserRoleUnassignFailed:         "Échec de l'annulation de l'attribution du rôle",
		ErrUserRoleListFailed:             "Échec de la liste des rôles d'utilisateur",
		MsgUserRoleAssigned:               "Rôle attribué à l'utilisateur",
		MsgUserRoleUnassigned:             "Rôle non attribué par l'utilisateur",
		ErrUserGroupListFailed:            "Échec de la liste des groupes d'utilisateurs",
		ErrPasswordResetInvalid:           "Ce lien de réinitialisation du mot de passe n'est pas valide",
		ErrPasswordResetExpired:           "Ce lien de réinitialisation du mot de passe a expiré",
		ErrPasswordResetConsumed:          "Ce lien de réinitialisation du mot de passe a déjà été utilisé",
		ErrPasswordResetFailed:            "Impossible de réinitialiser le mot de passe. Veuillez demander un nouveau lien",
		ErrCodeUserAlreadyDisabled:        "L'utilisateur est déjà désactivé",
		ErrCodeUserNotDisabled:            "L'utilisateur n'est pas désactivé",
		ErrUserLastAdmin:                  "Le dernier administrateur ne peut pas être supprimé",
		ErrCodeUserIdentityProviderLocked: "Ce compte est géré par un fournisseur d’identité",
		ErrUserSessionListFailed:          "Échec du listage des sessions",
		ErrUserSessionRevokeFailed:        "Échec de la révocation de la session",
		ErrUserSignInListFailed:           "Échec du listage de l'historique des connexions",
		MsgUserDisabled:                   "Utilisateur désactivé",
		MsgUserEnabled:                    "Utilisateur activé",
		MsgUserUnlocked:                   "Utilisateur déverrouillé",
		MsgUserForceReset:                 "L’utilisateur devra réinitialiser son mot de passe à la prochaine connexion",
		MsgUserSessionRevoked:             "Session révoquée",
	},
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
		ErrUserListFailed:                 "Falha ao listar usuários",
		ErrUserCreateFailed:               "Falha ao criar usuário",
		ErrUserCreateNoDefault:            "Não existe um perfil predefinido configurado",
		ErrUserUpdateFailed:               "Falha ao atualizar o usuário",
		ErrUserSelfDelete:                 "Não é possível excluir sua própria conta",
		ErrUserPasswordRequired:           "Nova senha é necessária",
		ErrUserPasswordIncorrect:          "A senha atual está incorreta",
		MsgUserPasswordUpdated:            "Senha atualizada",
		ErrUserRoleAssignFailed:           "Falha ao atribuir função",
		ErrUserRoleUnassignFailed:         "Falha ao cancelar atribuição da função",
		ErrUserRoleListFailed:             "Falha ao listar funções de usuário",
		MsgUserRoleAssigned:               "Função atribuída ao usuário",
		MsgUserRoleUnassigned:             "Função não atribuída ao usuário",
		ErrUserGroupListFailed:            "Falha ao listar grupos de usuários",
		ErrPasswordResetInvalid:           "Este link de redefinição de senha não é válido",
		ErrPasswordResetExpired:           "Este link de redefinição de senha expirou",
		ErrPasswordResetConsumed:          "Este link de redefinição de senha já foi utilizado",
		ErrPasswordResetFailed:            "Não foi possível redefinir a senha. Solicite um novo link",
		ErrCodeUserAlreadyDisabled:        "O utilizador já está desativado",
		ErrCodeUserNotDisabled:            "O utilizador não está desativado",
		ErrUserLastAdmin:                  "O último administrador não pode ser removido",
		ErrCodeUserIdentityProviderLocked: "Esta conta é gerida por um fornecedor de identidade",
		ErrUserSessionListFailed:          "Falha ao listar as sessões",
		ErrUserSessionRevokeFailed:        "Falha ao revogar a sessão",
		ErrUserSignInListFailed:           "Falha ao listar o histórico de inícios de sessão",
		MsgUserDisabled:                   "Utilizador desativado",
		MsgUserEnabled:                    "Utilizador ativado",
		MsgUserUnlocked:                   "Utilizador desbloqueado",
		MsgUserForceReset:                 "O utilizador terá de repor a palavra-passe no próximo início de sessão",
		MsgUserSessionRevoked:             "Sessão revogada",
	},
}

// ErrUserWorkloadPrincipalRoles refuses a role change on a workload identity principal.
const ErrUserWorkloadPrincipalRoles i18n.MsgCode = "err.user_role.workload_principal"

// workloadMessages holds the six translations of the code above.
var workloadMessages = i18n.Messages{
	i18n.EN: {ErrUserWorkloadPrincipalRoles: "This account belongs to a workload identity trust policy; change its roles by editing the policy under Security → API keys"},
	i18n.NL: {ErrUserWorkloadPrincipalRoles: "Dit account hoort bij een vertrouwensbeleid voor workload-identiteit; wijzig de rollen door het beleid te bewerken onder Beveiliging → API-sleutels"},
	i18n.DE: {ErrUserWorkloadPrincipalRoles: "Dieses Konto gehört zu einer Vertrauensrichtlinie für Workload-Identität; ändern Sie seine Rollen, indem Sie die Richtlinie unter Sicherheit → API-Schlüssel bearbeiten"},
	i18n.ES: {ErrUserWorkloadPrincipalRoles: "Esta cuenta pertenece a una política de confianza de identidad de carga de trabajo; cambie sus roles editando la política en Seguridad → Claves API"},
	i18n.FR: {ErrUserWorkloadPrincipalRoles: "Ce compte appartient à une politique de confiance d'identité de charge de travail ; modifiez ses rôles en éditant la politique sous Sécurité → Clés API"},
	i18n.PT: {ErrUserWorkloadPrincipalRoles: "Esta conta pertence a uma política de confiança de identidade de carga de trabalho; altere as funções editando a política em Segurança → Chaves API"},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("users", usersMessages, workloadMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
