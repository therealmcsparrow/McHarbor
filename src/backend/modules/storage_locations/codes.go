// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package storage_locations

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// ErrStorageLocationProtected is returned when an operator tries to disable,
// delete or retype the built-in local storage location every backup falls back to.
const ErrStorageLocationProtected i18n.MsgCode = "err.storage_location.protected"

// storageMessages holds the six translations of the storage location codes.
var storageMessages = i18n.Messages{
	i18n.EN: {ErrStorageLocationProtected: "The built-in local storage location cannot be disabled, deleted or changed to another type"},
	i18n.NL: {ErrStorageLocationProtected: "De ingebouwde lokale opslaglocatie kan niet worden uitgeschakeld, verwijderd of naar een ander type worden gewijzigd"},
	i18n.DE: {ErrStorageLocationProtected: "Der integrierte lokale Speicherort kann nicht deaktiviert, gelöscht oder in einen anderen Typ geändert werden"},
	i18n.ES: {ErrStorageLocationProtected: "La ubicación de almacenamiento local integrada no se puede desactivar, eliminar ni cambiar a otro tipo"},
	i18n.FR: {ErrStorageLocationProtected: "L'emplacement de stockage local intégré ne peut pas être désactivé, supprimé ni changé de type"},
	i18n.PT: {ErrStorageLocationProtected: "O local de armazenamento local integrado não pode ser desativado, excluído nem alterado para outro tipo"},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("storage_locations", storageMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
