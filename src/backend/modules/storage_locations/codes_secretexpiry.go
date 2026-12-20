// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package storage_locations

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

// ErrStorageSecretExpired refuses a storage location credential read whose linked vault secret has
// expired under a policy that blocks on expiry; the message names the secret (one Tf argument).
const ErrStorageSecretExpired i18n.MsgCode = "err.storage_location.secret_expired"

// ErrStorageSecretExpiredHidden is the same refusal for a caller who may not view the secret, so
// it names none.
const ErrStorageSecretExpiredHidden i18n.MsgCode = "err.storage_location.secret_expired_hidden"

// secretExpiryMessages holds the six translations of the codes above.
var secretExpiryMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by a storage code, not a credential
		ErrStorageSecretExpired:       "A credential of this storage location links to the vault secret %s, which has expired and whose policy blocks new use; rotate it and update its expiry date, or link another secret",
		ErrStorageSecretExpiredHidden: "A credential of this storage location links to a vault secret that has expired and whose policy blocks new use; ask someone who can see it to rotate it, or link another secret",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by a storage code, not a credential
		ErrStorageSecretExpired:       "Een referentie van deze opslaglocatie verwijst naar het kluisgeheim %s, dat verlopen is en waarvan het beleid nieuw gebruik blokkeert; roteer het en werk de vervaldatum bij, of koppel een ander geheim",
		ErrStorageSecretExpiredHidden: "Een referentie van deze opslaglocatie verwijst naar een kluisgeheim dat verlopen is en waarvan het beleid nieuw gebruik blokkeert; vraag iemand die het kan zien om het te roteren, of koppel een ander geheim",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by a storage code, not a credential
		ErrStorageSecretExpired:       "Ein Zugang dieses Speicherorts verweist auf das Tresor-Secret %s, das abgelaufen ist und dessen Richtlinie neue Verwendung sperrt; rotieren Sie es und aktualisieren Sie das Ablaufdatum oder verknüpfen Sie ein anderes Secret",
		ErrStorageSecretExpiredHidden: "Ein Zugang dieses Speicherorts verweist auf ein Tresor-Secret, das abgelaufen ist und dessen Richtlinie neue Verwendung sperrt; bitten Sie jemanden, der es sehen kann, es zu rotieren, oder verknüpfen Sie ein anderes Secret",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by a storage code, not a credential
		ErrStorageSecretExpired:       "Una credencial de esta ubicación de almacenamiento hace referencia al secreto de la bóveda %s, que ha caducado y cuya política bloquea nuevos usos; rótelo y actualice su fecha de caducidad, o vincule otro secreto",
		ErrStorageSecretExpiredHidden: "Una credencial de esta ubicación de almacenamiento hace referencia a un secreto de la bóveda que ha caducado y cuya política bloquea nuevos usos; pida a alguien que pueda verlo que lo rote, o vincule otro secreto",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by a storage code, not a credential
		ErrStorageSecretExpired:       "Un identifiant de cet emplacement de stockage fait référence au secret du coffre %s, qui a expiré et dont la politique bloque tout nouvel usage ; faites-le tourner et mettez à jour sa date d'expiration, ou liez un autre secret",
		ErrStorageSecretExpiredHidden: "Un identifiant de cet emplacement de stockage fait référence à un secret du coffre qui a expiré et dont la politique bloque tout nouvel usage ; demandez à quelqu'un qui peut le voir de le faire tourner, ou liez un autre secret",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by a storage code, not a credential
		ErrStorageSecretExpired:       "Uma credencial deste local de armazenamento faz referência ao segredo do cofre %s, que expirou e cuja política bloqueia novas utilizações; rode-o e atualize a data de expiração, ou associe outro segredo",
		ErrStorageSecretExpiredHidden: "Uma credencial deste local de armazenamento faz referência a um segredo do cofre que expirou e cuja política bloqueia novas utilizações; peça a alguém que o possa ver para o rodar, ou associe outro segredo",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("storage-locations-secret-expiry", secretExpiryMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
