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

func init() {
	if err := i18n.ModuleMessages.RegisterModule("api_keys", apikeysMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
