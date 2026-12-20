// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrGitOpsApprovalExpired i18n.MsgCode = "err.gitops.approval_expired"
	// ErrParkExpiryOutOfRange refuses a parked step-up expiry outside 15 minutes to 72 hours.
	ErrParkExpiryOutOfRange i18n.MsgCode = "err.approvals.park_expiry_out_of_range"
)

// approvalsMessages holds the six translations of every code above.
var approvalsMessages = i18n.Messages{
	i18n.EN: {
		ErrGitOpsApprovalExpired: "Approval request has expired",
		ErrParkExpiryOutOfRange:  "The parked request expiry must be between 15 minutes and 72 hours",
	},
	i18n.NL: {
		ErrGitOpsApprovalExpired: "Goedkeuringsverzoek is verlopen",
		ErrParkExpiryOutOfRange:  "De vervaltijd van een geparkeerd verzoek moet tussen 15 minuten en 72 uur liggen",
	},
	i18n.DE: {
		ErrGitOpsApprovalExpired: "Genehmigungsanfrage ist abgelaufen",
		ErrParkExpiryOutOfRange:  "Die Ablaufzeit einer geparkten Anfrage muss zwischen 15 Minuten und 72 Stunden liegen",
	},
	i18n.ES: {
		ErrGitOpsApprovalExpired: "La solicitud de aprobación ha caducado",
		ErrParkExpiryOutOfRange:  "La caducidad de una solicitud aparcada debe estar entre 15 minutos y 72 horas",
	},
	i18n.FR: {
		ErrGitOpsApprovalExpired: "La demande d'approbation a expiré",
		ErrParkExpiryOutOfRange:  "Le délai d'expiration d'une demande en attente doit être compris entre 15 minutes et 72 heures",
	},
	i18n.PT: {
		ErrGitOpsApprovalExpired: "A solicitação de aprovação expirou",
		ErrParkExpiryOutOfRange:  "A expiração de um pedido em espera tem de estar entre 15 minutos e 72 horas",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("approvals", approvalsMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
