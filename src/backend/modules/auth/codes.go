// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package auth

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// ErrIdentityDirectoryUnavailable answers a directory sign-in the directory itself
// could not serve. It is kept apart from invalid credentials because a user told
// their password is wrong during an outage retries into their own lockout.
const ErrIdentityDirectoryUnavailable i18n.MsgCode = "err.identity.directory_unavailable"

// identityLoginMessages holds the six translations of the directory sign-in codes.
var identityLoginMessages = i18n.Messages{
	i18n.EN: {ErrIdentityDirectoryUnavailable: "The directory could not be reached. Try again shortly or contact your administrator."},
	i18n.NL: {ErrIdentityDirectoryUnavailable: "De directory is niet bereikbaar. Probeer het zo opnieuw of neem contact op met je beheerder."},
	i18n.DE: {ErrIdentityDirectoryUnavailable: "Das Verzeichnis ist nicht erreichbar. Versuchen Sie es gleich erneut oder wenden Sie sich an Ihren Administrator."},
	i18n.ES: {ErrIdentityDirectoryUnavailable: "No se pudo contactar con el directorio. Inténtelo de nuevo en breve o contacte con su administrador."},
	i18n.FR: {ErrIdentityDirectoryUnavailable: "L'annuaire est injoignable. Réessayez dans un instant ou contactez votre administrateur."},
	i18n.PT: {ErrIdentityDirectoryUnavailable: "Não foi possível contactar o diretório. Tente novamente em breve ou contacte o seu administrador."},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("auth", identityLoginMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
