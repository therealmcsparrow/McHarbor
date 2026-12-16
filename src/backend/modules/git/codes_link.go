// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package git

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Codes for linking a repository's credential, API token and key passphrase to a vault secret.
const (
	ErrGitLinkScopeDenied     i18n.MsgCode = "err.git.link_scope_denied"
	ErrGitLinkInvalid         i18n.MsgCode = "err.git.link_invalid"
	ErrGitLinkAndValue        i18n.MsgCode = "err.git.link_and_value"
	ErrGitReferenceText       i18n.MsgCode = "err.git.reference_text"
	ErrGitUnlinkNeedsValue    i18n.MsgCode = "err.git.unlink_needs_value"
	ErrGitSecretNotFound      i18n.MsgCode = "err.git.secret_not_found"
	ErrGitLinkedSecretMissing i18n.MsgCode = "err.git.linked_secret_missing"
)

// gitLinkMessages holds the six translations of the link codes above.
var gitLinkMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: i18n message text, not a credential
		ErrGitLinkScopeDenied:     "You may not link this secret to a Git repository",
		ErrGitLinkInvalid:         "This secret cannot be linked here. The API token and key passphrase only exist on an SSH-key repository, and a system secret cannot be linked",
		ErrGitLinkAndValue:        "Provide a value or a linked secret, not both",
		ErrGitReferenceText:       "A ${secret:NAME} reference cannot be saved as a credential, token or passphrase. Link the secret from the vault instead",
		ErrGitUnlinkNeedsValue:    "Unlinking would leave this repository without a credential. Send a new value or another secret with it",
		ErrGitSecretNotFound:      "Secret not found",
		ErrGitLinkedSecretMissing: "A secret linked to this Git repository no longer exists",
	},
	i18n.NL: { //nolint:gosec // G101: i18n message text, not a credential
		ErrGitLinkScopeDenied:     "U mag dit geheim niet aan een Git-repository koppelen",
		ErrGitLinkInvalid:         "Dit geheim kan hier niet worden gekoppeld. De API-token en de wachtwoordzin van de sleutel bestaan alleen bij een SSH-sleutelrepository, en een systeemgeheim kan niet worden gekoppeld",
		ErrGitLinkAndValue:        "Geef een waarde of een gekoppeld geheim op, niet beide",
		ErrGitReferenceText:       "Een ${secret:NAME}-verwijzing kan niet als inloggegeven, token of wachtzin worden opgeslagen. Koppel het geheim in plaats daarvan vanuit de kluis",
		ErrGitUnlinkNeedsValue:    "Ontkoppelen laat deze repository zonder referentie achter. Stuur een nieuwe waarde of een ander geheim mee",
		ErrGitSecretNotFound:      "Geheim niet gevonden",
		ErrGitLinkedSecretMissing: "Een geheim dat aan deze Git-repository is gekoppeld bestaat niet meer",
	},
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
		ErrGitLinkScopeDenied:     "Sie dürfen dieses Secret nicht mit einem Git-Repository verknüpfen",
		ErrGitLinkInvalid:         "Dieses Secret kann hier nicht verknüpft werden. API-Token und Schlüssel-Passphrase gibt es nur bei einem SSH-Schlüssel-Repository, und ein System-Secret kann nicht verknüpft werden",
		ErrGitLinkAndValue:        "Geben Sie einen Wert oder ein verknüpftes Secret an, nicht beides",
		ErrGitReferenceText:       "Ein ${secret:NAME}-Verweis kann nicht als Zugangsdaten, Token oder Passphrase gespeichert werden. Verknüpfen Sie stattdessen das Secret aus dem Tresor",
		ErrGitUnlinkNeedsValue:    "Durch das Aufheben der Verknüpfung hätte dieses Repository keine Zugangsdaten mehr. Senden Sie einen neuen Wert oder ein anderes Secret mit",
		ErrGitSecretNotFound:      "Secret nicht gefunden",
		ErrGitLinkedSecretMissing: "Ein mit diesem Git-Repository verknüpftes Secret existiert nicht mehr",
	},
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
		ErrGitLinkScopeDenied:     "No puede vincular este secreto a un repositorio Git",
		ErrGitLinkInvalid:         "Este secreto no se puede vincular aquí. El token de API y la frase de contraseña de la clave solo existen en un repositorio con clave SSH, y un secreto del sistema no se puede vincular",
		ErrGitLinkAndValue:        "Indique un valor o un secreto vinculado, no ambos",
		ErrGitReferenceText:       "Una referencia ${secret:NAME} no se puede guardar como credencial, token o frase de contraseña. Vincule en su lugar el secreto desde la bóveda",
		ErrGitUnlinkNeedsValue:    "Al desvincular, este repositorio se quedaría sin credencial. Envíe también un valor nuevo u otro secreto",
		ErrGitSecretNotFound:      "Secreto no encontrado",
		ErrGitLinkedSecretMissing: "Un secreto vinculado a este repositorio Git ya no existe",
	},
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
		ErrGitLinkScopeDenied:     "Vous ne pouvez pas lier ce secret à un dépôt Git",
		ErrGitLinkInvalid:         "Ce secret ne peut pas être lié ici. Le jeton d'API et la phrase secrète de la clé n'existent que sur un dépôt à clé SSH, et un secret système ne peut pas être lié",
		ErrGitLinkAndValue:        "Indiquez une valeur ou un secret lié, pas les deux",
		ErrGitReferenceText:       "Une référence ${secret:NAME} ne peut pas être enregistrée comme identifiant, jeton ou phrase secrète. Liez plutôt le secret depuis le coffre",
		ErrGitUnlinkNeedsValue:    "Délier laisserait ce dépôt sans identifiant. Envoyez aussi une nouvelle valeur ou un autre secret",
		ErrGitSecretNotFound:      "Secret introuvable",
		ErrGitLinkedSecretMissing: "Un secret lié à ce dépôt Git n'existe plus",
	},
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
		ErrGitLinkScopeDenied:     "Você não pode vincular este segredo a um repositório Git",
		ErrGitLinkInvalid:         "Este segredo não pode ser vinculado aqui. O token de API e a frase secreta da chave só existem em um repositório com chave SSH, e um segredo do sistema não pode ser vinculado",
		ErrGitLinkAndValue:        "Informe um valor ou um segredo vinculado, não ambos",
		ErrGitReferenceText:       "Uma referência ${secret:NAME} não pode ser guardada como credencial, token ou frase secreta. Vincule o segredo do cofre em vez disso",
		ErrGitUnlinkNeedsValue:    "Desvincular deixaria este repositório sem credencial. Envie também um novo valor ou outro segredo",
		ErrGitSecretNotFound:      "Segredo não encontrado",
		ErrGitLinkedSecretMissing: "Um segredo vinculado a este repositório Git não existe mais",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("git", gitLinkMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
