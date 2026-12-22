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

	ErrRegistryLinkScopeDenied     i18n.MsgCode = "err.registry.link_scope_denied"
	ErrRegistryLinkInvalid         i18n.MsgCode = "err.registry.link_invalid"
	ErrRegistryReferenceText       i18n.MsgCode = "err.registry.reference_text"
	ErrRegistryLinkAndValue        i18n.MsgCode = "err.registry.link_and_value"
	ErrRegistrySecretNotFound      i18n.MsgCode = "err.registry.secret_not_found"
	ErrRegistryLinkedSecretMissing i18n.MsgCode = "err.registry.linked_secret_missing"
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

		ErrRegistryLinkScopeDenied:     "You may not link this secret to a registry",
		ErrRegistryLinkInvalid:         "This secret cannot be linked to a registry password",
		ErrRegistryReferenceText:       "A ${secret:NAME} reference cannot be saved as the password. Link the secret from the vault instead",
		ErrRegistryLinkAndValue:        "Provide a password or a linked secret, not both",
		ErrRegistrySecretNotFound:      "Secret not found",
		ErrRegistryLinkedSecretMissing: "The secret linked to this registry's password no longer exists",
	},
	i18n.NL: { //nolint:gosec // G101: i18n message text, not a credential
		ErrRegistryFailed:       "Registerbewerking mislukt",
		ErrRegistryNotFound:     "Register niet gevonden",
		ErrRegistryListFailed:   "Kan registers niet ophalen",
		ErrRegistryCreateFailed: "Kan register niet aanmaken",
		ErrRegistryUpdateFailed: "Kan register niet bijwerken",
		ErrRegistryRemoveFailed: "Kan register niet verwijderen",
		ErrRegistryNameRequired: "Registernaam is vereist",
		ErrRegistryUrlRequired:  "Register-URL is vereist",

		ErrRegistryLinkScopeDenied:     "U mag dit geheim niet aan een register koppelen",
		ErrRegistryLinkInvalid:         "Dit geheim kan niet aan een registerwachtwoord worden gekoppeld",
		ErrRegistryReferenceText:       "Een ${secret:NAME}-verwijzing kan niet als wachtwoord worden opgeslagen. Koppel het geheim in plaats daarvan vanuit de kluis",
		ErrRegistryLinkAndValue:        "Geef een wachtwoord of een gekoppeld geheim op, niet beide",
		ErrRegistrySecretNotFound:      "Geheim niet gevonden",
		ErrRegistryLinkedSecretMissing: "Het geheim dat aan het wachtwoord van dit register is gekoppeld bestaat niet meer",
	},
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
		ErrRegistryFailed:       "Registry-Vorgang fehlgeschlagen",
		ErrRegistryNotFound:     "Registry nicht gefunden",
		ErrRegistryListFailed:   "Registries konnten nicht aufgelistet werden",
		ErrRegistryCreateFailed: "Registry konnte nicht erstellt werden",
		ErrRegistryUpdateFailed: "Registry konnte nicht aktualisiert werden",
		ErrRegistryRemoveFailed: "Registry konnte nicht entfernt werden",
		ErrRegistryNameRequired: "Registry-Name ist erforderlich",
		ErrRegistryUrlRequired:  "Registry-URL ist erforderlich",

		ErrRegistryLinkScopeDenied:     "Sie dürfen dieses Secret nicht mit einer Registry verknüpfen",
		ErrRegistryLinkInvalid:         "Dieses Secret kann nicht mit einem Registry-Passwort verknüpft werden",
		ErrRegistryReferenceText:       "Ein ${secret:NAME}-Verweis kann nicht als Passwort gespeichert werden. Verknüpfen Sie stattdessen das Secret aus dem Tresor",
		ErrRegistryLinkAndValue:        "Geben Sie ein Passwort oder ein verknüpftes Secret an, nicht beides",
		ErrRegistrySecretNotFound:      "Secret nicht gefunden",
		ErrRegistryLinkedSecretMissing: "Das mit dem Passwort dieser Registry verknüpfte Secret existiert nicht mehr",
	},
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
		ErrRegistryFailed:       "Error en la operación de registro",
		ErrRegistryNotFound:     "Registro no encontrado",
		ErrRegistryListFailed:   "No se pudieron enumerar los registros",
		ErrRegistryCreateFailed: "No se pudo crear el registro",
		ErrRegistryUpdateFailed: "No se pudo actualizar el registro",
		ErrRegistryRemoveFailed: "No se pudo eliminar el registro",
		ErrRegistryNameRequired: "El nombre del registro es obligatorio.",
		ErrRegistryUrlRequired:  "Se requiere la URL de registro",

		ErrRegistryLinkScopeDenied:     "No puede vincular este secreto a un registro",
		ErrRegistryLinkInvalid:         "Este secreto no se puede vincular a la contraseña de un registro",
		ErrRegistryReferenceText:       "Una referencia ${secret:NAME} no se puede guardar como contraseña. Vincule en su lugar el secreto desde la bóveda",
		ErrRegistryLinkAndValue:        "Indique una contraseña o un secreto vinculado, no ambos",
		ErrRegistrySecretNotFound:      "Secreto no encontrado",
		ErrRegistryLinkedSecretMissing: "El secreto vinculado a la contraseña de este registro ya no existe",
	},
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
		ErrRegistryFailed:       "L'opération de registre a échoué",
		ErrRegistryNotFound:     "Registre introuvable",
		ErrRegistryListFailed:   "Échec de la liste des registres",
		ErrRegistryCreateFailed: "Échec de la création du registre",
		ErrRegistryUpdateFailed: "Échec de la mise à jour du registre",
		ErrRegistryRemoveFailed: "Échec de la suppression du registre",
		ErrRegistryNameRequired: "Le nom du registre est requis",
		ErrRegistryUrlRequired:  "L'URL du registre est requise",

		ErrRegistryLinkScopeDenied:     "Vous ne pouvez pas lier ce secret à un registre",
		ErrRegistryLinkInvalid:         "Ce secret ne peut pas être lié au mot de passe d'un registre",
		ErrRegistryReferenceText:       "Une référence ${secret:NAME} ne peut pas être enregistrée comme mot de passe. Liez plutôt le secret depuis le coffre",
		ErrRegistryLinkAndValue:        "Indiquez un mot de passe ou un secret lié, pas les deux",
		ErrRegistrySecretNotFound:      "Secret introuvable",
		ErrRegistryLinkedSecretMissing: "Le secret lié au mot de passe de ce registre n'existe plus",
	},
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
		ErrRegistryFailed:       "Falha na operação do registro",
		ErrRegistryNotFound:     "Registro não encontrado",
		ErrRegistryListFailed:   "Falha ao listar registros",
		ErrRegistryCreateFailed: "Falha ao criar registro",
		ErrRegistryUpdateFailed: "Falha ao atualizar o registro",
		ErrRegistryRemoveFailed: "Falha ao remover registro",
		ErrRegistryNameRequired: "O nome do registro é obrigatório",
		ErrRegistryUrlRequired:  "O URL do registro é obrigatório",

		ErrRegistryLinkScopeDenied:     "Você não pode vincular este segredo a um registro",
		ErrRegistryLinkInvalid:         "Este segredo não pode ser vinculado à senha de um registro",
		ErrRegistryReferenceText:       "Uma referência ${secret:NAME} não pode ser guardada como senha. Vincule o segredo do cofre em vez disso",
		ErrRegistryLinkAndValue:        "Informe uma senha ou um segredo vinculado, não ambos",
		ErrRegistrySecretNotFound:      "Segredo não encontrado",
		ErrRegistryLinkedSecretMissing: "O segredo vinculado à senha deste registro não existe mais",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("registry", registryMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
