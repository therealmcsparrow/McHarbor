// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package inappnotifications

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrInAppNotificationNotFound     i18n.MsgCode = "err.in_app_notification.not_found"
	ErrInAppNotificationListFailed   i18n.MsgCode = "err.in_app_notification.list_failed"
	ErrInAppNotificationReadFailed   i18n.MsgCode = "err.in_app_notification.read_failed"
	ErrInAppNotificationDeleteFailed i18n.MsgCode = "err.in_app_notification.delete_failed"
	ErrInAppNotificationCountFailed  i18n.MsgCode = "err.in_app_notification.count_failed"
)

// inappnotificationsBaseMessages holds the six translations of every code above.
var inappnotificationsBaseMessages = i18n.Messages{
	i18n.EN: {
		ErrInAppNotificationNotFound:     "In-app notification not found",
		ErrInAppNotificationListFailed:   "Failed to fetch in-app notifications",
		ErrInAppNotificationReadFailed:   "Failed to update in-app notification",
		ErrInAppNotificationDeleteFailed: "Failed to delete in-app notification",
		ErrInAppNotificationCountFailed:  "Failed to count in-app notifications",
	},
	i18n.NL: {
		ErrInAppNotificationNotFound:     "In-app melding niet gevonden",
		ErrInAppNotificationListFailed:   "Kan in-app meldingen niet ophalen",
		ErrInAppNotificationReadFailed:   "Kan in-app melding niet bijwerken",
		ErrInAppNotificationDeleteFailed: "Kan in-app melding niet verwijderen",
		ErrInAppNotificationCountFailed:  "Kan in-app meldingen niet tellen",
	},
	i18n.DE: {
		ErrInAppNotificationNotFound:     "In-App-Benachrichtigung nicht gefunden",
		ErrInAppNotificationListFailed:   "In-App-Benachrichtigungen konnten nicht abgerufen werden",
		ErrInAppNotificationReadFailed:   "In-App-Benachrichtigung konnte nicht aktualisiert werden",
		ErrInAppNotificationDeleteFailed: "In-App-Benachrichtigung konnte nicht entfernt werden",
		ErrInAppNotificationCountFailed:  "In-App-Benachrichtigungen konnten nicht gezaehlt werden",
	},
	i18n.ES: {
		ErrInAppNotificationNotFound:     "Notificación en la aplicación no encontrada",
		ErrInAppNotificationListFailed:   "No se pudieron recuperar las notificaciones dentro de la aplicación",
		ErrInAppNotificationReadFailed:   "No se pudo actualizar la notificación en la aplicación",
		ErrInAppNotificationDeleteFailed: "No se pudo eliminar la notificación en la aplicación",
		ErrInAppNotificationCountFailed:  "No se pudieron contar las notificaciones dentro de la aplicación",
	},
	i18n.FR: {
		ErrInAppNotificationNotFound:     "Notification dans l'application introuvable",
		ErrInAppNotificationListFailed:   "Échec de la récupération des notifications dans l'application",
		ErrInAppNotificationReadFailed:   "Échec de la mise à jour de la notification dans l'application",
		ErrInAppNotificationDeleteFailed: "Échec de la suppression de la notification dans l'application",
		ErrInAppNotificationCountFailed:  "Échec du comptage des notifications dans l'application",
	},
	i18n.PT: {
		ErrInAppNotificationNotFound:     "Notificação no aplicativo não encontrada",
		ErrInAppNotificationListFailed:   "Falha ao buscar notificações no aplicativo",
		ErrInAppNotificationReadFailed:   "Falha ao atualizar a notificação no aplicativo",
		ErrInAppNotificationDeleteFailed: "Falha ao excluir notificação no aplicativo",
		ErrInAppNotificationCountFailed:  "Falha ao contar notificações no aplicativo",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("in_app_notifications", inappnotificationsBaseMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
