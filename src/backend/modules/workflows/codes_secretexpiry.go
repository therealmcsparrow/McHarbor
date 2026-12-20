// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import (
	"context"
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// ErrWorkflowSecretExpired fails a node whose configuration references a vault secret past its
// expiry date under a policy that blocks on expiry; the message names the secret (one Tf argument).
const ErrWorkflowSecretExpired i18n.MsgCode = "err.workflow.secret_expired" //nolint:gosec // G101: an i18n message code, not a credential

// ErrWorkflowSecretExpiredHidden is the same refusal for a run whose caller may not view the
// secret, so it names none.
const ErrWorkflowSecretExpiredHidden i18n.MsgCode = "err.workflow.secret_expired_hidden" //nolint:gosec // G101: an i18n message code, not a credential

// secretExpiryMessages holds the six translations of the codes above.
var secretExpiryMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by a workflow code, not a credential
		ErrWorkflowSecretExpired:       "The vault secret %s has expired and its policy blocks new use; rotate it and update its expiry date, then run the workflow again",
		ErrWorkflowSecretExpiredHidden: "A vault secret this node uses has expired and its policy blocks new use; ask someone who can see it to rotate it and update its expiry date, then run the workflow again",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by a workflow code, not a credential
		ErrWorkflowSecretExpired:       "Het kluisgeheim %s is verlopen en het beleid blokkeert nieuw gebruik; roteer het en werk de vervaldatum bij, en start de workflow daarna opnieuw",
		ErrWorkflowSecretExpiredHidden: "Een kluisgeheim dat dit knooppunt gebruikt is verlopen en het beleid blokkeert nieuw gebruik; vraag iemand die het kan zien om het te roteren en de vervaldatum bij te werken, en start de workflow daarna opnieuw",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by a workflow code, not a credential
		ErrWorkflowSecretExpired:       "Das Tresor-Secret %s ist abgelaufen und seine Richtlinie sperrt neue Verwendung; rotieren Sie es, aktualisieren Sie das Ablaufdatum und führen Sie den Workflow erneut aus",
		ErrWorkflowSecretExpiredHidden: "Ein Tresor-Secret, das dieser Knoten verwendet, ist abgelaufen und seine Richtlinie sperrt neue Verwendung; bitten Sie jemanden, der es sehen darf, es zu rotieren und das Ablaufdatum zu aktualisieren, und führen Sie den Workflow dann erneut aus",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by a workflow code, not a credential
		ErrWorkflowSecretExpired:       "El secreto de la bóveda %s ha caducado y su política bloquea nuevos usos; rótelo, actualice su fecha de caducidad y vuelva a ejecutar el flujo de trabajo",
		ErrWorkflowSecretExpiredHidden: "Un secreto de la bóveda que usa este nodo ha caducado y su política bloquea nuevos usos; pida a alguien que pueda verlo que lo rote y actualice su fecha de caducidad, y vuelva a ejecutar el flujo de trabajo",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by a workflow code, not a credential
		ErrWorkflowSecretExpired:       "Le secret du coffre %s a expiré et sa politique bloque tout nouvel usage ; faites-le tourner, mettez à jour sa date d'expiration, puis relancez le workflow",
		ErrWorkflowSecretExpiredHidden: "Un secret du coffre utilisé par ce nœud a expiré et sa politique bloque tout nouvel usage ; demandez à quelqu'un qui peut le voir de le faire tourner et de mettre à jour sa date d'expiration, puis relancez le workflow",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by a workflow code, not a credential
		ErrWorkflowSecretExpired:       "O segredo do cofre %s expirou e a sua política bloqueia novas utilizações; rode-o, atualize a data de expiração e execute o fluxo de trabalho novamente",
		ErrWorkflowSecretExpiredHidden: "Um segredo do cofre que este nó usa expirou e a sua política bloqueia novas utilizações; peça a quem o possa ver que o rode e atualize a data de expiração, e execute o fluxo de trabalho novamente",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("workflows-secret-expiry", secretExpiryMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}

// expiryViewer is the vault an expiry refusal asks whether the caller may see the secret's name;
// nil (no vault, or a resolver that cannot answer) withholds the name.
func (s *Service) expiryViewer() secrets.ExpiredViewer {
	if s == nil || s.secretResolver == nil {
		return nil
	}
	viewer, ok := s.secretResolver.(secrets.ExpiredViewer)
	if !ok {
		return nil
	}
	return viewer
}

// nodeSecretError turns a failed secret resolution into the error a node run reports: an expired,
// blocked secret answers the coded message, naming it only to a caller who may view it in the
// vault, as a deploy does; every other error passes through unchanged.
func (s *Service) nodeSecretError(ctx context.Context, err error) error {
	name, expired := secrets.ExpiredNameFor(ctx, s.expiryViewer(), err)
	switch {
	case !expired:
		return err
	case name == "":
		return errors.New(i18n.T(i18n.FromContext(ctx), ErrWorkflowSecretExpiredHidden))
	}
	return errors.New(i18n.Tf(i18n.FromContext(ctx), ErrWorkflowSecretExpired, name))
}
