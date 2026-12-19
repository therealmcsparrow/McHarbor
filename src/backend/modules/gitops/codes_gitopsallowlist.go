// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// GitOps vault allow-list codes. ErrGitopsSecretNotAllowed refuses a deploy from a repository
// whose files reference a vault secret the stack's Git source does not list; it takes the
// stack and the secret, in that order.
const (
	ErrGitopsSecretNotAllowed          i18n.MsgCode = "err.gitops.secret_not_allowed"
	ErrGitopsAllowedSecretsDenied      i18n.MsgCode = "err.gitops.allowed_secrets.denied"
	ErrGitopsAllowedSecretsInvalid     i18n.MsgCode = "err.gitops.allowed_secrets.invalid"
	ErrGitopsAllowedSecretsNeedsStacks i18n.MsgCode = "err.gitops.allowed_secrets.needs_stacks_manage"
	// ErrGitopsComposeTooManyDocuments takes the stack and the document limit, in that order.
	ErrGitopsComposeTooManyDocuments i18n.MsgCode = "err.gitops.compose_too_many_documents"
)

// gitopsAllowListMessages holds the six translations of the codes above.
var gitopsAllowListMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by allow-list codes, not a credential
		ErrGitopsSecretNotAllowed:          "Stack %s: the repository references the vault secret %s, which the stack's Git source does not allow. Add it under Allowed vault secrets on the stack's Git tab",
		ErrGitopsAllowedSecretsDenied:      "Allowing a vault secret needs the secrets.use permission on that secret at its scope; the secret named in the details does not exist or you may not use it",
		ErrGitopsAllowedSecretsInvalid:     "The allowed vault secrets must be at most 100 valid secret names",
		ErrGitopsAllowedSecretsNeedsStacks: "Changing the allowed vault secrets needs the stacks.manage permission on this stack",
		ErrGitopsComposeTooManyDocuments:   "Stack %s: the repository's Compose file has more than %d YAML documents, so it cannot be checked for vault references and is refused",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by allow-list codes, not a credential
		ErrGitopsSecretNotAllowed:          "Stack %s: de repository verwijst naar het kluisgeheim %s, dat de Git-bron van de stack niet toestaat. Voeg het toe onder Toegestane kluisgeheimen op het Git-tabblad van de stack",
		ErrGitopsAllowedSecretsDenied:      "Een kluisgeheim toestaan vraagt de machtiging secrets.use op dat geheim in zijn bereik; het geheim in de details bestaat niet of je mag het niet gebruiken",
		ErrGitopsAllowedSecretsInvalid:     "De toegestane kluisgeheimen moeten maximaal 100 geldige geheimnamen zijn",
		ErrGitopsAllowedSecretsNeedsStacks: "De toegestane kluisgeheimen wijzigen vraagt de machtiging stacks.manage op deze stack",
		ErrGitopsComposeTooManyDocuments:   "Stack %s: het Compose-bestand van de repository heeft meer dan %d YAML-documenten, kan dus niet op kluisverwijzingen worden gecontroleerd en wordt geweigerd",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by allow-list codes, not a credential
		ErrGitopsSecretNotAllowed:          "Stack %s: Das Repository verweist auf das Tresor-Secret %s, das die Git-Quelle des Stacks nicht erlaubt. Fügen Sie es unter Erlaubte Tresor-Secrets im Git-Tab des Stacks hinzu",
		ErrGitopsAllowedSecretsDenied:      "Zum Erlauben eines Tresor-Secrets ist die Berechtigung secrets.use für dieses Secret in seinem Bereich nötig; das in den Details genannte Secret existiert nicht oder Sie dürfen es nicht verwenden",
		ErrGitopsAllowedSecretsInvalid:     "Die erlaubten Tresor-Secrets müssen höchstens 100 gültige Secret-Namen sein",
		ErrGitopsAllowedSecretsNeedsStacks: "Zum Ändern der erlaubten Tresor-Secrets ist die Berechtigung stacks.manage für diesen Stack nötig",
		ErrGitopsComposeTooManyDocuments:   "Stack %s: Die Compose-Datei des Repositorys hat mehr als %d YAML-Dokumente, kann daher nicht auf Tresor-Verweise geprüft werden und wird abgelehnt",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by allow-list codes, not a credential
		ErrGitopsSecretNotAllowed:          "Stack %s: el repositorio hace referencia al secreto de la bóveda %s, que la fuente Git del stack no permite. Añádalo en Secretos de la bóveda permitidos, en la pestaña Git del stack",
		ErrGitopsAllowedSecretsDenied:      "Permitir un secreto de la bóveda requiere el permiso secrets.use sobre ese secreto en su ámbito; el secreto indicado en los detalles no existe o no puede usarlo",
		ErrGitopsAllowedSecretsInvalid:     "Los secretos de la bóveda permitidos deben ser como máximo 100 nombres de secreto válidos",
		ErrGitopsAllowedSecretsNeedsStacks: "Cambiar los secretos de la bóveda permitidos requiere el permiso stacks.manage sobre este stack",
		ErrGitopsComposeTooManyDocuments:   "Stack %s: el archivo Compose del repositorio tiene más de %d documentos YAML, así que no se puede comprobar en busca de referencias a la bóveda y se rechaza",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by allow-list codes, not a credential
		ErrGitopsSecretNotAllowed:          "Stack %s : le dépôt fait référence au secret du coffre %s, que la source Git de la stack n'autorise pas. Ajoutez-le sous Secrets du coffre autorisés, dans l'onglet Git de la stack",
		ErrGitopsAllowedSecretsDenied:      "Autoriser un secret du coffre exige la permission secrets.use sur ce secret dans sa portée ; le secret indiqué dans les détails n'existe pas ou vous ne pouvez pas l'utiliser",
		ErrGitopsAllowedSecretsInvalid:     "Les secrets du coffre autorisés doivent être au plus 100 noms de secret valides",
		ErrGitopsAllowedSecretsNeedsStacks: "Modifier les secrets du coffre autorisés exige la permission stacks.manage sur cette stack",
		ErrGitopsComposeTooManyDocuments:   "Stack %s : le fichier Compose du dépôt contient plus de %d documents YAML ; il ne peut donc pas être vérifié pour les références au coffre et il est refusé",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by allow-list codes, not a credential
		ErrGitopsSecretNotAllowed:          "Stack %s: o repositório faz referência ao segredo do cofre %s, que a origem Git da stack não permite. Adicione-o em Segredos do cofre permitidos, na aba Git da stack",
		ErrGitopsAllowedSecretsDenied:      "Permitir um segredo do cofre requer a permissão secrets.use nesse segredo no seu escopo; o segredo indicado nos detalhes não existe ou você não pode usá-lo",
		ErrGitopsAllowedSecretsInvalid:     "Os segredos do cofre permitidos devem ser no máximo 100 nomes de segredo válidos",
		ErrGitopsAllowedSecretsNeedsStacks: "Alterar os segredos do cofre permitidos requer a permissão stacks.manage nesta stack",
		ErrGitopsComposeTooManyDocuments:   "Stack %s: o arquivo Compose do repositório tem mais de %d documentos YAML, por isso não pode ser verificado quanto a referências ao cofre e é recusado",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("gitops", gitopsAllowListMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
