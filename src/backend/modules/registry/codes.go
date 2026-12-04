// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package registry

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrRegistryFailed       i18n.MsgCode = "err.registry.failed"
	ErrRegistryNotFound     i18n.MsgCode = "err.registry.not_found"
	ErrRegistryListFailed   i18n.MsgCode = "err.registry.list_failed"
	ErrRegistryCreateFailed i18n.MsgCode = "err.registry.create_failed"
	ErrRegistryUpdateFailed i18n.MsgCode = "err.registry.update_failed"
	ErrRegistryRemoveFailed i18n.MsgCode = "err.registry.remove_failed"
	ErrRegistryNameRequired i18n.MsgCode = "err.registry.name_required"
	ErrRegistryUrlRequired  i18n.MsgCode = "err.registry.url_required"
)

// registryMessages holds the six translations of every code above.
var registryMessages = i18n.Messages{
	i18n.EN: {
		ErrRegistryFailed:       "Registry operation failed",
		ErrRegistryNotFound:     "Registry not found",
		ErrRegistryListFailed:   "Failed to list registries",
		ErrRegistryCreateFailed: "Failed to create registry",
		ErrRegistryUpdateFailed: "Failed to update registry",
		ErrRegistryRemoveFailed: "Failed to remove registry",
		ErrRegistryNameRequired: "Registry name is required",
		ErrRegistryUrlRequired:  "Registry URL is required",
	},
	i18n.NL: {
		ErrRegistryFailed:       "Registerbewerking mislukt",
		ErrRegistryNotFound:     "Register niet gevonden",
		ErrRegistryListFailed:   "Kan registers niet ophalen",
		ErrRegistryCreateFailed: "Kan register niet aanmaken",
		ErrRegistryUpdateFailed: "Kan register niet bijwerken",
		ErrRegistryRemoveFailed: "Kan register niet verwijderen",
		ErrRegistryNameRequired: "Registernaam is vereist",
		ErrRegistryUrlRequired:  "Register-URL is vereist",
	},
	i18n.DE: {
		ErrRegistryFailed:       "Registry-Vorgang fehlgeschlagen",
		ErrRegistryNotFound:     "Registry nicht gefunden",
		ErrRegistryListFailed:   "Registries konnten nicht aufgelistet werden",
		ErrRegistryCreateFailed: "Registry konnte nicht erstellt werden",
		ErrRegistryUpdateFailed: "Registry konnte nicht aktualisiert werden",
		ErrRegistryRemoveFailed: "Registry konnte nicht entfernt werden",
		ErrRegistryNameRequired: "Registry-Name ist erforderlich",
		ErrRegistryUrlRequired:  "Registry-URL ist erforderlich",
	},
	i18n.ES: {
		ErrRegistryFailed:       "Error en la operación de registro",
		ErrRegistryNotFound:     "Registro no encontrado",
		ErrRegistryListFailed:   "No se pudieron enumerar los registros",
		ErrRegistryCreateFailed: "No se pudo crear el registro",
		ErrRegistryUpdateFailed: "No se pudo actualizar el registro",
		ErrRegistryRemoveFailed: "No se pudo eliminar el registro",
		ErrRegistryNameRequired: "El nombre del registro es obligatorio.",
		ErrRegistryUrlRequired:  "Se requiere la URL de registro",
	},
	i18n.FR: {
		ErrRegistryFailed:       "L'opération de registre a échoué",
		ErrRegistryNotFound:     "Registre introuvable",
		ErrRegistryListFailed:   "Échec de la liste des registres",
		ErrRegistryCreateFailed: "Échec de la création du registre",
		ErrRegistryUpdateFailed: "Échec de la mise à jour du registre",
		ErrRegistryRemoveFailed: "Échec de la suppression du registre",
		ErrRegistryNameRequired: "Le nom du registre est requis",
		ErrRegistryUrlRequired:  "L'URL du registre est requise",
	},
	i18n.PT: {
		ErrRegistryFailed:       "Falha na operação do registro",
		ErrRegistryNotFound:     "Registro não encontrado",
		ErrRegistryListFailed:   "Falha ao listar registros",
		ErrRegistryCreateFailed: "Falha ao criar registro",
		ErrRegistryUpdateFailed: "Falha ao atualizar o registro",
		ErrRegistryRemoveFailed: "Falha ao remover registro",
		ErrRegistryNameRequired: "O nome do registro é obrigatório",
		ErrRegistryUrlRequired:  "O URL do registro é obrigatório",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("registry", registryMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
