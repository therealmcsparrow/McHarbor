// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package aiexplain

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// The inline "Explain this failure" codes, kept beside codes.go so the AI assistant's table stays
// the record of the chat surface.
const (
	ErrAIExplainUnsupportedKind i18n.MsgCode = "err.ai_explain.unsupported_kind"
	ErrAIExplainNotFound        i18n.MsgCode = "err.ai_explain.not_found"
	ErrAIExplainFailed          i18n.MsgCode = "err.ai_explain.failed"
)

// aiExplainMessages holds the six translations of the codes above.
var aiExplainMessages = i18n.Messages{
	i18n.EN: {
		ErrAIExplainUnsupportedKind: "Explain is not available for this kind of object",
		ErrAIExplainNotFound:        "The object to explain was not found in this environment",
		ErrAIExplainFailed:          "The AI provider could not explain this failure",
	},
	i18n.NL: {
		ErrAIExplainUnsupportedKind: "Uitleg is niet beschikbaar voor dit soort object",
		ErrAIExplainNotFound:        "Het object dat uitgelegd moet worden is niet gevonden in deze omgeving",
		ErrAIExplainFailed:          "De AI-provider kon deze fout niet uitleggen",
	},
	i18n.DE: {
		ErrAIExplainUnsupportedKind: "Für diese Art von Objekt ist keine Erklärung verfügbar",
		ErrAIExplainNotFound:        "Das zu erklärende Objekt wurde in dieser Umgebung nicht gefunden",
		ErrAIExplainFailed:          "Der KI-Anbieter konnte diesen Fehler nicht erklären",
	},
	i18n.ES: {
		ErrAIExplainUnsupportedKind: "La explicación no está disponible para este tipo de objeto",
		ErrAIExplainNotFound:        "No se encontró el objeto que explicar en este entorno",
		ErrAIExplainFailed:          "El proveedor de IA no pudo explicar este fallo",
	},
	i18n.FR: {
		ErrAIExplainUnsupportedKind: "L'explication n'est pas disponible pour ce type d'objet",
		ErrAIExplainNotFound:        "L'objet à expliquer est introuvable dans cet environnement",
		ErrAIExplainFailed:          "Le fournisseur d'IA n'a pas pu expliquer cet échec",
	},
	i18n.PT: {
		ErrAIExplainUnsupportedKind: "A explicação não está disponível para este tipo de objeto",
		ErrAIExplainNotFound:        "O objeto a explicar não foi encontrado neste ambiente",
		ErrAIExplainFailed:          "O provedor de IA não conseguiu explicar esta falha",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("aiexplain", aiExplainMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
