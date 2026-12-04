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
	},
	i18n.NL: {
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
	},
	i18n.DE: {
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
	},
	i18n.ES: {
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
	},
	i18n.FR: {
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
	},
	i18n.PT: {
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
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("identity", identityMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
