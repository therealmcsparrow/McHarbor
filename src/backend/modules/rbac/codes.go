// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrRBACPolicyNotFound i18n.MsgCode = "err.rbac.policy_not_found"
	ErrRBACPolicyInvalid  i18n.MsgCode = "err.rbac.policy_invalid"
	ErrRBACPolicyTimeout  i18n.MsgCode = "err.rbac.policy_timeout"
	MsgRBACPolicyRemoved  i18n.MsgCode = "msg.rbac.policy_removed"
	// ErrRBACPolicyGrantNotHeld refuses a policy change whose author lacks a key it grants or guards.
	ErrRBACPolicyGrantNotHeld i18n.MsgCode = "err.rbac.policy_grant_not_held"
)

// rbacMessages holds the six translations of every code above.
var rbacMessages = i18n.Messages{
	i18n.EN: {
		ErrRBACPolicyNotFound:     "Policy not found",
		ErrRBACPolicyInvalid:      "Invalid policy",
		ErrRBACPolicyTimeout:      "Policy evaluation timed out",
		MsgRBACPolicyRemoved:      "Policy removed",
		ErrRBACPolicyGrantNotHeld: "You cannot write a policy that grants or guards a permission you do not hold yourself",
	},
	i18n.NL: {
		ErrRBACPolicyNotFound:     "Beleid niet gevonden",
		ErrRBACPolicyInvalid:      "Ongeldig beleid",
		ErrRBACPolicyTimeout:      "Beleidsevaluatie is verlopen",
		MsgRBACPolicyRemoved:      "Beleid verwijderd",
		ErrRBACPolicyGrantNotHeld: "Je kunt geen beleid schrijven dat een recht toekent of bewaakt dat je zelf niet hebt",
	},
	i18n.DE: {
		ErrRBACPolicyNotFound:     "Richtlinie nicht gefunden",
		ErrRBACPolicyInvalid:      "Ungültige Richtlinie",
		ErrRBACPolicyTimeout:      "Zeitüberschreitung bei der Richtlinienauswertung",
		MsgRBACPolicyRemoved:      "Richtlinie entfernt",
		ErrRBACPolicyGrantNotHeld: "Du kannst keine Richtlinie schreiben, die eine Berechtigung gewährt oder schützt, die du selbst nicht besitzt",
	},
	i18n.ES: {
		ErrRBACPolicyNotFound:     "Política no encontrada",
		ErrRBACPolicyInvalid:      "Política no válida",
		ErrRBACPolicyTimeout:      "La evaluación de la política agotó el tiempo de espera",
		MsgRBACPolicyRemoved:      "Política eliminada",
		ErrRBACPolicyGrantNotHeld: "No puedes escribir una política que conceda o proteja un permiso que tú no tienes",
	},
	i18n.FR: {
		ErrRBACPolicyNotFound:     "Stratégie introuvable",
		ErrRBACPolicyInvalid:      "Stratégie invalide",
		ErrRBACPolicyTimeout:      "L'évaluation de la stratégie a expiré",
		MsgRBACPolicyRemoved:      "Stratégie supprimée",
		ErrRBACPolicyGrantNotHeld: "Vous ne pouvez pas écrire une stratégie qui accorde ou protège une autorisation que vous ne détenez pas vous-même",
	},
	i18n.PT: {
		ErrRBACPolicyNotFound:     "Política não encontrada",
		ErrRBACPolicyInvalid:      "Política inválida",
		ErrRBACPolicyTimeout:      "A avaliação da política excedeu o tempo limite",
		MsgRBACPolicyRemoved:      "Política removida",
		ErrRBACPolicyGrantNotHeld: "Não pode escrever uma política que conceda ou proteja uma permissão que você próprio não tem",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("rbac", rbacMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
