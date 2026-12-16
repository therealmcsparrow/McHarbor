// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package storage_locations

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// ErrStorageLocationProtected is returned when an operator tries to disable,
// delete or retype the built-in local storage location every backup falls back to.
const ErrStorageLocationProtected i18n.MsgCode = "err.storage_location.protected"

// Codes for linking a storage location's credentials to a vault secret.
const (
	ErrStorageLinkScopeDenied     i18n.MsgCode = "err.storage_location.link_scope_denied"
	ErrStorageLinkInvalid         i18n.MsgCode = "err.storage_location.link_invalid"
	ErrStorageLinkAndValue        i18n.MsgCode = "err.storage_location.link_and_value"
	ErrStorageReferenceText       i18n.MsgCode = "err.storage_location.reference_text"
	ErrStorageSecretNotFound      i18n.MsgCode = "err.storage_location.secret_not_found"
	ErrStorageLinkedSecretMissing i18n.MsgCode = "err.storage_location.linked_secret_missing"
)

// storageMessages holds the six translations of the storage location codes.
var storageMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: i18n message text, not a credential
		ErrStorageLocationProtected:   "The built-in local storage location cannot be disabled, deleted or changed to another type",
		ErrStorageLinkScopeDenied:     "You may not link this secret to a storage location",
		ErrStorageLinkInvalid:         "This secret cannot be linked to this field: system secrets cannot be linked, and some fields do not accept links",
		ErrStorageLinkAndValue:        "Provide a value or a linked secret, not both",
		ErrStorageReferenceText:       "A ${secret:NAME} reference cannot be saved as a credential value. Link the secret from the vault instead",
		ErrStorageSecretNotFound:      "Secret not found",
		ErrStorageLinkedSecretMissing: "A secret linked to this storage location no longer exists",
	},
	i18n.NL: { //nolint:gosec // G101: i18n message text, not a credential
		ErrStorageLocationProtected:   "De ingebouwde lokale opslaglocatie kan niet worden uitgeschakeld, verwijderd of naar een ander type worden gewijzigd",
		ErrStorageLinkScopeDenied:     "U mag dit geheim niet aan een opslaglocatie koppelen",
		ErrStorageLinkInvalid:         "Dit geheim kan niet aan dit veld worden gekoppeld: systeemgeheimen kunnen niet worden gekoppeld en sommige velden accepteren geen koppelingen",
		ErrStorageLinkAndValue:        "Geef een waarde of een gekoppeld geheim op, niet beide",
		ErrStorageReferenceText:       "Een ${secret:NAME}-verwijzing kan niet als inloggegeven worden opgeslagen. Koppel het geheim in plaats daarvan vanuit de kluis",
		ErrStorageSecretNotFound:      "Geheim niet gevonden",
		ErrStorageLinkedSecretMissing: "Een geheim dat aan deze opslaglocatie is gekoppeld bestaat niet meer",
	},
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
		ErrStorageLocationProtected:   "Der integrierte lokale Speicherort kann nicht deaktiviert, gelöscht oder in einen anderen Typ geändert werden",
		ErrStorageLinkScopeDenied:     "Sie dürfen dieses Secret nicht mit einem Speicherort verknüpfen",
		ErrStorageLinkInvalid:         "Dieses Secret kann mit diesem Feld nicht verknüpft werden: System-Secrets können nicht verknüpft werden, und manche Felder akzeptieren keine Verknüpfungen",
		ErrStorageLinkAndValue:        "Geben Sie einen Wert oder ein verknüpftes Secret an, nicht beides",
		ErrStorageReferenceText:       "Ein ${secret:NAME}-Verweis kann nicht als Zugangsdatenwert gespeichert werden. Verknüpfen Sie stattdessen das Secret aus dem Tresor",
		ErrStorageSecretNotFound:      "Secret nicht gefunden",
		ErrStorageLinkedSecretMissing: "Ein mit diesem Speicherort verknüpftes Secret existiert nicht mehr",
	},
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
		ErrStorageLocationProtected:   "La ubicación de almacenamiento local integrada no se puede desactivar, eliminar ni cambiar a otro tipo",
		ErrStorageLinkScopeDenied:     "No puede vincular este secreto a una ubicación de almacenamiento",
		ErrStorageLinkInvalid:         "Este secreto no se puede vincular a este campo: los secretos del sistema no se pueden vincular y algunos campos no admiten vínculos",
		ErrStorageLinkAndValue:        "Indique un valor o un secreto vinculado, no ambos",
		ErrStorageReferenceText:       "Una referencia ${secret:NAME} no se puede guardar como valor de credencial. Vincule en su lugar el secreto desde la bóveda",
		ErrStorageSecretNotFound:      "Secreto no encontrado",
		ErrStorageLinkedSecretMissing: "Un secreto vinculado a esta ubicación de almacenamiento ya no existe",
	},
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
		ErrStorageLocationProtected:   "L'emplacement de stockage local intégré ne peut pas être désactivé, supprimé ni changé de type",
		ErrStorageLinkScopeDenied:     "Vous ne pouvez pas lier ce secret à un emplacement de stockage",
		ErrStorageLinkInvalid:         "Ce secret ne peut pas être lié à ce champ : les secrets système ne peuvent pas être liés et certains champs n'acceptent pas de liens",
		ErrStorageLinkAndValue:        "Indiquez une valeur ou un secret lié, pas les deux",
		ErrStorageReferenceText:       "Une référence ${secret:NAME} ne peut pas être enregistrée comme valeur d'identifiant. Liez plutôt le secret depuis le coffre",
		ErrStorageSecretNotFound:      "Secret introuvable",
		ErrStorageLinkedSecretMissing: "Un secret lié à cet emplacement de stockage n'existe plus",
	},
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
		ErrStorageLocationProtected:   "O local de armazenamento local integrado não pode ser desativado, excluído nem alterado para outro tipo",
		ErrStorageLinkScopeDenied:     "Você não pode vincular este segredo a um local de armazenamento",
		ErrStorageLinkInvalid:         "Este segredo não pode ser vinculado a este campo: segredos do sistema não podem ser vinculados e alguns campos não aceitam vínculos",
		ErrStorageLinkAndValue:        "Informe um valor ou um segredo vinculado, não ambos",
		ErrStorageReferenceText:       "Uma referência ${secret:NAME} não pode ser guardada como valor de credencial. Vincule o segredo do cofre em vez disso",
		ErrStorageSecretNotFound:      "Segredo não encontrado",
		ErrStorageLinkedSecretMissing: "Um segredo vinculado a este local de armazenamento não existe mais",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("storage_locations", storageMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
