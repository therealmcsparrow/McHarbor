// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package auth

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrSudoFailed          i18n.MsgCode = "err.auth.sudo_failed"
	ErrOIDCProvisionFailed i18n.MsgCode = "err.oidc.provision_failed"
)

// authBaseMessages holds the six translations of every code above.
var authBaseMessages = i18n.Messages{
	i18n.EN: {
		ErrSudoFailed:          "Re-authentication failed",
		ErrOIDCProvisionFailed: "Failed to provision user account",
	},
	i18n.NL: {
		ErrSudoFailed:          "Herauthenticatie mislukt",
		ErrOIDCProvisionFailed: "Kan gebruikersaccount niet aanmaken",
	},
	i18n.DE: {
		ErrSudoFailed:          "Erneute Anmeldung fehlgeschlagen",
		ErrOIDCProvisionFailed: "Benutzerkonto konnte nicht erstellt werden",
	},
	i18n.ES: {
		ErrSudoFailed:          "Error al volver a autenticarse",
		ErrOIDCProvisionFailed: "No se pudo aprovisionar la cuenta de usuario",
	},
	i18n.FR: {
		ErrSudoFailed:          "Échec de la ré-authentification",
		ErrOIDCProvisionFailed: "Échec de la configuration du compte utilisateur",
	},
	i18n.PT: {
		ErrSudoFailed:          "Falha na reautenticação",
		ErrOIDCProvisionFailed: "Falha ao provisionar a conta do usuário",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("auth", authBaseMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
