// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ai_providers

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrAIProviderListFailed   i18n.MsgCode = "err.ai_provider.list_failed"
	ErrAIProviderNotFound     i18n.MsgCode = "err.ai_provider.not_found"
	ErrAIProviderNameRequired i18n.MsgCode = "err.ai_provider.name_required"
	ErrAIProviderTypeRequired i18n.MsgCode = "err.ai_provider.type_required"
	ErrAIProviderCreateFailed i18n.MsgCode = "err.ai_provider.create_failed"
	ErrAIProviderUpdateFailed i18n.MsgCode = "err.ai_provider.update_failed"
	ErrAIProviderRemoveFailed i18n.MsgCode = "err.ai_provider.remove_failed"
	ErrAIProviderTestFailed   i18n.MsgCode = "err.ai_provider.test_failed"
	MsgAIProviderDefaultSet   i18n.MsgCode = "msg.ai_provider.default_set"
	// AI provider OAuth ("sign in to connect", the alternative to an API key).
	ErrAIProviderOAuthNotConfigured i18n.MsgCode = "err.ai_provider.oauth_not_configured"
	ErrAIProviderOAuthRejected      i18n.MsgCode = "err.ai_provider.oauth_rejected"
	ErrAIProviderOAuthFailed        i18n.MsgCode = "err.ai_provider.oauth_failed"
	MsgAIProviderOAuthDisconnected  i18n.MsgCode = "msg.ai_provider.oauth_disconnected"

	// Vault links on the API key and the OAuth client secret.
	ErrAIProviderLinkScopeDenied     i18n.MsgCode = "err.ai_provider.link_scope_denied"
	ErrAIProviderLinkInvalid         i18n.MsgCode = "err.ai_provider.link_invalid"
	ErrAIProviderLinkAndValue        i18n.MsgCode = "err.ai_provider.link_and_value"
	ErrAIProviderReferenceText       i18n.MsgCode = "err.ai_provider.reference_text"
	ErrAIProviderSecretNotFound      i18n.MsgCode = "err.ai_provider.secret_not_found"
	ErrAIProviderLinkedSecretMissing i18n.MsgCode = "err.ai_provider.linked_secret_missing"
)

// ai_providersMessages holds the six translations of every code above.
var ai_providersMessages = i18n.Messages{
	i18n.EN: {
		ErrAIProviderListFailed:         "Failed to list AI provider connections",
		ErrAIProviderNotFound:           "AI provider connection not found",
		ErrAIProviderNameRequired:       "A connection name is required",
		ErrAIProviderTypeRequired:       "A provider type is required",
		ErrAIProviderCreateFailed:       "Failed to create the AI provider connection",
		ErrAIProviderUpdateFailed:       "Failed to update the AI provider connection",
		ErrAIProviderRemoveFailed:       "Failed to remove the AI provider connection",
		ErrAIProviderTestFailed:         "The AI provider connection test failed",
		MsgAIProviderDefaultSet:         "Default AI provider connection updated",
		ErrAIProviderOAuthNotConfigured: "This AI provider connection is missing its sign-in configuration",
		ErrAIProviderOAuthRejected:      "The sign-in request expired or was declined; please try again",
		ErrAIProviderOAuthFailed:        "Signing in to the AI provider failed",
		MsgAIProviderOAuthDisconnected:  "AI provider sign-in disconnected",

		ErrAIProviderLinkScopeDenied:     "You may not link this secret to an AI provider connection",
		ErrAIProviderLinkInvalid:         "This secret cannot be linked to an AI provider credential",
		ErrAIProviderLinkAndValue:        "Provide a value or a linked secret, not both",
		ErrAIProviderReferenceText:       "A ${secret:NAME} reference cannot be saved as an API key or client secret. Link the secret from the vault instead",
		ErrAIProviderSecretNotFound:      "Secret not found",
		ErrAIProviderLinkedSecretMissing: "A secret linked to this AI provider connection no longer exists",
	},
	i18n.NL: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAIProviderListFailed:         "Ophalen van AI-providerverbindingen mislukt",
		ErrAIProviderNotFound:           "AI-providerverbinding niet gevonden",
		ErrAIProviderNameRequired:       "Een verbindingsnaam is verplicht",
		ErrAIProviderTypeRequired:       "Een providertype is verplicht",
		ErrAIProviderCreateFailed:       "Aanmaken van de AI-providerverbinding mislukt",
		ErrAIProviderUpdateFailed:       "Bijwerken van de AI-providerverbinding mislukt",
		ErrAIProviderRemoveFailed:       "Verwijderen van de AI-providerverbinding mislukt",
		ErrAIProviderTestFailed:         "Test van de AI-providerverbinding mislukt",
		MsgAIProviderDefaultSet:         "Standaard AI-providerverbinding bijgewerkt",
		ErrAIProviderOAuthNotConfigured: "Deze AI-providerverbinding mist de aanmeldconfiguratie",
		ErrAIProviderOAuthRejected:      "Het aanmeldverzoek is verlopen of geweigerd; probeer het opnieuw",
		ErrAIProviderOAuthFailed:        "Aanmelden bij de AI-provider is mislukt",
		MsgAIProviderOAuthDisconnected:  "Aanmelding bij AI-provider losgekoppeld",

		ErrAIProviderLinkScopeDenied:     "U mag dit geheim niet aan een AI-providerverbinding koppelen",
		ErrAIProviderLinkInvalid:         "Dit geheim kan niet aan een AI-provider-inloggegeven worden gekoppeld",
		ErrAIProviderLinkAndValue:        "Geef een waarde of een gekoppeld geheim op, niet beide",
		ErrAIProviderReferenceText:       "Een ${secret:NAME}-verwijzing kan niet als API-sleutel of clientgeheim worden opgeslagen. Koppel het geheim in plaats daarvan vanuit de kluis",
		ErrAIProviderSecretNotFound:      "Geheim niet gevonden",
		ErrAIProviderLinkedSecretMissing: "Een geheim dat aan deze AI-providerverbinding is gekoppeld bestaat niet meer",
	},
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAIProviderListFailed:         "Abrufen der KI-Anbieterverbindungen fehlgeschlagen",
		ErrAIProviderNotFound:           "KI-Anbieterverbindung nicht gefunden",
		ErrAIProviderNameRequired:       "Ein Verbindungsname ist erforderlich",
		ErrAIProviderTypeRequired:       "Ein Anbietertyp ist erforderlich",
		ErrAIProviderCreateFailed:       "Erstellen der KI-Anbieterverbindung fehlgeschlagen",
		ErrAIProviderUpdateFailed:       "Aktualisieren der KI-Anbieterverbindung fehlgeschlagen",
		ErrAIProviderRemoveFailed:       "Entfernen der KI-Anbieterverbindung fehlgeschlagen",
		ErrAIProviderTestFailed:         "Test der KI-Anbieterverbindung fehlgeschlagen",
		MsgAIProviderDefaultSet:         "Standard-KI-Anbieterverbindung aktualisiert",
		ErrAIProviderOAuthNotConfigured: "Dieser KI-Anbieterverbindung fehlt die Anmeldekonfiguration",
		ErrAIProviderOAuthRejected:      "Die Anmeldeanfrage ist abgelaufen oder wurde abgelehnt; bitte erneut versuchen",
		ErrAIProviderOAuthFailed:        "Die Anmeldung beim KI-Anbieter ist fehlgeschlagen",
		MsgAIProviderOAuthDisconnected:  "Anmeldung beim KI-Anbieter getrennt",

		ErrAIProviderLinkScopeDenied:     "Sie dürfen dieses Secret nicht mit einer KI-Anbieter-Verbindung verknüpfen",
		ErrAIProviderLinkInvalid:         "Dieses Secret kann nicht mit einer KI-Anbieter-Zugangsdaten verknüpft werden",
		ErrAIProviderLinkAndValue:        "Geben Sie einen Wert oder ein verknüpftes Secret an, nicht beides",
		ErrAIProviderReferenceText:       "Ein ${secret:NAME}-Verweis kann nicht als API-Schlüssel oder Client-Secret gespeichert werden. Verknüpfen Sie stattdessen das Secret aus dem Tresor",
		ErrAIProviderSecretNotFound:      "Secret nicht gefunden",
		ErrAIProviderLinkedSecretMissing: "Ein mit dieser KI-Anbieter-Verbindung verknüpftes Secret existiert nicht mehr",
	},
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAIProviderListFailed:         "No se pudieron listar las conexiones de proveedores de IA",
		ErrAIProviderNotFound:           "Conexión de proveedor de IA no encontrada",
		ErrAIProviderNameRequired:       "Se requiere un nombre de conexión",
		ErrAIProviderTypeRequired:       "Se requiere un tipo de proveedor",
		ErrAIProviderCreateFailed:       "No se pudo crear la conexión del proveedor de IA",
		ErrAIProviderUpdateFailed:       "No se pudo actualizar la conexión del proveedor de IA",
		ErrAIProviderRemoveFailed:       "No se pudo eliminar la conexión del proveedor de IA",
		ErrAIProviderTestFailed:         "La prueba de la conexión del proveedor de IA falló",
		MsgAIProviderDefaultSet:         "Conexión de proveedor de IA predeterminada actualizada",
		ErrAIProviderOAuthNotConfigured: "A esta conexión de proveedor de IA le falta la configuración de inicio de sesión",
		ErrAIProviderOAuthRejected:      "La solicitud de inicio de sesión caducó o fue rechazada; inténtalo de nuevo",
		ErrAIProviderOAuthFailed:        "No se pudo iniciar sesión en el proveedor de IA",
		MsgAIProviderOAuthDisconnected:  "Sesión del proveedor de IA desconectada",

		ErrAIProviderLinkScopeDenied:     "No puede vincular este secreto a una conexión de proveedor de IA",
		ErrAIProviderLinkInvalid:         "Este secreto no se puede vincular a una credencial de proveedor de IA",
		ErrAIProviderLinkAndValue:        "Indique un valor o un secreto vinculado, no ambos",
		ErrAIProviderReferenceText:       "Una referencia ${secret:NAME} no se puede guardar como clave de API o secreto de cliente. Vincule en su lugar el secreto desde la bóveda",
		ErrAIProviderSecretNotFound:      "Secreto no encontrado",
		ErrAIProviderLinkedSecretMissing: "Un secreto vinculado a esta conexión de proveedor de IA ya no existe",
	},
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAIProviderListFailed:         "Échec du listage des connexions aux fournisseurs d'IA",
		ErrAIProviderNotFound:           "Connexion au fournisseur d'IA introuvable",
		ErrAIProviderNameRequired:       "Un nom de connexion est obligatoire",
		ErrAIProviderTypeRequired:       "Un type de fournisseur est obligatoire",
		ErrAIProviderCreateFailed:       "Échec de la création de la connexion au fournisseur d'IA",
		ErrAIProviderUpdateFailed:       "Échec de la mise à jour de la connexion au fournisseur d'IA",
		ErrAIProviderRemoveFailed:       "Échec de la suppression de la connexion au fournisseur d'IA",
		ErrAIProviderTestFailed:         "Le test de la connexion au fournisseur d'IA a échoué",
		MsgAIProviderDefaultSet:         "Connexion au fournisseur d'IA par défaut mise à jour",
		ErrAIProviderOAuthNotConfigured: "La configuration de connexion manque pour ce fournisseur d'IA",
		ErrAIProviderOAuthRejected:      "La demande de connexion a expiré ou a été refusée ; veuillez réessayer",
		ErrAIProviderOAuthFailed:        "La connexion au fournisseur d'IA a échoué",
		MsgAIProviderOAuthDisconnected:  "Connexion au fournisseur d'IA déconnectée",

		ErrAIProviderLinkScopeDenied:     "Vous ne pouvez pas lier ce secret à une connexion de fournisseur d'IA",
		ErrAIProviderLinkInvalid:         "Ce secret ne peut pas être lié à un identifiant de fournisseur d'IA",
		ErrAIProviderLinkAndValue:        "Indiquez une valeur ou un secret lié, pas les deux",
		ErrAIProviderReferenceText:       "Une référence ${secret:NAME} ne peut pas être enregistrée comme clé d'API ou secret client. Liez plutôt le secret depuis le coffre",
		ErrAIProviderSecretNotFound:      "Secret introuvable",
		ErrAIProviderLinkedSecretMissing: "Un secret lié à cette connexion de fournisseur d'IA n'existe plus",
	},
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAIProviderListFailed:         "Falha ao listar as ligações a fornecedores de IA",
		ErrAIProviderNotFound:           "Ligação ao fornecedor de IA não encontrada",
		ErrAIProviderNameRequired:       "É obrigatório indicar um nome para a ligação",
		ErrAIProviderTypeRequired:       "É obrigatório indicar um tipo de fornecedor",
		ErrAIProviderCreateFailed:       "Falha ao criar a ligação ao fornecedor de IA",
		ErrAIProviderUpdateFailed:       "Falha ao atualizar a ligação ao fornecedor de IA",
		ErrAIProviderRemoveFailed:       "Falha ao remover a ligação ao fornecedor de IA",
		ErrAIProviderTestFailed:         "O teste da ligação ao fornecedor de IA falhou",
		MsgAIProviderDefaultSet:         "Ligação predefinida ao fornecedor de IA atualizada",
		ErrAIProviderOAuthNotConfigured: "Esta ligação ao fornecedor de IA não tem a configuração de início de sessão",
		ErrAIProviderOAuthRejected:      "O pedido de início de sessão expirou ou foi recusado; tente novamente",
		ErrAIProviderOAuthFailed:        "Falha ao iniciar sessão no fornecedor de IA",
		MsgAIProviderOAuthDisconnected:  "Sessão do fornecedor de IA desligada",

		ErrAIProviderLinkScopeDenied:     "Não pode ligar este segredo a uma ligação a fornecedor de IA",
		ErrAIProviderLinkInvalid:         "Este segredo não pode ser ligado a uma credencial de fornecedor de IA",
		ErrAIProviderLinkAndValue:        "Indique um valor ou um segredo ligado, não ambos",
		ErrAIProviderReferenceText:       "Uma referência ${secret:NAME} não pode ser guardada como chave de API ou segredo de cliente. Ligue o segredo do cofre em vez disso",
		ErrAIProviderSecretNotFound:      "Segredo não encontrado",
		ErrAIProviderLinkedSecretMissing: "Um segredo ligado a esta ligação a fornecedor de IA já não existe",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("ai_providers", ai_providersMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
