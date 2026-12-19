// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package appstore

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// ErrAppStoreSecretReferenceDenied ends an install whose variable references a vault secret the
// installer may not use; the message names the variable and the secret (Tf arguments, in order).
const ErrAppStoreSecretReferenceDenied i18n.MsgCode = "err.appstore.secret_reference_denied"

// secretRefMessages holds the six translations of the code above.
var secretRefMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by an App Store code, not a credential
		ErrAppStoreSecretReferenceDenied: "The variable %s refers to the vault secret %s, which does not exist here or which you may not use; installing with it needs the secrets.use permission on that secret",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by an App Store code, not a credential
		ErrAppStoreSecretReferenceDenied: "De variabele %s verwijst naar het kluisgeheim %s, dat hier niet bestaat of dat je niet mag gebruiken; ermee installeren vraagt het recht secrets.use op dat geheim",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by an App Store code, not a credential
		ErrAppStoreSecretReferenceDenied: "Die Variable %s verweist auf das Tresor-Secret %s, das hier nicht existiert oder das Sie nicht verwenden dürfen; die Installation damit erfordert das Recht secrets.use für dieses Secret",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by an App Store code, not a credential
		ErrAppStoreSecretReferenceDenied: "La variable %s hace referencia al secreto de la bóveda %s, que no existe aquí o que no puede usar; instalar con él requiere el permiso secrets.use sobre ese secreto",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by an App Store code, not a credential
		ErrAppStoreSecretReferenceDenied: "La variable %s fait référence au secret du coffre %s, qui n'existe pas ici ou que vous ne pouvez pas utiliser ; installer avec lui demande la permission secrets.use sur ce secret",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by an App Store code, not a credential
		ErrAppStoreSecretReferenceDenied: "A variável %s faz referência ao segredo do cofre %s, que não existe aqui ou que você não pode usar; instalar com ele exige a permissão secrets.use sobre esse segredo",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("appstore-secret-refs", secretRefMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
