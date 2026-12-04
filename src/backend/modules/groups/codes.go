// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package groups

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrGroupNotFound       i18n.MsgCode = "err.group.not_found"
	ErrGroupListFailed     i18n.MsgCode = "err.group.list_failed"
	ErrGroupCreateFailed   i18n.MsgCode = "err.group.create_failed"
	ErrGroupUpdateFailed   i18n.MsgCode = "err.group.update_failed"
	ErrGroupRemoveFailed   i18n.MsgCode = "err.group.remove_failed"
	ErrGroupNameRequired   i18n.MsgCode = "err.group.name_required"
	ErrGroupNameTaken      i18n.MsgCode = "err.group.name_taken"
	ErrGroupMemberExists   i18n.MsgCode = "err.group.member_exists"
	ErrGroupSystemLocked   i18n.MsgCode = "err.group.system_locked"
	MsgGroupMemberAdded    i18n.MsgCode = "msg.group.member_added"
	MsgGroupMemberRemoved  i18n.MsgCode = "msg.group.member_removed"
	MsgGroupRoleAssigned   i18n.MsgCode = "msg.group.role_assigned"
	MsgGroupRoleUnassigned i18n.MsgCode = "msg.group.role_unassigned"
)

// groupsMessages holds the six translations of every code above.
var groupsMessages = i18n.Messages{
	i18n.EN: {
		ErrGroupNotFound:       "Group not found",
		ErrGroupListFailed:     "Failed to list groups",
		ErrGroupCreateFailed:   "Failed to create group",
		ErrGroupUpdateFailed:   "Failed to update group",
		ErrGroupRemoveFailed:   "Failed to remove group",
		ErrGroupNameRequired:   "Group name is required",
		ErrGroupNameTaken:      "Group name already taken",
		ErrGroupMemberExists:   "User is already a member of this group",
		ErrGroupSystemLocked:   "System groups cannot be renamed or deleted",
		MsgGroupMemberAdded:    "Member added to group",
		MsgGroupMemberRemoved:  "Member removed from group",
		MsgGroupRoleAssigned:   "Role assigned to group",
		MsgGroupRoleUnassigned: "Role unassigned from group",
	},
	i18n.NL: {
		ErrGroupNotFound:       "Groep niet gevonden",
		ErrGroupListFailed:     "Kan groepen niet ophalen",
		ErrGroupCreateFailed:   "Kan groep niet aanmaken",
		ErrGroupUpdateFailed:   "Kan groep niet bijwerken",
		ErrGroupRemoveFailed:   "Kan groep niet verwijderen",
		ErrGroupNameRequired:   "Groepsnaam is vereist",
		ErrGroupNameTaken:      "Groepsnaam is al in gebruik",
		ErrGroupMemberExists:   "Gebruiker is al lid van deze groep",
		ErrGroupSystemLocked:   "Systeemgroepen kunnen niet worden hernoemd of verwijderd",
		MsgGroupMemberAdded:    "Lid toegevoegd aan groep",
		MsgGroupMemberRemoved:  "Lid verwijderd uit groep",
		MsgGroupRoleAssigned:   "Rol toegewezen aan groep",
		MsgGroupRoleUnassigned: "Rol ontkoppeld van groep",
	},
	i18n.DE: {
		ErrGroupNotFound:       "Gruppe nicht gefunden",
		ErrGroupListFailed:     "Gruppen konnten nicht aufgelistet werden",
		ErrGroupCreateFailed:   "Gruppe konnte nicht erstellt werden",
		ErrGroupUpdateFailed:   "Gruppe konnte nicht aktualisiert werden",
		ErrGroupRemoveFailed:   "Gruppe konnte nicht entfernt werden",
		ErrGroupNameRequired:   "Gruppenname ist erforderlich",
		ErrGroupNameTaken:      "Gruppenname ist bereits vergeben",
		ErrGroupMemberExists:   "Benutzer ist bereits Mitglied dieser Gruppe",
		ErrGroupSystemLocked:   "Systemgruppen können nicht umbenannt oder gelöscht werden",
		MsgGroupMemberAdded:    "Mitglied zur Gruppe hinzugefügt",
		MsgGroupMemberRemoved:  "Mitglied aus Gruppe entfernt",
		MsgGroupRoleAssigned:   "Rolle der Gruppe zugewiesen",
		MsgGroupRoleUnassigned: "Rolle von Gruppe entfernt",
	},
	i18n.ES: {
		ErrGroupNotFound:       "Grupo no encontrado",
		ErrGroupListFailed:     "No se pudieron enumerar los grupos",
		ErrGroupCreateFailed:   "No se pudo crear el grupo",
		ErrGroupUpdateFailed:   "No se pudo actualizar el grupo",
		ErrGroupRemoveFailed:   "No se pudo eliminar el grupo",
		ErrGroupNameRequired:   "El nombre del grupo es obligatorio.",
		ErrGroupNameTaken:      "El nombre del grupo ya está en uso.",
		ErrGroupMemberExists:   "El usuario ya es miembro de este grupo.",
		ErrGroupSystemLocked:   "Los grupos del sistema no se pueden cambiar de nombre ni eliminar",
		MsgGroupMemberAdded:    "Miembro agregado al grupo",
		MsgGroupMemberRemoved:  "Miembro eliminado del grupo",
		MsgGroupRoleAssigned:   "Rol asignado al grupo",
		MsgGroupRoleUnassigned: "Rol no asignado del grupo",
	},
	i18n.FR: {
		ErrGroupNotFound:       "Groupe introuvable",
		ErrGroupListFailed:     "Échec de la liste des groupes",
		ErrGroupCreateFailed:   "Échec de la création du groupe",
		ErrGroupUpdateFailed:   "Échec de la mise à jour du groupe",
		ErrGroupRemoveFailed:   "Échec de la suppression du groupe",
		ErrGroupNameRequired:   "Le nom du groupe est obligatoire",
		ErrGroupNameTaken:      "Nom du groupe déjà pris",
		ErrGroupMemberExists:   "L'utilisateur est déjà membre de ce groupe",
		ErrGroupSystemLocked:   "Les groupes système ne peuvent pas être renommés ou supprimés",
		MsgGroupMemberAdded:    "Membre ajouté au groupe",
		MsgGroupMemberRemoved:  "Membre supprimé du groupe",
		MsgGroupRoleAssigned:   "Rôle attribué au groupe",
		MsgGroupRoleUnassigned: "Rôle non attribué au groupe",
	},
	i18n.PT: {
		ErrGroupNotFound:       "Grupo não encontrado",
		ErrGroupListFailed:     "Falha ao listar grupos",
		ErrGroupCreateFailed:   "Falha ao criar grupo",
		ErrGroupUpdateFailed:   "Falha ao atualizar o grupo",
		ErrGroupRemoveFailed:   "Falha ao remover grupo",
		ErrGroupNameRequired:   "O nome do grupo é obrigatório",
		ErrGroupNameTaken:      "O nome do grupo já está em uso",
		ErrGroupMemberExists:   "O usuário já é membro deste grupo",
		ErrGroupSystemLocked:   "Os grupos de sistemas não podem ser renomeados ou excluídos",
		MsgGroupMemberAdded:    "Membro adicionado ao grupo",
		MsgGroupMemberRemoved:  "Membro removido do grupo",
		MsgGroupRoleAssigned:   "Função atribuída ao grupo",
		MsgGroupRoleUnassigned: "Função não atribuída do grupo",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("groups", groupsMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
