// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Text of the in-app notice sent to administrators when solo reveal moves; each body takes the
// username of the administrator who changed it as its one argument.
const (
	MsgSecretSoloRevealOnTitle  i18n.MsgCode = "msg.secret.solo_reveal_on_title"
	MsgSecretSoloRevealOnBody   i18n.MsgCode = "msg.secret.solo_reveal_on_body"
	MsgSecretSoloRevealOffTitle i18n.MsgCode = "msg.secret.solo_reveal_off_title"
	MsgSecretSoloRevealOffBody  i18n.MsgCode = "msg.secret.solo_reveal_off_body"
)

// soloRevealMessages holds the six translations of every code above.
var soloRevealMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		MsgSecretSoloRevealOnTitle:  "Solo reveal turned on",
		MsgSecretSoloRevealOnBody:   "%s turned solo reveal on: administrators can now read secret values without a second person approving.",
		MsgSecretSoloRevealOffTitle: "Solo reveal turned off",
		MsgSecretSoloRevealOffBody:  "%s turned solo reveal off: administrators can now read secret values only through an approved elevation.",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		MsgSecretSoloRevealOnTitle:  "Solo onthullen ingeschakeld",
		MsgSecretSoloRevealOnBody:   "%s heeft solo onthullen ingeschakeld: beheerders kunnen nu geheime waarden lezen zonder goedkeuring van een tweede persoon.",
		MsgSecretSoloRevealOffTitle: "Solo onthullen uitgeschakeld",
		MsgSecretSoloRevealOffBody:  "%s heeft solo onthullen uitgeschakeld: beheerders kunnen geheime waarden nu alleen lezen via een goedgekeurde verhoging.",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		MsgSecretSoloRevealOnTitle:  "Solo-Anzeige aktiviert",
		MsgSecretSoloRevealOnBody:   "%s hat die Solo-Anzeige aktiviert: Administratoren können Secret-Werte jetzt ohne Freigabe durch eine zweite Person lesen.",
		MsgSecretSoloRevealOffTitle: "Solo-Anzeige deaktiviert",
		MsgSecretSoloRevealOffBody:  "%s hat die Solo-Anzeige deaktiviert: Administratoren können Secret-Werte jetzt nur noch über eine genehmigte Rechteerhöhung lesen.",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		MsgSecretSoloRevealOnTitle:  "Revelado en solitario activado",
		MsgSecretSoloRevealOnBody:   "%s activó el revelado en solitario: los administradores ya pueden leer los valores de los secretos sin la aprobación de una segunda persona.",
		MsgSecretSoloRevealOffTitle: "Revelado en solitario desactivado",
		MsgSecretSoloRevealOffBody:  "%s desactivó el revelado en solitario: los administradores solo pueden leer los valores de los secretos mediante una elevación aprobada.",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		MsgSecretSoloRevealOnTitle:  "Révélation en solo activée",
		MsgSecretSoloRevealOnBody:   "%s a activé la révélation en solo : les administrateurs peuvent désormais lire les valeurs des secrets sans l'approbation d'une seconde personne.",
		MsgSecretSoloRevealOffTitle: "Révélation en solo désactivée",
		MsgSecretSoloRevealOffBody:  "%s a désactivé la révélation en solo : les administrateurs ne peuvent désormais lire les valeurs des secrets que via une élévation approuvée.",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		MsgSecretSoloRevealOnTitle:  "Revelação a solo ativada",
		MsgSecretSoloRevealOnBody:   "%s ativou a revelação a solo: os administradores já podem ler os valores dos segredos sem a aprovação de uma segunda pessoa.",
		MsgSecretSoloRevealOffTitle: "Revelação a solo desativada",
		MsgSecretSoloRevealOffBody:  "%s desativou a revelação a solo: os administradores só podem ler os valores dos segredos através de uma elevação aprovada.",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("secrets-solo-reveal", soloRevealMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}

// soloRevealNotice is the notice's title and body in lang for the switch moving to on.
func soloRevealNotice(lang i18n.Lang, username string, on bool) (title, body string) {
	if on {
		return i18n.T(lang, MsgSecretSoloRevealOnTitle), i18n.Tf(lang, MsgSecretSoloRevealOnBody, username)
	}
	return i18n.T(lang, MsgSecretSoloRevealOffTitle), i18n.Tf(lang, MsgSecretSoloRevealOffBody, username)
}
