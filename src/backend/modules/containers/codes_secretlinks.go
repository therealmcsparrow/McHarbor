// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// ErrContainerSecretRefUnlinked refuses a recreate that would resolve a vault reference McHarbor
// never linked for the container; the response data names the variable.
const ErrContainerSecretRefUnlinked i18n.MsgCode = "err.container.secret_ref_unlinked"

// secretLinkMessages holds the six translations of the code above.
var secretLinkMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by a container code, not a credential
		ErrContainerSecretRefUnlinked: "A variable refers to a vault secret that was never linked to this container. Link it in McHarbor with the secrets.use permission, or remove the reference; the variable is named in the details",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by a container code, not a credential
		ErrContainerSecretRefUnlinked: "Een variabele verwijst naar een kluisgeheim dat nooit aan deze container is gekoppeld. Koppel het in McHarbor met de machtiging secrets.use, of verwijder de verwijzing; de variabele staat in de details",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by a container code, not a credential
		ErrContainerSecretRefUnlinked: "Eine Variable verweist auf ein Tresor-Secret, das nie mit diesem Container verknüpft wurde. Verknüpfen Sie es in McHarbor mit der Berechtigung secrets.use oder entfernen Sie den Verweis; die Variable steht in den Details",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by a container code, not a credential
		ErrContainerSecretRefUnlinked: "Una variable hace referencia a un secreto de la bóveda que nunca se vinculó a este contenedor. Vincúlelo en McHarbor con el permiso secrets.use o quite la referencia; la variable figura en los detalles",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by a container code, not a credential
		ErrContainerSecretRefUnlinked: "Une variable fait référence à un secret du coffre jamais lié à ce conteneur. Liez-le dans McHarbor avec la permission secrets.use, ou retirez la référence ; la variable figure dans les détails",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by a container code, not a credential
		ErrContainerSecretRefUnlinked: "Uma variável faz referência a um segredo do cofre que nunca foi vinculado a este contêiner. Vincule-o no McHarbor com a permissão secrets.use, ou remova a referência; a variável aparece nos detalhes",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("containers", secretLinkMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
