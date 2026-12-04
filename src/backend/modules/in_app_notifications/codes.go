// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package inappnotifications

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Notification preference codes: the administrator policy and the per-account choices.
const (
	ErrNotifyPrefUnknownItem  i18n.MsgCode = "err.notify_pref.unknown_item"
	ErrNotifyPrefItemDisabled i18n.MsgCode = "err.notify_pref.item_disabled"
	ErrNotifyPrefItemLocked   i18n.MsgCode = "err.notify_pref.item_locked"
	ErrNotifyPrefLoadFailed   i18n.MsgCode = "err.notify_pref.load_failed"
	ErrNotifyPrefSaveFailed   i18n.MsgCode = "err.notify_pref.save_failed"
)

// notifyPrefMessages holds the six translations of the codes above.
var notifyPrefMessages = i18n.Messages{
	i18n.EN: {
		ErrNotifyPrefUnknownItem:  "That notification item does not exist",
		ErrNotifyPrefItemDisabled: "That notification is turned off for everyone by an administrator",
		ErrNotifyPrefItemLocked:   "An administrator has locked that notification, so it cannot be changed",
		ErrNotifyPrefLoadFailed:   "Could not load the notification settings",
		ErrNotifyPrefSaveFailed:   "Could not save the notification settings",
	},
	i18n.NL: {
		ErrNotifyPrefUnknownItem:  "Dat meldingsonderdeel bestaat niet",
		ErrNotifyPrefItemDisabled: "Die melding is door een beheerder voor iedereen uitgezet",
		ErrNotifyPrefItemLocked:   "Een beheerder heeft die melding vergrendeld, dus je kunt hem niet wijzigen",
		ErrNotifyPrefLoadFailed:   "De meldingsinstellingen konden niet worden geladen",
		ErrNotifyPrefSaveFailed:   "De meldingsinstellingen konden niet worden opgeslagen",
	},
	i18n.DE: {
		ErrNotifyPrefUnknownItem:  "Dieser Benachrichtigungseintrag existiert nicht",
		ErrNotifyPrefItemDisabled: "Diese Benachrichtigung wurde von einem Administrator für alle ausgeschaltet",
		ErrNotifyPrefItemLocked:   "Ein Administrator hat diese Benachrichtigung gesperrt, sie kann nicht geändert werden",
		ErrNotifyPrefLoadFailed:   "Die Benachrichtigungseinstellungen konnten nicht geladen werden",
		ErrNotifyPrefSaveFailed:   "Die Benachrichtigungseinstellungen konnten nicht gespeichert werden",
	},
	i18n.ES: {
		ErrNotifyPrefUnknownItem:  "Ese elemento de notificación no existe",
		ErrNotifyPrefItemDisabled: "Un administrador ha desactivado esa notificación para todos",
		ErrNotifyPrefItemLocked:   "Un administrador ha bloqueado esa notificación, por lo que no se puede cambiar",
		ErrNotifyPrefLoadFailed:   "No se pudieron cargar los ajustes de notificaciones",
		ErrNotifyPrefSaveFailed:   "No se pudieron guardar los ajustes de notificaciones",
	},
	i18n.FR: {
		ErrNotifyPrefUnknownItem:  "Cet élément de notification n'existe pas",
		ErrNotifyPrefItemDisabled: "Un administrateur a désactivé cette notification pour tout le monde",
		ErrNotifyPrefItemLocked:   "Un administrateur a verrouillé cette notification, elle ne peut pas être modifiée",
		ErrNotifyPrefLoadFailed:   "Impossible de charger les paramètres de notification",
		ErrNotifyPrefSaveFailed:   "Impossible d'enregistrer les paramètres de notification",
	},
	i18n.PT: {
		ErrNotifyPrefUnknownItem:  "Esse item de notificação não existe",
		ErrNotifyPrefItemDisabled: "Um administrador desativou essa notificação para todos",
		ErrNotifyPrefItemLocked:   "Um administrador bloqueou essa notificação, por isso ela não pode ser alterada",
		ErrNotifyPrefLoadFailed:   "Não foi possível carregar as definições de notificações",
		ErrNotifyPrefSaveFailed:   "Não foi possível guardar as definições de notificações",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("in_app_notifications", notifyPrefMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
