// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package roles

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrRoleListFailed   i18n.MsgCode = "err.role.list_failed"
	ErrRoleCreateFailed i18n.MsgCode = "err.role.create_failed"
	ErrRoleUpdateFailed i18n.MsgCode = "err.role.update_failed"
	ErrRoleRemoveFailed i18n.MsgCode = "err.role.remove_failed"
	ErrRoleNameRequired i18n.MsgCode = "err.role.name_required"
	ErrRoleNameTaken    i18n.MsgCode = "err.role.name_taken"
	ErrRoleSystemLocked i18n.MsgCode = "err.role.system_locked"
)

// rolesMessages holds the six translations of every code above.
var rolesMessages = i18n.Messages{
	i18n.EN: {
		ErrRoleListFailed:   "Failed to list roles",
		ErrRoleCreateFailed: "Failed to create role",
		ErrRoleUpdateFailed: "Failed to update role",
		ErrRoleRemoveFailed: "Failed to remove role",
		ErrRoleNameRequired: "Role name is required",
		ErrRoleNameTaken:    "Role name already taken",
		ErrRoleSystemLocked: "System roles cannot be modified or deleted",
	},
	i18n.NL: {
		ErrRoleListFailed:   "Kan rollen niet ophalen",
		ErrRoleCreateFailed: "Kan rol niet aanmaken",
		ErrRoleUpdateFailed: "Kan rol niet bijwerken",
		ErrRoleRemoveFailed: "Kan rol niet verwijderen",
		ErrRoleNameRequired: "Rolnaam is vereist",
		ErrRoleNameTaken:    "Rolnaam is al in gebruik",
		ErrRoleSystemLocked: "Systeemrollen kunnen niet worden gewijzigd of verwijderd",
	},
	i18n.DE: {
		ErrRoleListFailed:   "Rollen konnten nicht aufgelistet werden",
		ErrRoleCreateFailed: "Rolle konnte nicht erstellt werden",
		ErrRoleUpdateFailed: "Rolle konnte nicht aktualisiert werden",
		ErrRoleRemoveFailed: "Rolle konnte nicht entfernt werden",
		ErrRoleNameRequired: "Rollenname ist erforderlich",
		ErrRoleNameTaken:    "Rollenname ist bereits vergeben",
		ErrRoleSystemLocked: "Systemrollen können nicht geändert oder gelöscht werden",
	},
	i18n.ES: {
		ErrRoleListFailed:   "No se han podido enumerar los roles",
		ErrRoleCreateFailed: "No se pudo crear el rol",
		ErrRoleUpdateFailed: "No se pudo actualizar el rol",
		ErrRoleRemoveFailed: "No se pudo eliminar el rol",
		ErrRoleNameRequired: "El nombre del rol es obligatorio",
		ErrRoleNameTaken:    "Nombre del rol ya tomado",
		ErrRoleSystemLocked: "Los roles del sistema no se pueden modificar ni eliminar",
	},
	i18n.FR: {
		ErrRoleListFailed:   "Échec de la liste des rôles",
		ErrRoleCreateFailed: "Échec de la création du rôle",
		ErrRoleUpdateFailed: "Échec de la mise à jour du rôle",
		ErrRoleRemoveFailed: "Échec de la suppression du rôle",
		ErrRoleNameRequired: "Le nom du rôle est requis",
		ErrRoleNameTaken:    "Nom de rôle déjà pris",
		ErrRoleSystemLocked: "Les rôles système ne peuvent pas être modifiés ou supprimés",
	},
	i18n.PT: {
		ErrRoleListFailed:   "Falha ao listar funções",
		ErrRoleCreateFailed: "Falha ao criar função",
		ErrRoleUpdateFailed: "Falha ao atualizar a função",
		ErrRoleRemoveFailed: "Falha ao remover função",
		ErrRoleNameRequired: "O nome da função é obrigatório",
		ErrRoleNameTaken:    "Nome da função já utilizado",
		ErrRoleSystemLocked: "As funções do sistema não podem ser modificadas ou excluídas",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("roles", rolesMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
