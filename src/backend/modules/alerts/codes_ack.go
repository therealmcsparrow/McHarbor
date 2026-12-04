// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Alert acknowledgement codes: an operator taking a firing alert from the inbox or a push action.
const (
	ErrAlertAckNotFiring i18n.MsgCode = "err.alert.ack_not_firing"
	ErrAlertAckFailed    i18n.MsgCode = "err.alert.ack_failed"
	ErrAlertAckInvalid   i18n.MsgCode = "err.alert.ack_invalid"
)

var alertAckMessages = i18n.Messages{
	i18n.EN: {
		ErrAlertAckNotFiring: "That alert is not firing, so there is nothing to acknowledge",
		ErrAlertAckFailed:    "Could not acknowledge the alert",
		ErrAlertAckInvalid:   "An environment and a subject are required to acknowledge an alert",
	},
	i18n.NL: {
		ErrAlertAckNotFiring: "Die waarschuwing is niet actief, dus er is niets te bevestigen",
		ErrAlertAckFailed:    "De waarschuwing kon niet worden bevestigd",
		ErrAlertAckInvalid:   "Een omgeving en een onderwerp zijn vereist om een waarschuwing te bevestigen",
	},
	i18n.DE: {
		ErrAlertAckNotFiring: "Dieser Alarm ist nicht aktiv, daher gibt es nichts zu bestätigen",
		ErrAlertAckFailed:    "Der Alarm konnte nicht bestätigt werden",
		ErrAlertAckInvalid:   "Zum Bestätigen eines Alarms sind eine Umgebung und ein Objekt erforderlich",
	},
	i18n.ES: {
		ErrAlertAckNotFiring: "Esa alerta no está activa, así que no hay nada que reconocer",
		ErrAlertAckFailed:    "No se pudo reconocer la alerta",
		ErrAlertAckInvalid:   "Se necesitan un entorno y un sujeto para reconocer una alerta",
	},
	i18n.FR: {
		ErrAlertAckNotFiring: "Cette alerte n'est pas active, il n'y a donc rien à acquitter",
		ErrAlertAckFailed:    "Impossible d'acquitter l'alerte",
		ErrAlertAckInvalid:   "Un environnement et un sujet sont requis pour acquitter une alerte",
	},
	i18n.PT: {
		ErrAlertAckNotFiring: "Esse alerta não está ativo, portanto não há nada a reconhecer",
		ErrAlertAckFailed:    "Não foi possível reconhecer o alerta",
		ErrAlertAckInvalid:   "É necessário um ambiente e um sujeito para reconhecer um alerta",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("alerts", alertAckMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
