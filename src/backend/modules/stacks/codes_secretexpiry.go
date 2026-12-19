// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// ErrStackSecretExpired fails a deploy that needs a vault secret past its expiry date whose policy
// blocks on expiry; the message names the secret (one Tf argument), so the operator knows what to rotate.
const ErrStackSecretExpired i18n.MsgCode = "err.stack.secret_expired"

// secretExpiryMessages holds the six translations of the code above.
var secretExpiryMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by a stack code, not a credential
		ErrStackSecretExpired: "The vault secret %s has expired and its policy blocks new use; rotate it and update its expiry date, then deploy again",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by a stack code, not a credential
		ErrStackSecretExpired: "Het kluisgeheim %s is verlopen en het beleid blokkeert nieuw gebruik; roteer het en werk de vervaldatum bij, en deploy daarna opnieuw",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by a stack code, not a credential
		ErrStackSecretExpired: "Das Tresor-Secret %s ist abgelaufen und seine Richtlinie sperrt neue Verwendung; rotieren Sie es, aktualisieren Sie das Ablaufdatum und deployen Sie erneut",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by a stack code, not a credential
		ErrStackSecretExpired: "El secreto de la bóveda %s ha caducado y su política bloquea nuevos usos; rótelo, actualice su fecha de caducidad y vuelva a desplegar",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by a stack code, not a credential
		ErrStackSecretExpired: "Le secret du coffre %s a expiré et sa politique bloque tout nouvel usage ; faites-le tourner, mettez à jour sa date d'expiration, puis redéployez",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by a stack code, not a credential
		ErrStackSecretExpired: "O segredo do cofre %s expirou e a sua política bloqueia novas utilizações; rode-o, atualize a data de expiração e volte a implementar",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("stacks-secret-expiry", secretExpiryMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}

// deploySecretError is the operator-facing message of a failed secret resolution: an expired,
// blocked secret answers the coded message naming it; everything else goes through composeSecretError.
func deploySecretError(ctx context.Context, err error) string {
	var expired *secrets.SecretExpiredError
	if errors.As(err, &expired) {
		return i18n.Tf(i18n.FromContext(ctx), ErrStackSecretExpired, expired.Name)
	}
	return composeSecretError(err)
}
