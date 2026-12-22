// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Codes of a token rotation over the agent's own connection.
const (
	ErrAgentRotateOffline       i18n.MsgCode = "err.agent.rotate_offline"
	ErrAgentRotateBusy          i18n.MsgCode = "err.agent.rotate_busy"
	ErrAgentRotateUnsupported   i18n.MsgCode = "err.agent.rotate_unsupported"
	ErrAgentRotateNotPersistent i18n.MsgCode = "err.agent.rotate_not_persistent"
	ErrAgentRotateUnconfirmed   i18n.MsgCode = "err.agent.rotate_unconfirmed"
	MsgAgentTokenRotated        i18n.MsgCode = "msg.agent.token_rotated"
)

// rotationMessages holds the six translations of the codes above.
var rotationMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAgentRotateOffline:       "The agent is not connected, so its token cannot be rotated now",
		ErrAgentRotateBusy:          "A token rotation is already running for this agent; try again in a few minutes",
		ErrAgentRotateUnsupported:   "This agent cannot rotate its token; update the agent first",
		ErrAgentRotateNotPersistent: "The agent has nowhere lasting to store a new token: mount a volume on its data directory",
		ErrAgentRotateUnconfirmed:   "The agent did not confirm the new token. Both tokens work until it reconnects",
		MsgAgentTokenRotated:        "Agent token rotated",
	},
	i18n.NL: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAgentRotateOffline:       "De agent is niet verbonden, dus het token kan nu niet worden gewisseld",
		ErrAgentRotateBusy:          "Er loopt al een tokenwissel voor deze agent; probeer het over een paar minuten opnieuw",
		ErrAgentRotateUnsupported:   "Deze agent kan zijn token niet wisselen; werk eerst de agent bij",
		ErrAgentRotateNotPersistent: "De agent kan een nieuw token nergens blijvend opslaan: koppel een volume aan de datamap",
		ErrAgentRotateUnconfirmed:   "De agent heeft het nieuwe token niet bevestigd. Beide tokens werken tot hij opnieuw verbindt",
		MsgAgentTokenRotated:        "Agenttoken gewisseld",
	},
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAgentRotateOffline:       "Der Agent ist nicht verbunden, daher kann sein Token jetzt nicht gewechselt werden",
		ErrAgentRotateBusy:          "Für diesen Agenten läuft bereits ein Tokenwechsel; versuchen Sie es in einigen Minuten erneut",
		ErrAgentRotateUnsupported:   "Dieser Agent kann sein Token nicht wechseln; aktualisieren Sie zuerst den Agenten",
		ErrAgentRotateNotPersistent: "Der Agent kann ein neues Token nirgends dauerhaft speichern: Binden Sie ein Volume an sein Datenverzeichnis",
		ErrAgentRotateUnconfirmed:   "Der Agent hat das neue Token nicht bestätigt. Beide Token funktionieren, bis er sich neu verbindet",
		MsgAgentTokenRotated:        "Agent-Token gewechselt",
	},
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAgentRotateOffline:       "El agente no está conectado, así que ahora no se puede rotar su token",
		ErrAgentRotateBusy:          "Ya hay una rotación de token en curso para este agente; inténtelo de nuevo en unos minutos",
		ErrAgentRotateUnsupported:   "Este agente no puede rotar su token; actualice primero el agente",
		ErrAgentRotateNotPersistent: "El agente no tiene dónde guardar de forma duradera un token nuevo: monte un volumen en su directorio de datos",
		ErrAgentRotateUnconfirmed:   "El agente no confirmó el token nuevo. Ambos tokens funcionan hasta que vuelva a conectarse",
		MsgAgentTokenRotated:        "Token del agente rotado",
	},
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAgentRotateOffline:       "L'agent n'est pas connecté, son jeton ne peut donc pas être renouvelé maintenant",
		ErrAgentRotateBusy:          "Un renouvellement de jeton est déjà en cours pour cet agent ; réessayez dans quelques minutes",
		ErrAgentRotateUnsupported:   "Cet agent ne peut pas renouveler son jeton ; mettez d'abord l'agent à jour",
		ErrAgentRotateNotPersistent: "L'agent n'a aucun emplacement durable pour un nouveau jeton : montez un volume sur son répertoire de données",
		ErrAgentRotateUnconfirmed:   "L'agent n'a pas confirmé le nouveau jeton. Les deux jetons fonctionnent jusqu'à sa reconnexion",
		MsgAgentTokenRotated:        "Jeton de l'agent renouvelé",
	},
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAgentRotateOffline:       "O agente não está ligado, por isso o token não pode ser rodado agora",
		ErrAgentRotateBusy:          "Já está em curso uma rotação de token para este agente; tente novamente dentro de alguns minutos",
		ErrAgentRotateUnsupported:   "Este agente não consegue rodar o token; atualize primeiro o agente",
		ErrAgentRotateNotPersistent: "O agente não tem onde guardar de forma duradoura um token novo: monte um volume no diretório de dados",
		ErrAgentRotateUnconfirmed:   "O agente não confirmou o token novo. Ambos os tokens funcionam até voltar a ligar-se",
		MsgAgentTokenRotated:        "Token do agente rodado",
	},
}
