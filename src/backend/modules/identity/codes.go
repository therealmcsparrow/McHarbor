// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package identity

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrIdentityNotFound          i18n.MsgCode = "err.identity.not_found"
	ErrIdentityListFailed        i18n.MsgCode = "err.identity.list_failed"
	ErrIdentityCreateFailed      i18n.MsgCode = "err.identity.create_failed"
	ErrIdentityUpdateFailed      i18n.MsgCode = "err.identity.update_failed"
	ErrIdentityRemoveFailed      i18n.MsgCode = "err.identity.remove_failed"
	ErrIdentityNameRequired      i18n.MsgCode = "err.identity.name_required"
	ErrIdentityInvalidType       i18n.MsgCode = "err.identity.invalid_type"
	ErrIdentityFetchGroupsFailed i18n.MsgCode = "err.identity.fetch_groups_failed"
	ErrIdentityTestFailed        i18n.MsgCode = "err.identity.test_failed"
	MsgIdentityRemoved           i18n.MsgCode = "msg.identity.removed"

	// Vault links on the client secret.
	ErrIdentityLinkScopeDenied     i18n.MsgCode = "err.identity.link_scope_denied"
	ErrIdentityLinkInvalid         i18n.MsgCode = "err.identity.link_invalid"
	ErrIdentityLinkAndValue        i18n.MsgCode = "err.identity.link_and_value"
	ErrIdentityReferenceText       i18n.MsgCode = "err.identity.reference_text"
	ErrIdentitySecretNotFound      i18n.MsgCode = "err.identity.secret_not_found"
	ErrIdentityLinkedSecretMissing i18n.MsgCode = "err.identity.linked_secret_missing"
	ErrIdentityLinkUnresolved      i18n.MsgCode = "err.identity.link_unresolved"
	// ErrIdentityConfigUndecryptable means a sealed config value did not open, so the provider was not called.
	ErrIdentityConfigUndecryptable i18n.MsgCode = "err.identity.config_undecryptable"
)

// identityMessages holds the six translations of every code above.
var identityMessages = i18n.Messages{
	i18n.EN: {
		ErrIdentityNotFound:          "Identity provider not found",
		ErrIdentityListFailed:        "Failed to list identity providers",
		ErrIdentityCreateFailed:      "Failed to create identity provider",
		ErrIdentityUpdateFailed:      "Failed to update identity provider",
		ErrIdentityRemoveFailed:      "Failed to remove identity provider",
		ErrIdentityNameRequired:      "Provider name is required",
		ErrIdentityInvalidType:       "Invalid provider type",
		ErrIdentityFetchGroupsFailed: "Failed to fetch groups from identity provider",
		ErrIdentityTestFailed:        "Connection test failed",
		MsgIdentityRemoved:           "Identity provider removed",

		ErrIdentityLinkScopeDenied:     "You may not link this secret to an identity provider",
		ErrIdentityLinkInvalid:         "This secret cannot be linked to an identity provider client secret",
		ErrIdentityLinkAndValue:        "Provide a value or a linked secret, not both",
		ErrIdentityReferenceText:       "A ${secret:NAME} reference cannot be saved as the client secret. Link the secret from the vault instead",
		ErrIdentitySecretNotFound:      "Secret not found",
		ErrIdentityLinkedSecretMissing: "The secret linked to this identity provider no longer exists",
		ErrIdentityLinkUnresolved:      "A secret reference in the provider configuration does not name exactly one linkable secret",
		ErrIdentityConfigUndecryptable: "A stored secret of this identity provider could not be decrypted, so it was not used. Enter the secret again",
	},
	i18n.NL: { //nolint:gosec // G101: i18n message text, not a credential
		ErrIdentityNotFound:          "Identiteitsprovider niet gevonden",
		ErrIdentityListFailed:        "Kan identiteitsproviders niet ophalen",
		ErrIdentityCreateFailed:      "Kan identiteitsprovider niet aanmaken",
		ErrIdentityUpdateFailed:      "Kan identiteitsprovider niet bijwerken",
		ErrIdentityRemoveFailed:      "Kan identiteitsprovider niet verwijderen",
		ErrIdentityNameRequired:      "Providernaam is vereist",
		ErrIdentityInvalidType:       "Ongeldig providertype",
		ErrIdentityFetchGroupsFailed: "Kan groepen niet ophalen van identiteitsprovider",
		ErrIdentityTestFailed:        "Verbindingstest mislukt",
		MsgIdentityRemoved:           "Identiteitsprovider verwijderd",

		ErrIdentityLinkScopeDenied:     "U mag dit geheim niet aan een identiteitsprovider koppelen",
		ErrIdentityLinkInvalid:         "Dit geheim kan niet aan het clientgeheim van een identiteitsprovider worden gekoppeld",
		ErrIdentityLinkAndValue:        "Geef een waarde of een gekoppeld geheim op, niet beide",
		ErrIdentityReferenceText:       "Een ${secret:NAME}-verwijzing kan niet als clientgeheim worden opgeslagen. Koppel het geheim in plaats daarvan vanuit de kluis",
		ErrIdentitySecretNotFound:      "Geheim niet gevonden",
		ErrIdentityLinkedSecretMissing: "Het geheim dat aan deze identiteitsprovider is gekoppeld bestaat niet meer",
		ErrIdentityLinkUnresolved:      "Een geheimverwijzing in de providerconfiguratie wijst niet naar precies één koppelbaar geheim",
		ErrIdentityConfigUndecryptable: "Een opgeslagen geheim van deze identiteitsprovider kon niet worden ontsleuteld en is daarom niet gebruikt. Voer het geheim opnieuw in",
	},
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
		ErrIdentityNotFound:          "Identitätsanbieter nicht gefunden",
		ErrIdentityListFailed:        "Identitätsanbieter konnten nicht aufgelistet werden",
		ErrIdentityCreateFailed:      "Identitätsanbieter konnte nicht erstellt werden",
		ErrIdentityUpdateFailed:      "Identitätsanbieter konnte nicht aktualisiert werden",
		ErrIdentityRemoveFailed:      "Identitätsanbieter konnte nicht entfernt werden",
		ErrIdentityNameRequired:      "Anbietername ist erforderlich",
		ErrIdentityInvalidType:       "Ungültiger Anbietertyp",
		ErrIdentityFetchGroupsFailed: "Gruppen konnten nicht vom Identitätsanbieter abgerufen werden",
		ErrIdentityTestFailed:        "Verbindungstest fehlgeschlagen",
		MsgIdentityRemoved:           "Identitätsanbieter entfernt",

		ErrIdentityLinkScopeDenied:     "Sie dürfen dieses Secret nicht mit einem Identitätsanbieter verknüpfen",
		ErrIdentityLinkInvalid:         "Dieses Secret kann nicht mit dem Client-Secret eines Identitätsanbieters verknüpft werden",
		ErrIdentityLinkAndValue:        "Geben Sie einen Wert oder ein verknüpftes Secret an, nicht beides",
		ErrIdentityReferenceText:       "Ein ${secret:NAME}-Verweis kann nicht als Client-Secret gespeichert werden. Verknüpfen Sie stattdessen das Secret aus dem Tresor",
		ErrIdentitySecretNotFound:      "Secret nicht gefunden",
		ErrIdentityLinkedSecretMissing: "Das mit diesem Identitätsanbieter verknüpfte Secret existiert nicht mehr",
		ErrIdentityLinkUnresolved:      "Ein Secret-Verweis in der Anbieterkonfiguration benennt nicht genau ein verknüpfbares Secret",
		ErrIdentityConfigUndecryptable: "Ein gespeichertes Secret dieses Identitätsanbieters konnte nicht entschlüsselt werden und wurde deshalb nicht verwendet. Geben Sie das Secret erneut ein",
	},
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
		ErrIdentityNotFound:          "Proveedor de identidad no encontrado",
		ErrIdentityListFailed:        "No se pudieron enumerar los proveedores de identidad",
		ErrIdentityCreateFailed:      "No se pudo crear el proveedor de identidad",
		ErrIdentityUpdateFailed:      "No se pudo actualizar el proveedor de identidad",
		ErrIdentityRemoveFailed:      "No se pudo eliminar el proveedor de identidad",
		ErrIdentityNameRequired:      "El nombre del proveedor es obligatorio.",
		ErrIdentityInvalidType:       "Tipo de proveedor no válido",
		ErrIdentityFetchGroupsFailed: "No se pudieron recuperar grupos del proveedor de identidad",
		ErrIdentityTestFailed:        "La prueba de conexión falló",
		MsgIdentityRemoved:           "Proveedor de identidad eliminado",

		ErrIdentityLinkScopeDenied:     "No puede vincular este secreto a un proveedor de identidad",
		ErrIdentityLinkInvalid:         "Este secreto no se puede vincular al secreto de cliente de un proveedor de identidad",
		ErrIdentityLinkAndValue:        "Indique un valor o un secreto vinculado, no ambos",
		ErrIdentityReferenceText:       "Una referencia ${secret:NAME} no se puede guardar como secreto de cliente. Vincule en su lugar el secreto desde la bóveda",
		ErrIdentitySecretNotFound:      "Secreto no encontrado",
		ErrIdentityLinkedSecretMissing: "El secreto vinculado a este proveedor de identidad ya no existe",
		ErrIdentityLinkUnresolved:      "Una referencia a un secreto en la configuración del proveedor no designa exactamente un secreto vinculable",
		ErrIdentityConfigUndecryptable: "No se pudo descifrar un secreto guardado de este proveedor de identidad, por lo que no se usó. Vuelva a introducir el secreto",
	},
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
		ErrIdentityNotFound:          "Fournisseur d'identité introuvable",
		ErrIdentityListFailed:        "Échec de la liste des fournisseurs d'identité",
		ErrIdentityCreateFailed:      "Échec de la création du fournisseur d'identité",
		ErrIdentityUpdateFailed:      "Échec de la mise à jour du fournisseur d'identité",
		ErrIdentityRemoveFailed:      "Échec de la suppression du fournisseur d'identité",
		ErrIdentityNameRequired:      "Le nom du fournisseur est requis",
		ErrIdentityInvalidType:       "Type de fournisseur invalide",
		ErrIdentityFetchGroupsFailed: "Échec de la récupération des groupes auprès du fournisseur d'identité",
		ErrIdentityTestFailed:        "Le test de connexion a échoué",
		MsgIdentityRemoved:           "Fournisseur d'identité supprimé",

		ErrIdentityLinkScopeDenied:     "Vous ne pouvez pas lier ce secret à un fournisseur d'identité",
		ErrIdentityLinkInvalid:         "Ce secret ne peut pas être lié au secret client d'un fournisseur d'identité",
		ErrIdentityLinkAndValue:        "Indiquez une valeur ou un secret lié, pas les deux",
		ErrIdentityReferenceText:       "Une référence ${secret:NAME} ne peut pas être enregistrée comme secret client. Liez plutôt le secret depuis le coffre",
		ErrIdentitySecretNotFound:      "Secret introuvable",
		ErrIdentityLinkedSecretMissing: "Le secret lié à ce fournisseur d'identité n'existe plus",
		ErrIdentityLinkUnresolved:      "Une référence à un secret dans la configuration du fournisseur ne désigne pas exactement un secret liable",
		ErrIdentityConfigUndecryptable: "Un secret enregistré de ce fournisseur d'identité n'a pas pu être déchiffré ; il n'a donc pas été utilisé. Saisissez de nouveau le secret",
	},
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
		ErrIdentityNotFound:          "Provedor de identidade não encontrado",
		ErrIdentityListFailed:        "Falha ao listar provedores de identidade",
		ErrIdentityCreateFailed:      "Falha ao criar provedor de identidade",
		ErrIdentityUpdateFailed:      "Falha ao atualizar o provedor de identidade",
		ErrIdentityRemoveFailed:      "Falha ao remover o provedor de identidade",
		ErrIdentityNameRequired:      "O nome do provedor é obrigatório",
		ErrIdentityInvalidType:       "Tipo de provedor inválido",
		ErrIdentityFetchGroupsFailed: "Falha ao buscar grupos do provedor de identidade",
		ErrIdentityTestFailed:        "Falha no teste de conexão",
		MsgIdentityRemoved:           "Provedor de identidade removido",

		ErrIdentityLinkScopeDenied:     "Não pode ligar este segredo a um provedor de identidade",
		ErrIdentityLinkInvalid:         "Este segredo não pode ser ligado ao segredo de cliente de um provedor de identidade",
		ErrIdentityLinkAndValue:        "Indique um valor ou um segredo ligado, não ambos",
		ErrIdentityReferenceText:       "Uma referência ${secret:NAME} não pode ser guardada como segredo de cliente. Ligue o segredo do cofre em vez disso",
		ErrIdentitySecretNotFound:      "Segredo não encontrado",
		ErrIdentityLinkedSecretMissing: "O segredo ligado a este provedor de identidade já não existe",
		ErrIdentityLinkUnresolved:      "Uma referência a um segredo na configuração do provedor não designa exatamente um segredo ligável",
		ErrIdentityConfigUndecryptable: "Não foi possível decifrar um segredo guardado deste provedor de identidade, por isso não foi usado. Introduza o segredo novamente",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("identity", identityMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
