// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ai_providers

import (
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// expiryViewer is the vault an expiry refusal asks whether the caller may see the secret's name;
// nil (no vault) withholds the name.
func (h *Handler) expiryViewer() secrets.ExpiredViewer {
	if h.svc == nil || h.svc.vault == nil {
		return nil
	}
	return h.svc.vault
}

// ErrAIProviderSecretExpired refuses an AI provider credential read whose linked vault secret has
// expired under a policy that blocks on expiry; the message names the secret (one Tf argument).
const ErrAIProviderSecretExpired i18n.MsgCode = "err.ai_provider.secret_expired"

// ErrAIProviderSecretExpiredHidden is the same refusal for a caller who may not view the secret,
// so it names none.
const ErrAIProviderSecretExpiredHidden i18n.MsgCode = "err.ai_provider.secret_expired_hidden"

// secretExpiryMessages holds the six translations of the codes above.
var secretExpiryMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by an AI provider code, not a credential
		ErrAIProviderSecretExpired:       "The AI provider credential links to the vault secret %s, which has expired and whose policy blocks new use; rotate it and update its expiry date, or link another secret",
		ErrAIProviderSecretExpiredHidden: "The AI provider credential links to a vault secret that has expired and whose policy blocks new use; ask someone who can see it to rotate it, or link another secret",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by an AI provider code, not a credential
		ErrAIProviderSecretExpired:       "De referentie van de AI-provider verwijst naar het kluisgeheim %s, dat verlopen is en waarvan het beleid nieuw gebruik blokkeert; roteer het en werk de vervaldatum bij, of koppel een ander geheim",
		ErrAIProviderSecretExpiredHidden: "De referentie van de AI-provider verwijst naar een kluisgeheim dat verlopen is en waarvan het beleid nieuw gebruik blokkeert; vraag iemand die het kan zien om het te roteren, of koppel een ander geheim",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by an AI provider code, not a credential
		ErrAIProviderSecretExpired:       "Der Zugang des KI-Anbieters verweist auf das Tresor-Secret %s, das abgelaufen ist und dessen Richtlinie neue Verwendung sperrt; rotieren Sie es und aktualisieren Sie das Ablaufdatum oder verknüpfen Sie ein anderes Secret",
		ErrAIProviderSecretExpiredHidden: "Der Zugang des KI-Anbieters verweist auf ein Tresor-Secret, das abgelaufen ist und dessen Richtlinie neue Verwendung sperrt; bitten Sie jemanden, der es sehen kann, es zu rotieren, oder verknüpfen Sie ein anderes Secret",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by an AI provider code, not a credential
		ErrAIProviderSecretExpired:       "La credencial del proveedor de IA hace referencia al secreto de la bóveda %s, que ha caducado y cuya política bloquea nuevos usos; rótelo y actualice su fecha de caducidad, o vincule otro secreto",
		ErrAIProviderSecretExpiredHidden: "La credencial del proveedor de IA hace referencia a un secreto de la bóveda que ha caducado y cuya política bloquea nuevos usos; pida a alguien que pueda verlo que lo rote, o vincule otro secreto",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by an AI provider code, not a credential
		ErrAIProviderSecretExpired:       "L'identifiant du fournisseur d'IA fait référence au secret du coffre %s, qui a expiré et dont la politique bloque tout nouvel usage ; faites-le tourner et mettez à jour sa date d'expiration, ou liez un autre secret",
		ErrAIProviderSecretExpiredHidden: "L'identifiant du fournisseur d'IA fait référence à un secret du coffre qui a expiré et dont la politique bloque tout nouvel usage ; demandez à quelqu'un qui peut le voir de le faire tourner, ou liez un autre secret",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by an AI provider code, not a credential
		ErrAIProviderSecretExpired:       "A credencial do fornecedor de IA faz referência ao segredo do cofre %s, que expirou e cuja política bloqueia novas utilizações; rode-o e atualize a data de expiração, ou associe outro segredo",
		ErrAIProviderSecretExpiredHidden: "A credencial do fornecedor de IA faz referência a um segredo do cofre que expirou e cuja política bloqueia novas utilizações; peça a alguém que o possa ver para o rodar, ou associe outro segredo",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("ai-providers-secret-expiry", secretExpiryMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
