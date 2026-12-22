// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrAPIKeyNotFound         i18n.MsgCode = "err.api_key.not_found"
	ErrAPIKeyListFailed       i18n.MsgCode = "err.api_key.list_failed"
	ErrAPIKeyCreateFailed     i18n.MsgCode = "err.api_key.create_failed"
	ErrAPIKeyRevokeFailed     i18n.MsgCode = "err.api_key.revoke_failed"
	ErrAPIKeyNameRequired     i18n.MsgCode = "err.api_key.name_required"
	MsgAPIKeyRevoked          i18n.MsgCode = "msg.api_key.revoked"
	ErrAPIKeyUpdateFailed     i18n.MsgCode = "err.api_key.update_failed"
	ErrAPIKeyDeleteFailed     i18n.MsgCode = "err.api_key.delete_failed"
	ErrAPIKeyForbidden        i18n.MsgCode = "err.api_key.forbidden"
	MsgAPIKeyDeleted          i18n.MsgCode = "msg.api_key.deleted"
	ErrAPIKeyUsageFailed      i18n.MsgCode = "err.api_key.usage_failed"
	ErrAPIKeyRangeInvalid     i18n.MsgCode = "err.api_key.range_invalid"
	ErrAPIKeyUsageClearFailed i18n.MsgCode = "err.api_key.usage_clear_failed"
)

// apikeysMessages holds the six translations of every code above.
var apikeysMessages = i18n.Messages{
	i18n.EN: {
		ErrAPIKeyNotFound:         "API key not found",
		ErrAPIKeyListFailed:       "Failed to list API keys",
		ErrAPIKeyCreateFailed:     "Failed to create API key",
		ErrAPIKeyRevokeFailed:     "Failed to revoke API key",
		ErrAPIKeyNameRequired:     "API key name is required",
		MsgAPIKeyRevoked:          "API key revoked",
		ErrAPIKeyUpdateFailed:     "Failed to update API key",
		ErrAPIKeyDeleteFailed:     "Failed to delete API key",
		ErrAPIKeyForbidden:        "You do not have access to this API key",
		MsgAPIKeyDeleted:          "API key deleted",
		ErrAPIKeyUsageFailed:      "Failed to read API key usage history",
		ErrAPIKeyRangeInvalid:     "Invalid time range",
		ErrAPIKeyUsageClearFailed: "Failed to clear API key usage history",
	},
	i18n.NL: {
		ErrAPIKeyNotFound:         "API-sleutel niet gevonden",
		ErrAPIKeyListFailed:       "Kan API-sleutels niet ophalen",
		ErrAPIKeyCreateFailed:     "Kan API-sleutel niet aanmaken",
		ErrAPIKeyRevokeFailed:     "Kan API-sleutel niet intrekken",
		ErrAPIKeyNameRequired:     "API-sleutelnaam is vereist",
		MsgAPIKeyRevoked:          "API-sleutel ingetrokken",
		ErrAPIKeyUpdateFailed:     "Kan API-sleutel niet bijwerken",
		ErrAPIKeyDeleteFailed:     "Kan API-sleutel niet verwijderen",
		ErrAPIKeyForbidden:        "U heeft geen toegang tot deze API-sleutel",
		MsgAPIKeyDeleted:          "API-sleutel verwijderd",
		ErrAPIKeyUsageFailed:      "Kan gebruiksgeschiedenis van API-sleutel niet lezen",
		ErrAPIKeyRangeInvalid:     "Ongeldig tijdsbereik",
		ErrAPIKeyUsageClearFailed: "Kan gebruiksgeschiedenis van API-sleutel niet wissen",
	},
	i18n.DE: {
		ErrAPIKeyNotFound:         "API-Schlüssel nicht gefunden",
		ErrAPIKeyListFailed:       "API-Schlüssel konnten nicht aufgelistet werden",
		ErrAPIKeyCreateFailed:     "API-Schlüssel konnte nicht erstellt werden",
		ErrAPIKeyRevokeFailed:     "API-Schlüssel konnte nicht widerrufen werden",
		ErrAPIKeyNameRequired:     "API-Schlüsselname ist erforderlich",
		MsgAPIKeyRevoked:          "API-Schlüssel widerrufen",
		ErrAPIKeyUpdateFailed:     "API-Schlüssel konnte nicht aktualisiert werden",
		ErrAPIKeyDeleteFailed:     "API-Schlüssel konnte nicht gelöscht werden",
		ErrAPIKeyForbidden:        "Sie haben keinen Zugriff auf diesen API-Schlüssel",
		MsgAPIKeyDeleted:          "API-Schlüssel gelöscht",
		ErrAPIKeyUsageFailed:      "Nutzungsverlauf des API-Schlüssels konnte nicht gelesen werden",
		ErrAPIKeyRangeInvalid:     "Ungültiger Zeitraum",
		ErrAPIKeyUsageClearFailed: "Nutzungsverlauf des API-Schlüssels konnte nicht gelöscht werden",
	},
	i18n.ES: {
		ErrAPIKeyNotFound:         "Clave API no encontrada",
		ErrAPIKeyListFailed:       "No se pudieron enumerar las claves API",
		ErrAPIKeyCreateFailed:     "No se pudo crear la clave API",
		ErrAPIKeyRevokeFailed:     "No se pudo revocar la clave API",
		ErrAPIKeyNameRequired:     "Se requiere el nombre de la clave API",
		MsgAPIKeyRevoked:          "Clave API revocada",
		ErrAPIKeyUpdateFailed:     "No se pudo actualizar la clave API",
		ErrAPIKeyDeleteFailed:     "No se pudo eliminar la clave API",
		ErrAPIKeyForbidden:        "No tiene acceso a esta clave API",
		MsgAPIKeyDeleted:          "Clave API eliminada",
		ErrAPIKeyUsageFailed:      "No se pudo leer el historial de uso de la clave API",
		ErrAPIKeyRangeInvalid:     "Intervalo de tiempo no válido",
		ErrAPIKeyUsageClearFailed: "No se pudo borrar el historial de uso de la clave API",
	},
	i18n.FR: {
		ErrAPIKeyNotFound:         "Clé API introuvable",
		ErrAPIKeyListFailed:       "Échec de la liste des clés API",
		ErrAPIKeyCreateFailed:     "Échec de la création de la clé API",
		ErrAPIKeyRevokeFailed:     "Échec de la révocation de la clé API",
		ErrAPIKeyNameRequired:     "Le nom de la clé API est requis",
		MsgAPIKeyRevoked:          "Clé API révoquée",
		ErrAPIKeyUpdateFailed:     "Échec de la mise à jour de la clé API",
		ErrAPIKeyDeleteFailed:     "Échec de la suppression de la clé API",
		ErrAPIKeyForbidden:        "Vous n'avez pas accès à cette clé API",
		MsgAPIKeyDeleted:          "Clé API supprimée",
		ErrAPIKeyUsageFailed:      "Impossible de lire l'historique d'utilisation de la clé API",
		ErrAPIKeyRangeInvalid:     "Plage de temps invalide",
		ErrAPIKeyUsageClearFailed: "Impossible d'effacer l'historique d'utilisation de la clé API",
	},
	i18n.PT: {
		ErrAPIKeyNotFound:         "Chave API não encontrada",
		ErrAPIKeyListFailed:       "Falha ao listar chaves API",
		ErrAPIKeyCreateFailed:     "Falha ao criar a chave API",
		ErrAPIKeyRevokeFailed:     "Falha ao revogar a chave API",
		ErrAPIKeyNameRequired:     "O nome da chave API é obrigatório",
		MsgAPIKeyRevoked:          "Chave API revogada",
		ErrAPIKeyUpdateFailed:     "Falha ao atualizar a chave API",
		ErrAPIKeyDeleteFailed:     "Falha ao eliminar a chave API",
		ErrAPIKeyForbidden:        "Não tem acesso a esta chave API",
		MsgAPIKeyDeleted:          "Chave API eliminada",
		ErrAPIKeyUsageFailed:      "Não foi possível ler o histórico de utilização da chave API",
		ErrAPIKeyRangeInvalid:     "Intervalo de tempo inválido",
		ErrAPIKeyUsageClearFailed: "Não foi possível limpar o histórico de utilização da chave API",
	},
}

// Codes of the IP allow-list and the key exchange.
const (
	ErrAPIKeyIPDenied              i18n.MsgCode = "err.api_key.ip_denied"
	ErrAPIKeyCIDRInvalid           i18n.MsgCode = "err.api_key.cidr_invalid"
	ErrAPIKeyCIDRTooMany           i18n.MsgCode = "err.api_key.cidr_too_many"
	ErrAPIKeyExchangeNeedsKey      i18n.MsgCode = "err.api_key.exchange_needs_key"
	ErrAPIKeyExchangeNotAllowed    i18n.MsgCode = "err.api_key.exchange_not_allowed"
	ErrAPIKeyExchangeTTL           i18n.MsgCode = "err.api_key.exchange_ttl"
	ErrAPIKeyExchangeExceedsParent i18n.MsgCode = "err.api_key.exchange_exceeds_parent"
	ErrAPIKeyEphemeralImmutable    i18n.MsgCode = "err.api_key.ephemeral_immutable"
	ErrAPIKeyExchangeFailed        i18n.MsgCode = "err.api_key.exchange_failed"
	ErrAPIKeyExchangeTooMany       i18n.MsgCode = "err.api_key.exchange_too_many"
)

// exchangeMessages holds the six translations of the codes above.
var exchangeMessages = i18n.Messages{
	i18n.EN: {
		ErrAPIKeyIPDenied:              "This API key may not be used from your network address",
		ErrAPIKeyCIDRInvalid:           "An IP allow-list entry is not a valid IP address or CIDR",
		ErrAPIKeyCIDRTooMany:           "An IP allow-list can hold at most 32 entries",
		ErrAPIKeyExchangeNeedsKey:      "Exchange must be called with an API key",
		ErrAPIKeyExchangeNotAllowed:    "Only an active, non-exchanged API key can be exchanged",
		ErrAPIKeyExchangeTTL:           "A short-lived key lasts 1 to 60 minutes",
		ErrAPIKeyExchangeExceedsParent: "A short-lived key cannot have more access than the key it was exchanged from",
		ErrAPIKeyEphemeralImmutable:    "A short-lived key cannot be edited or rotated",
		ErrAPIKeyExchangeFailed:        "Failed to exchange the API key",
		ErrAPIKeyExchangeTooMany:       "This API key already has 50 live short-lived keys; wait for one to expire or revoke them",
	},
	i18n.NL: {
		ErrAPIKeyIPDenied:              "Deze API-sleutel mag niet vanaf uw netwerkadres worden gebruikt",
		ErrAPIKeyCIDRInvalid:           "Een item in de IP-toegangslijst is geen geldig IP-adres of CIDR",
		ErrAPIKeyCIDRTooMany:           "Een IP-toegangslijst bevat maximaal 32 items",
		ErrAPIKeyExchangeNeedsKey:      "Inwisselen moet met een API-sleutel worden aangeroepen",
		ErrAPIKeyExchangeNotAllowed:    "Alleen een actieve, niet-ingewisselde API-sleutel kan worden ingewisseld",
		ErrAPIKeyExchangeTTL:           "Een kortlevende sleutel is 1 tot 60 minuten geldig",
		ErrAPIKeyExchangeExceedsParent: "Een kortlevende sleutel kan niet meer toegang hebben dan de sleutel waaruit hij is ingewisseld",
		ErrAPIKeyEphemeralImmutable:    "Een kortlevende sleutel kan niet worden bewerkt of geroteerd",
		ErrAPIKeyExchangeFailed:        "Kan API-sleutel niet inwisselen",
		ErrAPIKeyExchangeTooMany:       "Deze API-sleutel heeft al 50 actieve kortlevende sleutels; wacht tot er een verloopt of trek ze in",
	},
	i18n.DE: {
		ErrAPIKeyIPDenied:              "Dieser API-Schlüssel darf von Ihrer Netzwerkadresse aus nicht verwendet werden",
		ErrAPIKeyCIDRInvalid:           "Ein Eintrag der IP-Zulassungsliste ist keine gültige IP-Adresse oder CIDR",
		ErrAPIKeyCIDRTooMany:           "Eine IP-Zulassungsliste kann höchstens 32 Einträge enthalten",
		ErrAPIKeyExchangeNeedsKey:      "Der Austausch muss mit einem API-Schlüssel aufgerufen werden",
		ErrAPIKeyExchangeNotAllowed:    "Nur ein aktiver, nicht ausgetauschter API-Schlüssel kann ausgetauscht werden",
		ErrAPIKeyExchangeTTL:           "Ein kurzlebiger Schlüssel gilt 1 bis 60 Minuten",
		ErrAPIKeyExchangeExceedsParent: "Ein kurzlebiger Schlüssel kann nicht mehr Zugriff haben als der Schlüssel, aus dem er ausgetauscht wurde",
		ErrAPIKeyEphemeralImmutable:    "Ein kurzlebiger Schlüssel kann nicht bearbeitet oder rotiert werden",
		ErrAPIKeyExchangeFailed:        "API-Schlüssel konnte nicht ausgetauscht werden",
		ErrAPIKeyExchangeTooMany:       "Dieser API-Schlüssel hat bereits 50 aktive kurzlebige Schlüssel; warten Sie, bis einer abläuft, oder widerrufen Sie sie",
	},
	i18n.ES: {
		ErrAPIKeyIPDenied:              "Esta clave API no se puede usar desde su dirección de red",
		ErrAPIKeyCIDRInvalid:           "Una entrada de la lista de IP permitidas no es una dirección IP o CIDR válida",
		ErrAPIKeyCIDRTooMany:           "Una lista de IP permitidas admite como máximo 32 entradas",
		ErrAPIKeyExchangeNeedsKey:      "El intercambio debe llamarse con una clave API",
		ErrAPIKeyExchangeNotAllowed:    "Solo se puede intercambiar una clave API activa y no intercambiada",
		ErrAPIKeyExchangeTTL:           "Una clave de corta duración dura de 1 a 60 minutos",
		ErrAPIKeyExchangeExceedsParent: "Una clave de corta duración no puede tener más acceso que la clave de la que se intercambió",
		ErrAPIKeyEphemeralImmutable:    "Una clave de corta duración no se puede editar ni rotar",
		ErrAPIKeyExchangeFailed:        "No se pudo intercambiar la clave API",
		ErrAPIKeyExchangeTooMany:       "Esta clave API ya tiene 50 claves de corta duración activas; espere a que caduque una o revóquelas",
	},
	i18n.FR: {
		ErrAPIKeyIPDenied:              "Cette clé API ne peut pas être utilisée depuis votre adresse réseau",
		ErrAPIKeyCIDRInvalid:           "Une entrée de la liste d'adresses IP autorisées n'est pas une adresse IP ou un CIDR valide",
		ErrAPIKeyCIDRTooMany:           "Une liste d'adresses IP autorisées contient au plus 32 entrées",
		ErrAPIKeyExchangeNeedsKey:      "L'échange doit être appelé avec une clé API",
		ErrAPIKeyExchangeNotAllowed:    "Seule une clé API active et non échangée peut être échangée",
		ErrAPIKeyExchangeTTL:           "Une clé à courte durée de vie est valable de 1 à 60 minutes",
		ErrAPIKeyExchangeExceedsParent: "Une clé à courte durée de vie ne peut pas avoir plus d'accès que la clé dont elle est issue",
		ErrAPIKeyEphemeralImmutable:    "Une clé à courte durée de vie ne peut être ni modifiée ni renouvelée",
		ErrAPIKeyExchangeFailed:        "Impossible d'échanger la clé API",
		ErrAPIKeyExchangeTooMany:       "Cette clé API a déjà 50 clés à courte durée de vie actives ; attendez qu'une expire ou révoquez-les",
	},
	i18n.PT: {
		ErrAPIKeyIPDenied:              "Esta chave API não pode ser utilizada a partir do seu endereço de rede",
		ErrAPIKeyCIDRInvalid:           "Uma entrada da lista de IP permitidos não é um endereço IP ou CIDR válido",
		ErrAPIKeyCIDRTooMany:           "Uma lista de IP permitidos aceita no máximo 32 entradas",
		ErrAPIKeyExchangeNeedsKey:      "A troca tem de ser chamada com uma chave API",
		ErrAPIKeyExchangeNotAllowed:    "Só uma chave API ativa e não trocada pode ser trocada",
		ErrAPIKeyExchangeTTL:           "Uma chave de curta duração dura de 1 a 60 minutos",
		ErrAPIKeyExchangeExceedsParent: "Uma chave de curta duração não pode ter mais acesso do que a chave de onde foi trocada",
		ErrAPIKeyEphemeralImmutable:    "Uma chave de curta duração não pode ser editada nem rodada",
		ErrAPIKeyExchangeFailed:        "Não foi possível trocar a chave API",
		ErrAPIKeyExchangeTooMany:       "Esta chave API já tem 50 chaves de curta duração ativas; aguarde que uma expire ou revogue-as",
	},
}

// ErrAPIKeyPrincipalNotService is returned when a key is requested for an account that is a person.
const ErrAPIKeyPrincipalNotService i18n.MsgCode = "err.api_key.principal_not_service"

// principalMessages holds the six translations of the code above.
var principalMessages = i18n.Messages{
	i18n.EN: {ErrAPIKeyPrincipalNotService: "API keys can only be issued for a service account, not for a person"},
	i18n.NL: {ErrAPIKeyPrincipalNotService: "API-sleutels kunnen alleen worden uitgegeven voor een serviceaccount, niet voor een persoon"},
	i18n.DE: {ErrAPIKeyPrincipalNotService: "API-Schlüssel können nur für ein Dienstkonto ausgestellt werden, nicht für eine Person"},
	i18n.ES: {ErrAPIKeyPrincipalNotService: "Las claves API solo se pueden emitir para una cuenta de servicio, no para una persona"},
	i18n.FR: {ErrAPIKeyPrincipalNotService: "Les clés API ne peuvent être émises que pour un compte de service, pas pour une personne"},
	i18n.PT: {ErrAPIKeyPrincipalNotService: "As chaves API só podem ser emitidas para uma conta de serviço, não para uma pessoa"},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("api_keys", apikeysMessages, exchangeMessages, principalMessages, workloadMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
