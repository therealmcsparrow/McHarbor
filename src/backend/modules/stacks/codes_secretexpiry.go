// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// ErrStackSecretExpired fails a deploy that needs a vault secret past its expiry date whose policy
// blocks on expiry; the message names the secret (one Tf argument), so the operator knows what to rotate.
const ErrStackSecretExpired i18n.MsgCode = "err.stack.secret_expired"

// ErrStackSecretExpiredHidden is the same refusal for a caller who may not view the secret, so it
// names none.
const ErrStackSecretExpiredHidden i18n.MsgCode = "err.stack.secret_expired_hidden"

// secretExpiryMessages holds the six translations of the code above.
var secretExpiryMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by a stack code, not a credential
		ErrStackSecretExpired:       "The vault secret %s has expired and its policy blocks new use; rotate it and update its expiry date, then deploy again",
		ErrStackSecretExpiredHidden: "A vault secret this stack needs has expired and its policy blocks new use; ask someone who can see it to rotate it and update its expiry date, then deploy again",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by a stack code, not a credential
		ErrStackSecretExpired:       "Het kluisgeheim %s is verlopen en het beleid blokkeert nieuw gebruik; roteer het en werk de vervaldatum bij, en deploy daarna opnieuw",
		ErrStackSecretExpiredHidden: "Een kluisgeheim dat deze stack nodig heeft is verlopen en het beleid blokkeert nieuw gebruik; vraag iemand die het kan zien om het te roteren en de vervaldatum bij te werken, en deploy daarna opnieuw",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by a stack code, not a credential
		ErrStackSecretExpired:       "Das Tresor-Secret %s ist abgelaufen und seine Richtlinie sperrt neue Verwendung; rotieren Sie es, aktualisieren Sie das Ablaufdatum und deployen Sie erneut",
		ErrStackSecretExpiredHidden: "Ein Tresor-Secret, das dieser Stack benötigt, ist abgelaufen und seine Richtlinie sperrt neue Verwendung; bitten Sie jemanden, der es sehen darf, es zu rotieren und das Ablaufdatum zu aktualisieren, und deployen Sie dann erneut",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by a stack code, not a credential
		ErrStackSecretExpired:       "El secreto de la bóveda %s ha caducado y su política bloquea nuevos usos; rótelo, actualice su fecha de caducidad y vuelva a desplegar",
		ErrStackSecretExpiredHidden: "Un secreto de la bóveda que necesita esta pila ha caducado y su política bloquea nuevos usos; pida a alguien que pueda verlo que lo rote y actualice su fecha de caducidad, y vuelva a desplegar",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by a stack code, not a credential
		ErrStackSecretExpired:       "Le secret du coffre %s a expiré et sa politique bloque tout nouvel usage ; faites-le tourner, mettez à jour sa date d'expiration, puis redéployez",
		ErrStackSecretExpiredHidden: "Un secret du coffre dont cette pile a besoin a expiré et sa politique bloque tout nouvel usage ; demandez à quelqu'un qui peut le voir de le faire tourner et de mettre à jour sa date d'expiration, puis redéployez",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by a stack code, not a credential
		ErrStackSecretExpired:       "O segredo do cofre %s expirou e a sua política bloqueia novas utilizações; rode-o, atualize a data de expiração e volte a implementar",
		ErrStackSecretExpiredHidden: "Um segredo do cofre de que esta stack precisa expirou e a sua política bloqueia novas utilizações; peça a quem o possa ver que o rode e atualize a data de expiração, e volte a implementar",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("stacks-secret-expiry", secretExpiryMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}

// expiryViewer is the vault an expiry refusal asks whether the caller may see the secret's name;
// nil (no vault) withholds the name.
func (s *Service) expiryViewer() secrets.ExpiredViewer {
	if s == nil || s.resolver == nil {
		return nil
	}
	viewer, ok := s.resolver.(secrets.ExpiredViewer)
	if !ok {
		return nil
	}
	return viewer
}

// deploySecretError is the operator-facing message of a failed secret resolution: an expired,
// blocked secret answers the coded message, naming it only to a caller who may view it in the vault;
// everything else goes through composeSecretError.
func (s *Service) deploySecretError(ctx context.Context, err error) string {
	switch {
	case errors.Is(err, docker.ErrSealedNotOwner), errors.Is(err, docker.ErrSealedNoOwner):
		return i18n.T(i18n.FromContext(ctx), ErrStackSealedForeign)
	case errors.Is(err, docker.ErrSealedRootMissing):
		return i18n.T(i18n.FromContext(ctx), ErrStackSealedRootMissing)
	}
	name, expired := secrets.ExpiredNameFor(ctx, s.expiryViewer(), err)
	switch {
	case !expired:
		return composeSecretError(err)
	case name == "":
		return i18n.T(i18n.FromContext(ctx), ErrStackSecretExpiredHidden)
	}
	return i18n.Tf(i18n.FromContext(ctx), ErrStackSecretExpired, name)
}
