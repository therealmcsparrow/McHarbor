// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes of unlinking one credential link from a secret's Policy tab.
const (
	ErrSecretReferenceNotFound i18n.MsgCode = "err.secret.reference_not_found"
	ErrSecretReferenceNotLink  i18n.MsgCode = "err.secret.reference_not_link"
	ErrSecretUnlinkFailed      i18n.MsgCode = "err.secret.unlink_failed"
)

// unlinkMessages holds the six translations of every code above.
var unlinkMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretReferenceNotFound: "This secret has no such reference",
		ErrSecretReferenceNotLink:  "Only a credential link can be unlinked here; edit the resource that uses the secret by name instead",
		ErrSecretUnlinkFailed:      "Failed to unlink the credential from this secret",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretReferenceNotFound: "Dit secret heeft geen zodanige verwijzing",
		ErrSecretReferenceNotLink:  "Hier kan alleen een referentiekoppeling worden losgekoppeld; bewerk in plaats daarvan de resource die het secret op naam gebruikt",
		ErrSecretUnlinkFailed:      "Kon de referentie niet van dit secret loskoppelen",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretReferenceNotFound: "Dieses Secret hat keine solche Referenz",
		ErrSecretReferenceNotLink:  "Hier lässt sich nur eine Zugangsdaten-Verknüpfung lösen; bearbeiten Sie stattdessen die Ressource, die das Secret per Namen verwendet",
		ErrSecretUnlinkFailed:      "Die Zugangsdaten konnten nicht von diesem Secret gelöst werden",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretReferenceNotFound: "Este secreto no tiene esa referencia",
		ErrSecretReferenceNotLink:  "Aquí solo se puede desvincular un enlace de credencial; edite en su lugar el recurso que usa el secreto por nombre",
		ErrSecretUnlinkFailed:      "No se pudo desvincular la credencial de este secreto",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretReferenceNotFound: "Ce secret n'a pas cette référence",
		ErrSecretReferenceNotLink:  "Seul un lien d'identifiant peut être délié ici ; modifiez plutôt la ressource qui utilise le secret par son nom",
		ErrSecretUnlinkFailed:      "Impossible de délier l'identifiant de ce secret",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretReferenceNotFound: "Este segredo não tem essa referência",
		ErrSecretReferenceNotLink:  "Aqui só se pode desligar uma ligação de credencial; edite antes o recurso que usa o segredo pelo nome",
		ErrSecretUnlinkFailed:      "Não foi possível desligar a credencial deste segredo",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("secrets-unlink", unlinkMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
