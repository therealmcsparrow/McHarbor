// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package git

import (
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// expiryViewer is the vault an expiry refusal asks whether the caller may see the secret's name;
// nil (no vault) withholds the name.
func (h *Handler) expiryViewer() secrets.ExpiredViewer {
	if h.service == nil || h.service.vault == nil {
		return nil
	}
	return h.service.vault
}

// ErrGitSecretExpired refuses a Git credential read whose linked vault secret has expired under a
// policy that blocks on expiry; the message names the secret (one Tf argument).
const ErrGitSecretExpired i18n.MsgCode = "err.git.secret_expired"

// ErrGitSecretExpiredHidden is the same refusal for a caller who may not view the secret, so it
// names none.
const ErrGitSecretExpiredHidden i18n.MsgCode = "err.git.secret_expired_hidden"

// secretExpiryMessages holds the six translations of the codes above.
var secretExpiryMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by a git code, not a credential
		ErrGitSecretExpired:       "The Git credential links to the vault secret %s, which has expired and whose policy blocks new use; rotate it and update its expiry date, or link another secret",
		ErrGitSecretExpiredHidden: "The Git credential links to a vault secret that has expired and whose policy blocks new use; ask someone who can see it to rotate it, or link another secret",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by a git code, not a credential
		ErrGitSecretExpired:       "De Git-referentie verwijst naar het kluisgeheim %s, dat verlopen is en waarvan het beleid nieuw gebruik blokkeert; roteer het en werk de vervaldatum bij, of koppel een ander geheim",
		ErrGitSecretExpiredHidden: "De Git-referentie verwijst naar een kluisgeheim dat verlopen is en waarvan het beleid nieuw gebruik blokkeert; vraag iemand die het kan zien om het te roteren, of koppel een ander geheim",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by a git code, not a credential
		ErrGitSecretExpired:       "Der Git-Zugang verweist auf das Tresor-Secret %s, das abgelaufen ist und dessen Richtlinie neue Verwendung sperrt; rotieren Sie es und aktualisieren Sie das Ablaufdatum oder verknüpfen Sie ein anderes Secret",
		ErrGitSecretExpiredHidden: "Der Git-Zugang verweist auf ein Tresor-Secret, das abgelaufen ist und dessen Richtlinie neue Verwendung sperrt; bitten Sie jemanden, der es sehen kann, es zu rotieren, oder verknüpfen Sie ein anderes Secret",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by a git code, not a credential
		ErrGitSecretExpired:       "La credencial de Git hace referencia al secreto de la bóveda %s, que ha caducado y cuya política bloquea nuevos usos; rótelo y actualice su fecha de caducidad, o vincule otro secreto",
		ErrGitSecretExpiredHidden: "La credencial de Git hace referencia a un secreto de la bóveda que ha caducado y cuya política bloquea nuevos usos; pida a alguien que pueda verlo que lo rote, o vincule otro secreto",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by a git code, not a credential
		ErrGitSecretExpired:       "L'identifiant Git fait référence au secret du coffre %s, qui a expiré et dont la politique bloque tout nouvel usage ; faites-le tourner et mettez à jour sa date d'expiration, ou liez un autre secret",
		ErrGitSecretExpiredHidden: "L'identifiant Git fait référence à un secret du coffre qui a expiré et dont la politique bloque tout nouvel usage ; demandez à quelqu'un qui peut le voir de le faire tourner, ou liez un autre secret",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by a git code, not a credential
		ErrGitSecretExpired:       "A credencial Git faz referência ao segredo do cofre %s, que expirou e cuja política bloqueia novas utilizações; rode-o e atualize a data de expiração, ou associe outro segredo",
		ErrGitSecretExpiredHidden: "A credencial Git faz referência a um segredo do cofre que expirou e cuja política bloqueia novas utilizações; peça a alguém que o possa ver para o rodar, ou associe outro segredo",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("git-secret-expiry", secretExpiryMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
