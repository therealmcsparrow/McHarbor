// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package environments

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Codes for linking an environment's TLS CA, client certificate and client key to a vault secret.
const (
	ErrEnvTLSLinkScopeDenied     i18n.MsgCode = "err.env.tls_link_scope_denied"
	ErrEnvTLSLinkInvalid         i18n.MsgCode = "err.env.tls_link_invalid"
	ErrEnvTLSReferenceText       i18n.MsgCode = "err.env.tls_reference_text"
	ErrEnvTLSLinkAndValue        i18n.MsgCode = "err.env.tls_link_and_value"
	ErrEnvTLSSecretNotFound      i18n.MsgCode = "err.env.tls_secret_not_found"
	ErrEnvTLSLinkedSecretMissing i18n.MsgCode = "err.env.tls_linked_secret_missing"
)

// envTLSLinkMessages holds the six translations of the codes above.
var envTLSLinkMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by an environment TLS code, not a credential
		ErrEnvTLSLinkScopeDenied:     "You may not link this secret to this environment",
		ErrEnvTLSLinkInvalid:         "This secret cannot be linked to an environment's TLS material",
		ErrEnvTLSReferenceText:       "A ${secret:NAME} reference cannot be saved as TLS material. Link the secret from the vault instead",
		ErrEnvTLSLinkAndValue:        "Provide a value or a linked secret for each TLS field, not both",
		ErrEnvTLSSecretNotFound:      "Secret not found",
		ErrEnvTLSLinkedSecretMissing: "A secret linked to this environment's TLS material no longer exists",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by an environment TLS code, not a credential
		ErrEnvTLSLinkScopeDenied:     "U mag dit geheim niet aan deze omgeving koppelen",
		ErrEnvTLSLinkInvalid:         "Dit geheim kan niet aan het TLS-materiaal van een omgeving worden gekoppeld",
		ErrEnvTLSReferenceText:       "Een ${secret:NAME}-verwijzing kan niet als TLS-materiaal worden opgeslagen. Koppel het geheim in plaats daarvan vanuit de kluis",
		ErrEnvTLSLinkAndValue:        "Geef voor elk TLS-veld een waarde of een gekoppeld geheim op, niet beide",
		ErrEnvTLSSecretNotFound:      "Geheim niet gevonden",
		ErrEnvTLSLinkedSecretMissing: "Een geheim dat aan het TLS-materiaal van deze omgeving is gekoppeld bestaat niet meer",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by an environment TLS code, not a credential
		ErrEnvTLSLinkScopeDenied:     "Sie dürfen dieses Secret nicht mit dieser Umgebung verknüpfen",
		ErrEnvTLSLinkInvalid:         "Dieses Secret kann nicht mit dem TLS-Material einer Umgebung verknüpft werden",
		ErrEnvTLSReferenceText:       "Ein ${secret:NAME}-Verweis kann nicht als TLS-Material gespeichert werden. Verknüpfen Sie stattdessen das Secret aus dem Tresor",
		ErrEnvTLSLinkAndValue:        "Geben Sie für jedes TLS-Feld einen Wert oder ein verknüpftes Secret an, nicht beides",
		ErrEnvTLSSecretNotFound:      "Secret nicht gefunden",
		ErrEnvTLSLinkedSecretMissing: "Ein mit dem TLS-Material dieser Umgebung verknüpftes Secret existiert nicht mehr",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by an environment TLS code, not a credential
		ErrEnvTLSLinkScopeDenied:     "No puede vincular este secreto a este entorno",
		ErrEnvTLSLinkInvalid:         "Este secreto no se puede vincular al material TLS de un entorno",
		ErrEnvTLSReferenceText:       "Una referencia ${secret:NAME} no se puede guardar como material TLS. Vincule en su lugar el secreto desde la bóveda",
		ErrEnvTLSLinkAndValue:        "Indique un valor o un secreto vinculado para cada campo TLS, no ambos",
		ErrEnvTLSSecretNotFound:      "Secreto no encontrado",
		ErrEnvTLSLinkedSecretMissing: "Un secreto vinculado al material TLS de este entorno ya no existe",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by an environment TLS code, not a credential
		ErrEnvTLSLinkScopeDenied:     "Vous ne pouvez pas lier ce secret à cet environnement",
		ErrEnvTLSLinkInvalid:         "Ce secret ne peut pas être lié au matériel TLS d'un environnement",
		ErrEnvTLSReferenceText:       "Une référence ${secret:NAME} ne peut pas être enregistrée comme matériel TLS. Liez plutôt le secret depuis le coffre",
		ErrEnvTLSLinkAndValue:        "Indiquez une valeur ou un secret lié pour chaque champ TLS, pas les deux",
		ErrEnvTLSSecretNotFound:      "Secret introuvable",
		ErrEnvTLSLinkedSecretMissing: "Un secret lié au matériel TLS de cet environnement n'existe plus",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by an environment TLS code, not a credential
		ErrEnvTLSLinkScopeDenied:     "Você não pode vincular este segredo a este ambiente",
		ErrEnvTLSLinkInvalid:         "Este segredo não pode ser vinculado ao material TLS de um ambiente",
		ErrEnvTLSReferenceText:       "Uma referência ${secret:NAME} não pode ser guardada como material TLS. Vincule o segredo do cofre em vez disso",
		ErrEnvTLSLinkAndValue:        "Informe um valor ou um segredo vinculado para cada campo TLS, não ambos",
		ErrEnvTLSSecretNotFound:      "Segredo não encontrado",
		ErrEnvTLSLinkedSecretMissing: "Um segredo vinculado ao material TLS deste ambiente não existe mais",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("environments", envTLSLinkMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
