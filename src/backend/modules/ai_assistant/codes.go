// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ai_assistant

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// MCP endpoint codes: the switch, the API-key requirement and held actions.
const (
	ErrMCPDisabled              i18n.MsgCode = "err.mcp.disabled"
	ErrMCPAPIKeyRequired        i18n.MsgCode = "err.mcp.api_key_required"
	ErrMCPRateLimited           i18n.MsgCode = "err.mcp.rate_limited"
	ErrMCPSettingsFailed        i18n.MsgCode = "err.mcp.settings_failed"
	ErrMCPActionNotFound        i18n.MsgCode = "err.mcp.action_not_found"
	ErrMCPActionFailed          i18n.MsgCode = "err.mcp.action_failed"
	ErrCodeMCPActionNotWaiting  i18n.MsgCode = "err.mcp.action_not_waiting"
	ErrMCPSessionRequired       i18n.MsgCode = "err.mcp.session_required"
	ErrCodeMCPKeyNoLongerAllows i18n.MsgCode = "err.mcp.key_no_longer_allows"
)

// mcpMessages holds the six translations of the codes above.
var mcpMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // translated error text that names an API key, not a credential
		ErrMCPDisabled:              "The MCP endpoint is switched off. Turn it on under Settings, AI, MCP",
		ErrMCPAPIKeyRequired:        "The MCP endpoint only accepts an API key, not a browser session",
		ErrMCPRateLimited:           "Too many MCP calls from this key; wait a minute and try again",
		ErrMCPSettingsFailed:        "Could not save the MCP setting",
		ErrMCPActionNotFound:        "That held action was not found",
		ErrMCPActionFailed:          "The held action could not be completed",
		ErrCodeMCPActionNotWaiting:  "That action is no longer waiting for approval",
		ErrMCPSessionRequired:       "Approving agent actions and switching the MCP endpoint need a signed-in session, not an API key",
		ErrCodeMCPKeyNoLongerAllows: "The API key that asked for this action no longer allows it, so it was not run",
	},
	i18n.NL: { //nolint:gosec // translated error text that names an API key, not a credential
		ErrMCPDisabled:              "Het MCP-eindpunt staat uit. Zet het aan via Instellingen, AI, MCP",
		ErrMCPAPIKeyRequired:        "Het MCP-eindpunt accepteert alleen een API-sleutel, geen browsersessie",
		ErrMCPRateLimited:           "Te veel MCP-aanroepen met deze sleutel; wacht een minuut en probeer het opnieuw",
		ErrMCPSettingsFailed:        "De MCP-instelling kon niet worden opgeslagen",
		ErrMCPActionNotFound:        "Die tegengehouden actie is niet gevonden",
		ErrMCPActionFailed:          "De tegengehouden actie kon niet worden voltooid",
		ErrCodeMCPActionNotWaiting:  "Die actie wacht niet meer op goedkeuring",
		ErrMCPSessionRequired:       "Agentacties goedkeuren en het MCP-eindpunt schakelen vraagt een aangemelde sessie, geen API-sleutel",
		ErrCodeMCPKeyNoLongerAllows: "De API-sleutel die om deze actie vroeg staat haar niet meer toe, dus ze is niet uitgevoerd",
	},
	i18n.DE: { //nolint:gosec // translated error text that names an API key, not a credential
		ErrMCPDisabled:              "Der MCP-Endpunkt ist ausgeschaltet. Schalten Sie ihn unter Einstellungen, KI, MCP ein",
		ErrMCPAPIKeyRequired:        "Der MCP-Endpunkt akzeptiert nur einen API-Schlüssel, keine Browsersitzung",
		ErrMCPRateLimited:           "Zu viele MCP-Aufrufe mit diesem Schlüssel; warten Sie eine Minute und versuchen Sie es erneut",
		ErrMCPSettingsFailed:        "Die MCP-Einstellung konnte nicht gespeichert werden",
		ErrMCPActionNotFound:        "Diese zurückgehaltene Aktion wurde nicht gefunden",
		ErrMCPActionFailed:          "Die zurückgehaltene Aktion konnte nicht abgeschlossen werden",
		ErrCodeMCPActionNotWaiting:  "Diese Aktion wartet nicht mehr auf Freigabe",
		ErrMCPSessionRequired:       "Agentenaktionen freigeben und den MCP-Endpunkt schalten erfordert eine angemeldete Sitzung, keinen API-Schlüssel",
		ErrCodeMCPKeyNoLongerAllows: "Der API-Schlüssel, der diese Aktion angefordert hat, erlaubt sie nicht mehr, daher wurde sie nicht ausgeführt",
	},
	i18n.ES: { //nolint:gosec // translated error text that names an API key, not a credential
		ErrMCPDisabled:              "El endpoint MCP está desactivado. Actívelo en Configuración, IA, MCP",
		ErrMCPAPIKeyRequired:        "El endpoint MCP solo acepta una clave de API, no una sesión del navegador",
		ErrMCPRateLimited:           "Demasiadas llamadas MCP con esta clave; espere un minuto y vuelva a intentarlo",
		ErrMCPSettingsFailed:        "No se pudo guardar el ajuste de MCP",
		ErrMCPActionNotFound:        "No se encontró esa acción retenida",
		ErrMCPActionFailed:          "No se pudo completar la acción retenida",
		ErrCodeMCPActionNotWaiting:  "Esa acción ya no está esperando aprobación",
		ErrMCPSessionRequired:       "Aprobar acciones de agentes y cambiar el endpoint MCP requiere una sesión iniciada, no una clave de API",
		ErrCodeMCPKeyNoLongerAllows: "La clave de API que pidió esta acción ya no la permite, así que no se ejecutó",
	},
	i18n.FR: { //nolint:gosec // translated error text that names an API key, not a credential
		ErrMCPDisabled:              "Le point de terminaison MCP est désactivé. Activez-le dans Paramètres, IA, MCP",
		ErrMCPAPIKeyRequired:        "Le point de terminaison MCP n’accepte qu’une clé d’API, pas une session de navigateur",
		ErrMCPRateLimited:           "Trop d’appels MCP avec cette clé ; attendez une minute et réessayez",
		ErrMCPSettingsFailed:        "Impossible d’enregistrer le réglage MCP",
		ErrMCPActionNotFound:        "Cette action retenue est introuvable",
		ErrMCPActionFailed:          "L’action retenue n’a pas pu être menée à bien",
		ErrCodeMCPActionNotWaiting:  "Cette action n’attend plus d’approbation",
		ErrMCPSessionRequired:       "Approuver les actions d’agents et basculer le point de terminaison MCP exigent une session ouverte, pas une clé d’API",
		ErrCodeMCPKeyNoLongerAllows: "La clé d’API qui a demandé cette action ne l’autorise plus ; elle n’a donc pas été exécutée",
	},
	i18n.PT: { //nolint:gosec // translated error text that names an API key, not a credential
		ErrMCPDisabled:              "O endpoint MCP está desativado. Ative-o em Configurações, IA, MCP",
		ErrMCPAPIKeyRequired:        "O endpoint MCP aceita apenas uma chave de API, não uma sessão do navegador",
		ErrMCPRateLimited:           "Chamadas MCP demais com esta chave; aguarde um minuto e tente de novo",
		ErrMCPSettingsFailed:        "Não foi possível salvar a configuração do MCP",
		ErrMCPActionNotFound:        "Essa ação retida não foi encontrada",
		ErrMCPActionFailed:          "Não foi possível concluir a ação retida",
		ErrCodeMCPActionNotWaiting:  "Essa ação não está mais aguardando aprovação",
		ErrMCPSessionRequired:       "Aprovar ações de agentes e ligar ou desligar o endpoint MCP exige uma sessão iniciada, não uma chave de API",
		ErrCodeMCPKeyNoLongerAllows: "A chave de API que pediu esta ação não a permite mais, então ela não foi executada",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("ai_assistant", mcpMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
