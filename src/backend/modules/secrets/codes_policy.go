// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes of the per-secret policy and the two-person reveal.
const (
	ErrSecretPolicyInvalid              i18n.MsgCode = "err.secret.policy_invalid"
	ErrSecretPolicyFailed               i18n.MsgCode = "err.secret.policy_failed"
	ErrSecretRevealNever                i18n.MsgCode = "err.secret.reveal_never"
	ErrSecretRevealApprovalRequired     i18n.MsgCode = "err.secret.reveal_approval_required"
	ErrSecretRevealApprovalInvalid      i18n.MsgCode = "err.secret.reveal_approval_invalid"
	ErrSecretPolicyApprovalsUnavailable i18n.MsgCode = "err.secret.policy_approvals_unavailable"
	ErrSecretPolicyNoApprover           i18n.MsgCode = "err.secret.policy_no_approver"
	ErrSecretPolicyNotPending           i18n.MsgCode = "err.secret.policy_not_pending"
	ErrSecretRevealRequestNotNeeded     i18n.MsgCode = "err.secret.reveal_request_not_needed"
	ErrSecretPolicyChanged              i18n.MsgCode = "err.secret.policy_changed"
)

// policyMessages holds the six translations of every code above.
var policyMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretPolicyInvalid:              "The secret policy is not valid: check the reveal mode, the number of approvers (1 to 3), the principals and the expiry action",
		ErrSecretPolicyFailed:               "Failed to read or change the secret policy",
		ErrSecretRevealNever:                "This secret's policy forbids revealing it, for everyone",
		ErrSecretRevealApprovalRequired:     "This secret needs a second person: request a reveal and wait for its approval",
		ErrSecretRevealApprovalInvalid:      "That approval cannot be used: it is pending, denied, expired, already used, older than 15 minutes, or for another person or secret",
		ErrSecretPolicyApprovalsUnavailable: "Two-person rules need the approvals module, which is not available",
		ErrSecretPolicyNoApprover:           "No other active user could approve: they need secrets.approve_reveal here, approvals.decide, and a place among the allowed revealers",
		ErrSecretPolicyNotPending:           "No held policy change waits on that approval",
		ErrSecretRevealRequestNotNeeded:     "This secret does not need a reveal request",
		ErrSecretPolicyChanged:              "The policy changed after this change was held; nothing was applied. Request the change again",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretPolicyInvalid:              "Het secretbeleid is ongeldig: controleer de toonmodus, het aantal goedkeurders (1 tot 3), de principals en de actie bij verlopen",
		ErrSecretPolicyFailed:               "Kon het secretbeleid niet lezen of wijzigen",
		ErrSecretRevealNever:                "Het beleid van dit secret verbiedt tonen, voor iedereen",
		ErrSecretRevealApprovalRequired:     "Dit secret vereist een tweede persoon: vraag tonen aan en wacht op goedkeuring",
		ErrSecretRevealApprovalInvalid:      "Die goedkeuring is niet bruikbaar: ze is open, geweigerd, verlopen, al gebruikt, ouder dan 15 minuten, of voor een andere persoon of ander secret",
		ErrSecretPolicyApprovalsUnavailable: "Regels met twee personen vereisen de goedkeuringsmodule, die niet beschikbaar is",
		ErrSecretPolicyNoApprover:           "Geen andere actieve gebruiker kan goedkeuren: die heeft hier secrets.approve_reveal nodig, approvals.decide, en een plek tussen de toegestane tonende gebruikers",
		ErrSecretPolicyNotPending:           "Er wacht geen vastgehouden beleidswijziging op die goedkeuring",
		ErrSecretRevealRequestNotNeeded:     "Dit secret heeft geen aanvraag om te tonen nodig",
		ErrSecretPolicyChanged:              "Het beleid is gewijzigd nadat deze wijziging werd vastgehouden; er is niets toegepast. Vraag de wijziging opnieuw aan",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretPolicyInvalid:              "Die Secret-Richtlinie ist ungültig: prüfen Sie Anzeigemodus, Anzahl der Genehmigenden (1 bis 3), Prinzipale und die Aktion bei Ablauf",
		ErrSecretPolicyFailed:               "Die Secret-Richtlinie konnte nicht gelesen oder geändert werden",
		ErrSecretRevealNever:                "Die Richtlinie dieses Secrets verbietet das Anzeigen für alle",
		ErrSecretRevealApprovalRequired:     "Dieses Secret braucht eine zweite Person: Beantragen Sie das Anzeigen und warten Sie auf die Genehmigung",
		ErrSecretRevealApprovalInvalid:      "Diese Genehmigung ist nicht verwendbar: Sie ist offen, abgelehnt, abgelaufen, bereits verwendet, älter als 15 Minuten oder für eine andere Person oder ein anderes Secret",
		ErrSecretPolicyApprovalsUnavailable: "Regeln mit zwei Personen erfordern das Genehmigungsmodul, das nicht verfügbar ist",
		ErrSecretPolicyNoApprover:           "Kein anderer aktiver Benutzer könnte genehmigen: Er braucht hier secrets.approve_reveal, approvals.decide und einen Platz unter den zugelassenen Anzeigenden",
		ErrSecretPolicyNotPending:           "Keine zurückgehaltene Richtlinienänderung wartet auf diese Genehmigung",
		ErrSecretRevealRequestNotNeeded:     "Dieses Secret braucht keinen Antrag zum Anzeigen",
		ErrSecretPolicyChanged:              "Die Richtlinie hat sich geändert, nachdem diese Änderung zurückgehalten wurde; nichts wurde angewendet. Beantragen Sie die Änderung erneut",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretPolicyInvalid:              "La política del secreto no es válida: revise el modo de revelado, el número de aprobadores (1 a 3), los principales y la acción al caducar",
		ErrSecretPolicyFailed:               "No se pudo leer ni cambiar la política del secreto",
		ErrSecretRevealNever:                "La política de este secreto prohíbe revelarlo a cualquiera",
		ErrSecretRevealApprovalRequired:     "Este secreto necesita una segunda persona: solicite el revelado y espere su aprobación",
		ErrSecretRevealApprovalInvalid:      "Esa aprobación no se puede usar: está pendiente, denegada, caducada, ya usada, tiene más de 15 minutos o es de otra persona u otro secreto",
		ErrSecretPolicyApprovalsUnavailable: "Las reglas de dos personas necesitan el módulo de aprobaciones, que no está disponible",
		ErrSecretPolicyNoApprover:           "Ningún otro usuario activo podría aprobar: necesita secrets.approve_reveal aquí, approvals.decide y un lugar entre quienes pueden revelar",
		ErrSecretPolicyNotPending:           "Ningún cambio de política retenido espera esa aprobación",
		ErrSecretRevealRequestNotNeeded:     "Este secreto no necesita una solicitud de revelado",
		ErrSecretPolicyChanged:              "La política cambió después de retener este cambio; no se aplicó nada. Solicite el cambio de nuevo",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretPolicyInvalid:              "La politique du secret n'est pas valide : vérifiez le mode d'affichage, le nombre d'approbateurs (1 à 3), les principaux et l'action à l'expiration",
		ErrSecretPolicyFailed:               "Impossible de lire ou de modifier la politique du secret",
		ErrSecretRevealNever:                "La politique de ce secret interdit de l'afficher, pour tout le monde",
		ErrSecretRevealApprovalRequired:     "Ce secret exige une seconde personne : demandez l'affichage et attendez son approbation",
		ErrSecretRevealApprovalInvalid:      "Cette approbation n'est pas utilisable : elle est en attente, refusée, expirée, déjà utilisée, vieille de plus de 15 minutes, ou pour une autre personne ou un autre secret",
		ErrSecretPolicyApprovalsUnavailable: "Les règles à deux personnes exigent le module d'approbations, qui n'est pas disponible",
		ErrSecretPolicyNoApprover:           "Aucun autre utilisateur actif ne pourrait approuver : il lui faut secrets.approve_reveal ici, approvals.decide et une place parmi les personnes autorisées à afficher",
		ErrSecretPolicyNotPending:           "Aucune modification de politique retenue n'attend cette approbation",
		ErrSecretRevealRequestNotNeeded:     "Ce secret n'a pas besoin d'une demande d'affichage",
		ErrSecretPolicyChanged:              "La politique a changé après la mise en attente de ce changement ; rien n'a été appliqué. Demandez à nouveau le changement",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretPolicyInvalid:              "A política do segredo não é válida: verifique o modo de revelação, o número de aprovadores (1 a 3), os principais e a ação ao expirar",
		ErrSecretPolicyFailed:               "Não foi possível ler ou alterar a política do segredo",
		ErrSecretRevealNever:                "A política deste segredo proíbe revelá-lo, a qualquer pessoa",
		ErrSecretRevealApprovalRequired:     "Este segredo precisa de uma segunda pessoa: peça a revelação e aguarde a aprovação",
		ErrSecretRevealApprovalInvalid:      "Essa aprovação não pode ser usada: está pendente, recusada, expirada, já usada, tem mais de 15 minutos ou é de outra pessoa ou outro segredo",
		ErrSecretPolicyApprovalsUnavailable: "As regras de duas pessoas precisam do módulo de aprovações, que não está disponível",
		ErrSecretPolicyNoApprover:           "Nenhum outro utilizador ativo poderia aprovar: precisa de secrets.approve_reveal aqui, approvals.decide e um lugar entre quem pode revelar",
		ErrSecretPolicyNotPending:           "Nenhuma alteração de política retida aguarda essa aprovação",
		ErrSecretRevealRequestNotNeeded:     "Este segredo não precisa de um pedido de revelação",
		ErrSecretPolicyChanged:              "A política mudou depois de esta alteração ter sido retida; nada foi aplicado. Peça a alteração de novo",
	},
}
