// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package customnodes

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrCustomNodeListFailed   i18n.MsgCode = "err.custom_node.list_failed"
	ErrCustomNodeNotFound     i18n.MsgCode = "err.custom_node.not_found"
	ErrCustomNodeKeyRequired  i18n.MsgCode = "err.custom_node.key_required"
	ErrCustomNodeKeyExists    i18n.MsgCode = "err.custom_node.key_exists"
	ErrCustomNodeCreateFailed i18n.MsgCode = "err.custom_node.create_failed"
	ErrCustomNodeUpdateFailed i18n.MsgCode = "err.custom_node.update_failed"
	ErrCustomNodeDeleteFailed i18n.MsgCode = "err.custom_node.delete_failed"
	ErrCustomNodeCodeRequired i18n.MsgCode = "err.custom_node.code_required"
	MsgCustomNodeCreated      i18n.MsgCode = "msg.custom_node.created"
	MsgCustomNodeUpdated      i18n.MsgCode = "msg.custom_node.updated"
	MsgCustomNodeDeleted      i18n.MsgCode = "msg.custom_node.deleted"
)

// customnodesMessages holds the six translations of every code above.
var customnodesMessages = i18n.Messages{
	i18n.EN: {
		ErrCustomNodeListFailed:   "Failed to list custom nodes",
		ErrCustomNodeNotFound:     "Custom node not found",
		ErrCustomNodeKeyRequired:  "Custom node key is required",
		ErrCustomNodeKeyExists:    "A custom node with this key already exists",
		ErrCustomNodeCreateFailed: "Failed to create custom node",
		ErrCustomNodeUpdateFailed: "Failed to update custom node",
		ErrCustomNodeDeleteFailed: "Failed to delete custom node",
		ErrCustomNodeCodeRequired: "Script code is required",
		MsgCustomNodeCreated:      "Custom node created",
		MsgCustomNodeUpdated:      "Custom node updated",
		MsgCustomNodeDeleted:      "Custom node deleted",
	},
	i18n.NL: {
		ErrCustomNodeListFailed:   "Kan aangepaste knooppunten niet ophalen",
		ErrCustomNodeNotFound:     "Aangepast knooppunt niet gevonden",
		ErrCustomNodeKeyRequired:  "Knooppuntsleutel is vereist",
		ErrCustomNodeKeyExists:    "Aangepast knooppunt met deze sleutel bestaat al",
		ErrCustomNodeCreateFailed: "Kan aangepast knooppunt niet aanmaken",
		ErrCustomNodeUpdateFailed: "Kan aangepast knooppunt niet bijwerken",
		ErrCustomNodeDeleteFailed: "Kan aangepast knooppunt niet verwijderen",
		ErrCustomNodeCodeRequired: "Scriptcode is vereist",
		MsgCustomNodeCreated:      "Aangepast knooppunt aangemaakt",
		MsgCustomNodeUpdated:      "Aangepast knooppunt bijgewerkt",
		MsgCustomNodeDeleted:      "Aangepast knooppunt verwijderd",
	},
	i18n.DE: {
		ErrCustomNodeListFailed:   "Benutzerdefinierte Knoten konnten nicht aufgelistet werden",
		ErrCustomNodeNotFound:     "Benutzerdefinierter Knoten nicht gefunden",
		ErrCustomNodeKeyRequired:  "Knotenschlüssel ist erforderlich",
		ErrCustomNodeKeyExists:    "Benutzerdefinierter Knoten mit diesem Schlüssel existiert bereits",
		ErrCustomNodeCreateFailed: "Benutzerdefinierter Knoten konnte nicht erstellt werden",
		ErrCustomNodeUpdateFailed: "Benutzerdefinierter Knoten konnte nicht aktualisiert werden",
		ErrCustomNodeDeleteFailed: "Benutzerdefinierter Knoten konnte nicht gelöscht werden",
		ErrCustomNodeCodeRequired: "Skriptcode ist erforderlich",
		MsgCustomNodeCreated:      "Benutzerdefinierter Knoten erstellt",
		MsgCustomNodeUpdated:      "Benutzerdefinierter Knoten aktualisiert",
		MsgCustomNodeDeleted:      "Benutzerdefinierter Knoten gelöscht",
	},
	i18n.ES: {
		ErrCustomNodeListFailed:   "No se pudieron enumerar los nodos personalizados",
		ErrCustomNodeNotFound:     "Nodo personalizado no encontrado",
		ErrCustomNodeKeyRequired:  "Se requiere una clave de nodo personalizada",
		ErrCustomNodeKeyExists:    "Ya existe un nodo personalizado con esta clave",
		ErrCustomNodeCreateFailed: "No se pudo crear el nodo personalizado",
		ErrCustomNodeUpdateFailed: "No se pudo actualizar el nodo personalizado",
		ErrCustomNodeDeleteFailed: "No se pudo eliminar el nodo personalizado",
		ErrCustomNodeCodeRequired: "Se requiere código de script",
		MsgCustomNodeCreated:      "Nodo personalizado creado",
		MsgCustomNodeUpdated:      "Nodo personalizado actualizado",
		MsgCustomNodeDeleted:      "Nodo personalizado eliminado",
	},
	i18n.FR: {
		ErrCustomNodeListFailed:   "Échec de la liste des nœuds personnalisés",
		ErrCustomNodeNotFound:     "Nœud personnalisé introuvable",
		ErrCustomNodeKeyRequired:  "Une clé de nœud personnalisée est requise",
		ErrCustomNodeKeyExists:    "Un nœud personnalisé avec cette clé existe déjà",
		ErrCustomNodeCreateFailed: "Échec de la création du nœud personnalisé",
		ErrCustomNodeUpdateFailed: "Échec de la mise à jour du nœud personnalisé",
		ErrCustomNodeDeleteFailed: "Échec de la suppression du nœud personnalisé",
		ErrCustomNodeCodeRequired: "Le code du script est requis",
		MsgCustomNodeCreated:      "Nœud personnalisé créé",
		MsgCustomNodeUpdated:      "Nœud personnalisé mis à jour",
		MsgCustomNodeDeleted:      "Nœud personnalisé supprimé",
	},
	i18n.PT: {
		ErrCustomNodeListFailed:   "Falha ao listar nós personalizados",
		ErrCustomNodeNotFound:     "Nó personalizado não encontrado",
		ErrCustomNodeKeyRequired:  "A chave do nó personalizado é obrigatória",
		ErrCustomNodeKeyExists:    "Já existe um nó personalizado com esta chave",
		ErrCustomNodeCreateFailed: "Falha ao criar nó personalizado",
		ErrCustomNodeUpdateFailed: "Falha ao atualizar o nó personalizado",
		ErrCustomNodeDeleteFailed: "Falha ao excluir o nó personalizado",
		ErrCustomNodeCodeRequired: "O código do script é obrigatório",
		MsgCustomNodeCreated:      "Nó personalizado criado",
		MsgCustomNodeUpdated:      "Nó personalizado atualizado",
		MsgCustomNodeDeleted:      "Nó personalizado excluído",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("custom_nodes", customnodesMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
