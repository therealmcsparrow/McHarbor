// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ai_assistant

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrAIRateLimited i18n.MsgCode = "err.ai.rate_limited"
)

// ai_assistantBaseMessages holds the six translations of every code above.
var ai_assistantBaseMessages = i18n.Messages{
	i18n.EN: {
		ErrAIRateLimited: "AI provider quota reached. Wait a moment and ask again.",
	},
	i18n.NL: {
		ErrAIRateLimited: "Quotum van de AI-provider bereikt. Wacht even en vraag opnieuw.",
	},
	i18n.DE: {
		ErrAIRateLimited: "Kontingent des KI-Anbieters erreicht. Warten Sie kurz und fragen Sie erneut.",
	},
	i18n.ES: {
		ErrAIRateLimited: "Se alcanzó la cuota del proveedor de IA. Espere un momento y vuelva a preguntar.",
	},
	i18n.FR: {
		ErrAIRateLimited: "Quota du fournisseur IA atteint. Patientez un instant puis redemandez.",
	},
	i18n.PT: {
		ErrAIRateLimited: "Quota do fornecedor de IA atingida. Aguarde um momento e pergunte novamente.",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("ai_assistant", ai_assistantBaseMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
