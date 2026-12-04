// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrGitOpsApprovalExpired i18n.MsgCode = "err.gitops.approval_expired"
)

// approvalsMessages holds the six translations of every code above.
var approvalsMessages = i18n.Messages{
	i18n.EN: {
		ErrGitOpsApprovalExpired: "Approval request has expired",
	},
	i18n.NL: {
		ErrGitOpsApprovalExpired: "Goedkeuringsverzoek is verlopen",
	},
	i18n.DE: {
		ErrGitOpsApprovalExpired: "Genehmigungsanfrage ist abgelaufen",
	},
	i18n.ES: {
		ErrGitOpsApprovalExpired: "La solicitud de aprobación ha caducado",
	},
	i18n.FR: {
		ErrGitOpsApprovalExpired: "La demande d'approbation a expiré",
	},
	i18n.PT: {
		ErrGitOpsApprovalExpired: "A solicitação de aprovação expirou",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("approvals", approvalsMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
