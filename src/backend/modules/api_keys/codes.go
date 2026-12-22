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
	i18n.EN: { //nolint:gosec // G101: i18n message text, not a credential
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
	i18n.NL: { //nolint:gosec // G101: i18n message text, not a credential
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
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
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
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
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
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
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
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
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
	i18n.EN: { //nolint:gosec // G101: i18n message text, not a credential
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
	i18n.NL: { //nolint:gosec // G101: i18n message text, not a credential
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
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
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
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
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
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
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
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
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
	i18n.EN: {ErrAPIKeyPrincipalNotService: "API keys can only be issued for a service account, not for a person"},                         //nolint:gosec // G101: i18n message text, not a credential
	i18n.NL: {ErrAPIKeyPrincipalNotService: "API-sleutels kunnen alleen worden uitgegeven voor een serviceaccount, niet voor een persoon"}, //nolint:gosec // G101: i18n message text, not a credential
	i18n.DE: {ErrAPIKeyPrincipalNotService: "API-Schlüssel können nur für ein Dienstkonto ausgestellt werden, nicht für eine Person"},      //nolint:gosec // G101: i18n message text, not a credential
	i18n.ES: {ErrAPIKeyPrincipalNotService: "Las claves API solo se pueden emitir para una cuenta de servicio, no para una persona"},       //nolint:gosec // G101: i18n message text, not a credential
	i18n.FR: {ErrAPIKeyPrincipalNotService: "Les clés API ne peuvent être émises que pour un compte de service, pas pour une personne"},    //nolint:gosec // G101: i18n message text, not a credential
	i18n.PT: {ErrAPIKeyPrincipalNotService: "As chaves API só podem ser emitidas para uma conta de serviço, não para uma pessoa"},          //nolint:gosec // G101: i18n message text, not a credential
}

// Codes of signed requests: the refusals of a key that requires them, and the one save error.
const (
	ErrAPIKeySignatureRequired     i18n.MsgCode = "err.api_key.signature_required"
	ErrAPIKeySignatureMalformed    i18n.MsgCode = "err.api_key.signature_malformed"
	ErrAPIKeySignatureStale        i18n.MsgCode = "err.api_key.signature_stale"
	ErrAPIKeySignatureInvalid      i18n.MsgCode = "err.api_key.signature_invalid"
	ErrAPIKeySignatureReplayed     i18n.MsgCode = "err.api_key.signature_replayed"
	ErrAPIKeySignatureBodyTooLarge i18n.MsgCode = "err.api_key.signature_body_too_large"
	ErrAPIKeySigningUnavailable    i18n.MsgCode = "err.api_key.signing_unavailable"
	// ErrAPIKeySigningNeedsSession refuses changing the signing flag with any API key.
	ErrAPIKeySigningNeedsSession i18n.MsgCode = "err.api_key.signing_needs_session"
	// ErrAPIKeySigningNeedsSignedCaller refuses an unsigned key editing a key or rotating a signed key.
	ErrAPIKeySigningNeedsSignedCaller i18n.MsgCode = "err.api_key.signing_needs_signed_caller"
	// ErrAPIKeySigningStateChanged is a toggle that lost a race with another one.
	ErrAPIKeySigningStateChanged i18n.MsgCode = "err.api_key.signing_state_changed"
)

// signingMessages holds the six translations of the codes above.
var signingMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAPIKeySignatureRequired:        "This API key only accepts signed requests; add the X-McHarbor-Signature, X-McHarbor-Timestamp and X-McHarbor-Nonce headers",
		ErrAPIKeySignatureMalformed:       "The request signature headers are malformed",
		ErrAPIKeySignatureStale:           "The request timestamp is more than 5 minutes from the server's clock",
		ErrAPIKeySignatureInvalid:         "The request signature does not match",
		ErrAPIKeySignatureReplayed:        "This request nonce was already used",
		ErrAPIKeySignatureBodyTooLarge:    "The request body is too large to sign; send X-McHarbor-Content-SHA256: UNSIGNED-PAYLOAD",
		ErrAPIKeySigningUnavailable:       "Signed requests cannot be enabled because encryption is not available on this server",
		ErrAPIKeySigningNeedsSession:      "Signed requests can only be switched on or off by a signed-in user, not with an API key",
		ErrAPIKeySigningNeedsSignedCaller: "Only an API key that itself signs its requests may edit an API key or rotate a signed key",
		ErrAPIKeySigningStateChanged:      "The key's signing setting was changed at the same time; reload and try again",
	},
	i18n.NL: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAPIKeySignatureRequired:        "Deze API-sleutel accepteert alleen ondertekende verzoeken; voeg de headers X-McHarbor-Signature, X-McHarbor-Timestamp en X-McHarbor-Nonce toe",
		ErrAPIKeySignatureMalformed:       "De handtekeningheaders van het verzoek zijn ongeldig",
		ErrAPIKeySignatureStale:           "De tijdstempel van het verzoek wijkt meer dan 5 minuten af van de klok van de server",
		ErrAPIKeySignatureInvalid:         "De handtekening van het verzoek klopt niet",
		ErrAPIKeySignatureReplayed:        "Deze nonce van het verzoek is al gebruikt",
		ErrAPIKeySignatureBodyTooLarge:    "De body van het verzoek is te groot om te ondertekenen; stuur X-McHarbor-Content-SHA256: UNSIGNED-PAYLOAD",
		ErrAPIKeySigningUnavailable:       "Ondertekende verzoeken kunnen niet worden ingeschakeld omdat versleuteling op deze server niet beschikbaar is",
		ErrAPIKeySigningNeedsSession:      "Ondertekende verzoeken kunnen alleen door een aangemelde gebruiker worden in- of uitgeschakeld, niet met een API-sleutel",
		ErrAPIKeySigningNeedsSignedCaller: "Alleen een API-sleutel die zelf zijn verzoeken ondertekent, mag een API-sleutel bewerken of een ondertekende sleutel roteren",
		ErrAPIKeySigningStateChanged:      "De ondertekeningsinstelling van de sleutel is tegelijk gewijzigd; laad opnieuw en probeer het nog eens",
	},
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAPIKeySignatureRequired:        "Dieser API-Schlüssel akzeptiert nur signierte Anfragen; fügen Sie die Header X-McHarbor-Signature, X-McHarbor-Timestamp und X-McHarbor-Nonce hinzu",
		ErrAPIKeySignatureMalformed:       "Die Signatur-Header der Anfrage sind fehlerhaft",
		ErrAPIKeySignatureStale:           "Der Zeitstempel der Anfrage weicht mehr als 5 Minuten von der Serveruhr ab",
		ErrAPIKeySignatureInvalid:         "Die Signatur der Anfrage stimmt nicht",
		ErrAPIKeySignatureReplayed:        "Diese Nonce der Anfrage wurde bereits verwendet",
		ErrAPIKeySignatureBodyTooLarge:    "Der Anfragetext ist zu groß zum Signieren; senden Sie X-McHarbor-Content-SHA256: UNSIGNED-PAYLOAD",
		ErrAPIKeySigningUnavailable:       "Signierte Anfragen können nicht aktiviert werden, weil auf diesem Server keine Verschlüsselung verfügbar ist",
		ErrAPIKeySigningNeedsSession:      "Signierte Anfragen können nur von einem angemeldeten Benutzer ein- oder ausgeschaltet werden, nicht mit einem API-Schlüssel",
		ErrAPIKeySigningNeedsSignedCaller: "Nur ein API-Schlüssel, der seine Anfragen selbst signiert, darf einen API-Schlüssel bearbeiten oder einen signierten Schlüssel rotieren",
		ErrAPIKeySigningStateChanged:      "Die Signatur-Einstellung des Schlüssels wurde gleichzeitig geändert; laden Sie neu und versuchen Sie es erneut",
	},
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAPIKeySignatureRequired:        "Esta clave API solo acepta solicitudes firmadas; añada las cabeceras X-McHarbor-Signature, X-McHarbor-Timestamp y X-McHarbor-Nonce",
		ErrAPIKeySignatureMalformed:       "Las cabeceras de firma de la solicitud no son válidas",
		ErrAPIKeySignatureStale:           "La marca de tiempo de la solicitud difiere más de 5 minutos del reloj del servidor",
		ErrAPIKeySignatureInvalid:         "La firma de la solicitud no coincide",
		ErrAPIKeySignatureReplayed:        "Este nonce de la solicitud ya se ha usado",
		ErrAPIKeySignatureBodyTooLarge:    "El cuerpo de la solicitud es demasiado grande para firmarlo; envíe X-McHarbor-Content-SHA256: UNSIGNED-PAYLOAD",
		ErrAPIKeySigningUnavailable:       "No se pueden activar las solicitudes firmadas porque el cifrado no está disponible en este servidor",
		ErrAPIKeySigningNeedsSession:      "Solo un usuario con sesión iniciada puede activar o desactivar las solicitudes firmadas, no una clave API",
		ErrAPIKeySigningNeedsSignedCaller: "Solo una clave API que firma sus propias solicitudes puede editar una clave API o rotar una clave firmada",
		ErrAPIKeySigningStateChanged:      "La configuración de firma de la clave cambió al mismo tiempo; recargue e inténtelo de nuevo",
	},
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAPIKeySignatureRequired:        "Cette clé API n'accepte que des requêtes signées ; ajoutez les en-têtes X-McHarbor-Signature, X-McHarbor-Timestamp et X-McHarbor-Nonce",
		ErrAPIKeySignatureMalformed:       "Les en-têtes de signature de la requête sont mal formés",
		ErrAPIKeySignatureStale:           "L'horodatage de la requête s'écarte de plus de 5 minutes de l'horloge du serveur",
		ErrAPIKeySignatureInvalid:         "La signature de la requête ne correspond pas",
		ErrAPIKeySignatureReplayed:        "Ce nonce de requête a déjà été utilisé",
		ErrAPIKeySignatureBodyTooLarge:    "Le corps de la requête est trop volumineux pour être signé ; envoyez X-McHarbor-Content-SHA256: UNSIGNED-PAYLOAD",
		ErrAPIKeySigningUnavailable:       "Les requêtes signées ne peuvent pas être activées car le chiffrement n'est pas disponible sur ce serveur",
		ErrAPIKeySigningNeedsSession:      "Seul un utilisateur connecté peut activer ou désactiver les requêtes signées, pas une clé API",
		ErrAPIKeySigningNeedsSignedCaller: "Seule une clé API qui signe elle-même ses requêtes peut modifier une clé API ou renouveler une clé signée",
		ErrAPIKeySigningStateChanged:      "Le réglage de signature de la clé a été modifié en même temps ; rechargez et réessayez",
	},
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAPIKeySignatureRequired:        "Esta chave API só aceita pedidos assinados; adicione os cabeçalhos X-McHarbor-Signature, X-McHarbor-Timestamp e X-McHarbor-Nonce",
		ErrAPIKeySignatureMalformed:       "Os cabeçalhos de assinatura do pedido são inválidos",
		ErrAPIKeySignatureStale:           "A marca temporal do pedido difere mais de 5 minutos do relógio do servidor",
		ErrAPIKeySignatureInvalid:         "A assinatura do pedido não corresponde",
		ErrAPIKeySignatureReplayed:        "Este nonce do pedido já foi utilizado",
		ErrAPIKeySignatureBodyTooLarge:    "O corpo do pedido é demasiado grande para assinar; envie X-McHarbor-Content-SHA256: UNSIGNED-PAYLOAD",
		ErrAPIKeySigningUnavailable:       "Não é possível ativar pedidos assinados porque a encriptação não está disponível neste servidor",
		ErrAPIKeySigningNeedsSession:      "Os pedidos assinados só podem ser ativados ou desativados por um utilizador com sessão iniciada, não com uma chave API",
		ErrAPIKeySigningNeedsSignedCaller: "Só uma chave API que assina os próprios pedidos pode editar uma chave API ou rodar uma chave assinada",
		ErrAPIKeySigningStateChanged:      "A definição de assinatura da chave foi alterada ao mesmo tempo; recarregue e tente novamente",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("api_keys", apikeysMessages, exchangeMessages, principalMessages, signingMessages, workloadMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
