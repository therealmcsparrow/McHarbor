// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package mfa

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrMFAStatusFailed   i18n.MsgCode = "err.mfa.status_failed"
	ErrMFAEnrollFailed   i18n.MsgCode = "err.mfa.enroll_failed"
	ErrMFAAlreadyEnabled i18n.MsgCode = "err.mfa.already_enabled"
	ErrMFANotEnrolled    i18n.MsgCode = "err.mfa.not_enrolled"
	ErrMFADisableFailed  i18n.MsgCode = "err.mfa.disable_failed"
)

// mfaMessages holds the six translations of every code above.
var mfaMessages = i18n.Messages{
	i18n.EN: {
		ErrMFAStatusFailed:   "Failed to read the two-factor status",
		ErrMFAEnrollFailed:   "Failed to set up two-factor authentication",
		ErrMFAAlreadyEnabled: "Two-factor authentication is already enabled",
		ErrMFANotEnrolled:    "Two-factor authentication is not set up",
		ErrMFADisableFailed:  "Failed to disable two-factor authentication",
	},
	i18n.NL: {
		ErrMFAStatusFailed:   "Lezen van de tweefactorstatus mislukt",
		ErrMFAEnrollFailed:   "Instellen van tweefactorauthenticatie mislukt",
		ErrMFAAlreadyEnabled: "Tweefactorauthenticatie is al ingeschakeld",
		ErrMFANotEnrolled:    "Tweefactorauthenticatie is niet ingesteld",
		ErrMFADisableFailed:  "Uitschakelen van tweefactorauthenticatie mislukt",
	},
	i18n.DE: {
		ErrMFAStatusFailed:   "Lesen des Zwei-Faktor-Status fehlgeschlagen",
		ErrMFAEnrollFailed:   "Einrichten der Zwei-Faktor-Authentifizierung fehlgeschlagen",
		ErrMFAAlreadyEnabled: "Zwei-Faktor-Authentifizierung ist bereits aktiviert",
		ErrMFANotEnrolled:    "Zwei-Faktor-Authentifizierung ist nicht eingerichtet",
		ErrMFADisableFailed:  "Deaktivieren der Zwei-Faktor-Authentifizierung fehlgeschlagen",
	},
	i18n.ES: {
		ErrMFAStatusFailed:   "No se pudo leer el estado de dos factores",
		ErrMFAEnrollFailed:   "No se pudo configurar la autenticación de dos factores",
		ErrMFAAlreadyEnabled: "La autenticación de dos factores ya está activada",
		ErrMFANotEnrolled:    "La autenticación de dos factores no está configurada",
		ErrMFADisableFailed:  "No se pudo desactivar la autenticación de dos factores",
	},
	i18n.FR: {
		ErrMFAStatusFailed:   "Échec de la lecture de l'état à deux facteurs",
		ErrMFAEnrollFailed:   "Échec de la configuration de l'authentification à deux facteurs",
		ErrMFAAlreadyEnabled: "L'authentification à deux facteurs est déjà activée",
		ErrMFANotEnrolled:    "L'authentification à deux facteurs n'est pas configurée",
		ErrMFADisableFailed:  "Échec de la désactivation de l'authentification à deux facteurs",
	},
	i18n.PT: {
		ErrMFAStatusFailed:   "Falha ao ler o estado de dois fatores",
		ErrMFAEnrollFailed:   "Falha ao configurar a autenticação de dois fatores",
		ErrMFAAlreadyEnabled: "A autenticação de dois fatores já está ativada",
		ErrMFANotEnrolled:    "A autenticação de dois fatores não está configurada",
		ErrMFADisableFailed:  "Falha ao desativar a autenticação de dois fatores",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("mfa", mfaMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
