// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package identity

import (
	"context"
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// expiryViewer is the vault an expiry refusal asks whether the caller may see the secret's name;
// nil (no vault) withholds the name.
func (h *Handler) expiryViewer() secrets.ExpiredViewer {
	if h.service == nil {
		return nil
	}
	return h.service.expiryViewer()
}

// expiryViewer is the service's vault as an ExpiredViewer, nil when it has none.
func (s *Service) expiryViewer() secrets.ExpiredViewer {
	if s == nil || s.vault == nil {
		return nil
	}
	return s.vault
}

// expiredStepDetail is the connection test's step text for an expired linked secret: it names the
// secret only to a caller who may view it, the rule the routes' expiry refusals follow.
func expiredStepDetail(ctx context.Context, viewer secrets.ExpiredViewer, err error) (string, bool) {
	name, expired := secrets.ExpiredNameFor(ctx, viewer, err)
	switch {
	case !expired:
		return "", false
	case name == "":
		return "a linked vault secret has expired and its policy blocks new use; ask someone who can see it to rotate it, or link another secret", true
	}
	return fmt.Sprintf("the linked vault secret %s has expired and its policy blocks new use; rotate it and update its expiry date, or link another secret", name), true
}

// ErrIdentitySecretExpired refuses an identity provider whose linked setting points at a vault
// secret that has expired under a policy that blocks on expiry; the message names the secret.
const ErrIdentitySecretExpired i18n.MsgCode = "err.identity.secret_expired"

// ErrIdentitySecretExpiredHidden is the same refusal for a caller who may not view the secret, so
// it names none.
const ErrIdentitySecretExpiredHidden i18n.MsgCode = "err.identity.secret_expired_hidden"

// secretExpiryMessages holds the six translations of the codes above.
var secretExpiryMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by an identity code, not a credential
		ErrIdentitySecretExpired:       "A setting of this identity provider links to the vault secret %s, which has expired and whose policy blocks new use; rotate it and update its expiry date, or link another secret",
		ErrIdentitySecretExpiredHidden: "A setting of this identity provider links to a vault secret that has expired and whose policy blocks new use; ask someone who can see it to rotate it, or link another secret",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by an identity code, not a credential
		ErrIdentitySecretExpired:       "Een instelling van deze identiteitsprovider verwijst naar het kluisgeheim %s, dat verlopen is en waarvan het beleid nieuw gebruik blokkeert; roteer het en werk de vervaldatum bij, of koppel een ander geheim",
		ErrIdentitySecretExpiredHidden: "Een instelling van deze identiteitsprovider verwijst naar een kluisgeheim dat verlopen is en waarvan het beleid nieuw gebruik blokkeert; vraag iemand die het kan zien om het te roteren, of koppel een ander geheim",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by an identity code, not a credential
		ErrIdentitySecretExpired:       "Eine Einstellung dieses Identitätsanbieters verweist auf das Tresor-Secret %s, das abgelaufen ist und dessen Richtlinie neue Verwendung sperrt; rotieren Sie es und aktualisieren Sie das Ablaufdatum oder verknüpfen Sie ein anderes Secret",
		ErrIdentitySecretExpiredHidden: "Eine Einstellung dieses Identitätsanbieters verweist auf ein Tresor-Secret, das abgelaufen ist und dessen Richtlinie neue Verwendung sperrt; bitten Sie jemanden, der es sehen kann, es zu rotieren, oder verknüpfen Sie ein anderes Secret",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by an identity code, not a credential
		ErrIdentitySecretExpired:       "Un ajuste de este proveedor de identidad hace referencia al secreto de la bóveda %s, que ha caducado y cuya política bloquea nuevos usos; rótelo y actualice su fecha de caducidad, o vincule otro secreto",
		ErrIdentitySecretExpiredHidden: "Un ajuste de este proveedor de identidad hace referencia a un secreto de la bóveda que ha caducado y cuya política bloquea nuevos usos; pida a alguien que pueda verlo que lo rote, o vincule otro secreto",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by an identity code, not a credential
		ErrIdentitySecretExpired:       "Un paramètre de ce fournisseur d'identité fait référence au secret du coffre %s, qui a expiré et dont la politique bloque tout nouvel usage ; faites-le tourner et mettez à jour sa date d'expiration, ou liez un autre secret",
		ErrIdentitySecretExpiredHidden: "Un paramètre de ce fournisseur d'identité fait référence à un secret du coffre qui a expiré et dont la politique bloque tout nouvel usage ; demandez à quelqu'un qui peut le voir de le faire tourner, ou liez un autre secret",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by an identity code, not a credential
		ErrIdentitySecretExpired:       "Uma definição deste fornecedor de identidade faz referência ao segredo do cofre %s, que expirou e cuja política bloqueia novas utilizações; rode-o e atualize a data de expiração, ou associe outro segredo",
		ErrIdentitySecretExpiredHidden: "Uma definição deste fornecedor de identidade faz referência a um segredo do cofre que expirou e cuja política bloqueia novas utilizações; peça a alguém que o possa ver para o rodar, ou associe outro segredo",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("identity-secret-expiry", secretExpiryMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
