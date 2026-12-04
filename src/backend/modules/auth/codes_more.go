// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package auth

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrAuthInvalidCredentials        i18n.MsgCode = "err.auth.invalid_credentials"
	ErrAuthSetupCompleted            i18n.MsgCode = "err.auth.setup_completed"
	ErrProfileIdentityProviderLocked i18n.MsgCode = "err.profile.identity_provider_locked"
	ErrCodeMFAChallengeInvalid       i18n.MsgCode = "err.mfa.challenge_invalid"
)

// authMoreMessages holds the six translations of every code above.
var authMoreMessages = i18n.Messages{
	i18n.EN: {
		ErrAuthInvalidCredentials:        "Invalid username or password",
		ErrAuthSetupCompleted:            "Setup already completed; users already exist",
		ErrProfileIdentityProviderLocked: "Display name and email are managed by your identity provider",
		ErrCodeMFAChallengeInvalid:       "Invalid or expired two-factor challenge",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by auth codes, not a credential
		ErrAuthInvalidCredentials:        "Ongeldige gebruikersnaam of wachtwoord",
		ErrAuthSetupCompleted:            "Installatie al voltooid; er bestaan al gebruikers",
		ErrProfileIdentityProviderLocked: "Weergavenaam en e-mailadres worden beheerd door uw identity provider",
		ErrCodeMFAChallengeInvalid:       "Ongeldige of verlopen tweefactoruitdaging",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by auth codes, not a credential
		ErrAuthInvalidCredentials:        "Ung\u00fcltiger Benutzername oder Passwort",
		ErrAuthSetupCompleted:            "Einrichtung bereits abgeschlossen; Benutzer existieren bereits",
		ErrProfileIdentityProviderLocked: "Anzeigename und E-Mail werden von Ihrem Identity Provider verwaltet",
		ErrCodeMFAChallengeInvalid:       "Ungültige oder abgelaufene Zwei-Faktor-Anfrage",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by auth codes, not a credential
		ErrAuthInvalidCredentials:        "Nombre de usuario o contraseña no válidos",
		ErrAuthSetupCompleted:            "Configuración ya completada; los usuarios ya existen",
		ErrProfileIdentityProviderLocked: "El nombre para mostrar y el correo electrónico los gestiona tu proveedor de identidad",
		ErrCodeMFAChallengeInvalid:       "Desafío de dos factores no válido o caducado",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by auth codes, not a credential
		ErrAuthInvalidCredentials:        "Nom d'utilisateur ou mot de passe invalide",
		ErrAuthSetupCompleted:            "Configuration déjà terminée ; les utilisateurs existent déjà",
		ErrProfileIdentityProviderLocked: "Le nom affiché et l'adresse e-mail sont gérés par votre fournisseur d'identité",
		ErrCodeMFAChallengeInvalid:       "Défi à deux facteurs invalide ou expiré",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by auth codes, not a credential
		ErrAuthInvalidCredentials:        "Nome de usuário ou senha inválidos",
		ErrAuthSetupCompleted:            "Configuração já concluída; já existem usuários",
		ErrProfileIdentityProviderLocked: "O nome de exibicao e o e-mail sao gerenciados pelo seu provedor de identidade",
		ErrCodeMFAChallengeInvalid:       "Desafio de dois fatores inválido ou expirado",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("auth", authMoreMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
