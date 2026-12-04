// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package license

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrLicenseReadFailed          i18n.MsgCode = "err.license.read_failed"
	ErrLicenseNotActivated        i18n.MsgCode = "err.license.not_activated"
	ErrLicenseKeyRequired         i18n.MsgCode = "err.license.key_required"
	ErrLicenseKeyUnknown          i18n.MsgCode = "err.license.key_unknown"
	ErrLicenseSeatLimit           i18n.MsgCode = "err.license.seat_limit"
	ErrLicensePendingApproval     i18n.MsgCode = "err.license.pending_approval"
	ErrLicenseNotStarted          i18n.MsgCode = "err.license.not_started"
	ErrLicenseExpired             i18n.MsgCode = "err.license.expired"
	ErrLicenseSuspended           i18n.MsgCode = "err.license.suspended"
	ErrLicenseRevoked             i18n.MsgCode = "err.license.revoked"
	ErrLicenseServerNotConfigured i18n.MsgCode = "err.license.server_not_configured"
	ErrLicenseServerUnavailable   i18n.MsgCode = "err.license.server_unavailable"
	ErrLicenseServerRejected      i18n.MsgCode = "err.license.server_rejected"
	ErrLicenseRequestRejected     i18n.MsgCode = "err.license.request_rejected"
	ErrLicenseRequestFailed       i18n.MsgCode = "err.license.request_failed"
	ErrLicenseDeactivateFailed    i18n.MsgCode = "err.license.deactivate_failed"
	ErrLicenseNoticeInvalid       i18n.MsgCode = "err.license.notice_invalid"
	MsgLicenseDeactivated         i18n.MsgCode = "msg.license.deactivated"
	MsgLicenseRefreshed           i18n.MsgCode = "msg.license.refreshed"
	MsgLicenseNoticeRecorded      i18n.MsgCode = "msg.license.notice_recorded"
)

// licenseMessages holds the six translations of every code above.
var licenseMessages = i18n.Messages{
	i18n.EN: {
		ErrLicenseReadFailed:          "Could not read the licence",
		ErrLicenseNotActivated:        "No licence is activated",
		ErrLicenseKeyRequired:         "A licence key is required",
		ErrLicenseKeyUnknown:          "The licence server does not recognise this key",
		ErrLicenseSeatLimit:           "Every seat on this licence is in use",
		ErrLicensePendingApproval:     "This licence is waiting for approval by McHarbor",
		ErrLicenseNotStarted:          "This licence has not started yet",
		ErrLicenseExpired:             "This licence has expired",
		ErrLicenseSuspended:           "This licence has been suspended",
		ErrLicenseRevoked:             "This licence has been revoked",
		ErrLicenseServerNotConfigured: "The licence server is not configured",
		ErrLicenseServerUnavailable:   "The licence server could not be reached. Nothing has been limited.",
		ErrLicenseServerRejected:      "The licence server rejected this request",
		ErrLicenseRequestRejected:     "The licence request was rejected",
		ErrLicenseRequestFailed:       "The licence request failed",
		ErrLicenseDeactivateFailed:    "Could not release the licence",
		ErrLicenseNoticeInvalid:       "Unknown licence notice",
		MsgLicenseDeactivated:         "Licence released",
		MsgLicenseRefreshed:           "Licence refreshed",
		MsgLicenseNoticeRecorded:      "Notice recorded",
	},
	i18n.NL: {
		ErrLicenseReadFailed:          "Kon de licentie niet lezen",
		ErrLicenseNotActivated:        "Er is geen licentie geactiveerd",
		ErrLicenseKeyRequired:         "Een licentiesleutel is verplicht",
		ErrLicenseKeyUnknown:          "De licentieserver kent deze sleutel niet",
		ErrLicenseSeatLimit:           "Alle plaatsen op deze licentie zijn in gebruik",
		ErrLicensePendingApproval:     "Deze licentie wacht op goedkeuring door McHarbor",
		ErrLicenseNotStarted:          "Deze licentie is nog niet gestart",
		ErrLicenseExpired:             "Deze licentie is verlopen",
		ErrLicenseSuspended:           "Deze licentie is opgeschort",
		ErrLicenseRevoked:             "Deze licentie is ingetrokken",
		ErrLicenseServerNotConfigured: "De licentieserver is niet geconfigureerd",
		ErrLicenseServerUnavailable:   "De licentieserver was niet bereikbaar. Er is niets beperkt.",
		ErrLicenseServerRejected:      "De licentieserver heeft dit verzoek geweigerd",
		ErrLicenseRequestRejected:     "Het licentieverzoek is geweigerd",
		ErrLicenseRequestFailed:       "Het licentieverzoek is mislukt",
		ErrLicenseDeactivateFailed:    "Kon de licentie niet vrijgeven",
		ErrLicenseNoticeInvalid:       "Onbekende licentiemelding",
		MsgLicenseDeactivated:         "Licentie vrijgegeven",
		MsgLicenseRefreshed:           "Licentie vernieuwd",
		MsgLicenseNoticeRecorded:      "Melding vastgelegd",
	},
	i18n.DE: {
		ErrLicenseReadFailed:          "Lizenz konnte nicht gelesen werden",
		ErrLicenseNotActivated:        "Es ist keine Lizenz aktiviert",
		ErrLicenseKeyRequired:         "Ein Lizenzschluessel ist erforderlich",
		ErrLicenseKeyUnknown:          "Der Lizenzserver kennt diesen Schluessel nicht",
		ErrLicenseSeatLimit:           "Alle Plaetze dieser Lizenz sind belegt",
		ErrLicensePendingApproval:     "Diese Lizenz wartet auf die Freigabe durch McHarbor",
		ErrLicenseNotStarted:          "Diese Lizenz hat noch nicht begonnen",
		ErrLicenseExpired:             "Diese Lizenz ist abgelaufen",
		ErrLicenseSuspended:           "Diese Lizenz wurde ausgesetzt",
		ErrLicenseRevoked:             "Diese Lizenz wurde widerrufen",
		ErrLicenseServerNotConfigured: "Der Lizenzserver ist nicht konfiguriert",
		ErrLicenseServerUnavailable:   "Der Lizenzserver war nicht erreichbar. Es wurde nichts eingeschraenkt.",
		ErrLicenseServerRejected:      "Der Lizenzserver hat diese Anfrage abgelehnt",
		ErrLicenseRequestRejected:     "Die Lizenzanfrage wurde abgelehnt",
		ErrLicenseRequestFailed:       "Die Lizenzanfrage ist fehlgeschlagen",
		ErrLicenseDeactivateFailed:    "Lizenz konnte nicht freigegeben werden",
		ErrLicenseNoticeInvalid:       "Unbekannter Lizenzhinweis",
		MsgLicenseDeactivated:         "Lizenz freigegeben",
		MsgLicenseRefreshed:           "Lizenz aktualisiert",
		MsgLicenseNoticeRecorded:      "Hinweis erfasst",
	},
	i18n.ES: {
		ErrLicenseReadFailed:          "No se pudo leer la licencia",
		ErrLicenseNotActivated:        "No hay ninguna licencia activada",
		ErrLicenseKeyRequired:         "Se requiere una clave de licencia",
		ErrLicenseKeyUnknown:          "El servidor de licencias no reconoce esta clave",
		ErrLicenseSeatLimit:           "Todas las plazas de esta licencia estan en uso",
		ErrLicensePendingApproval:     "Esta licencia esta pendiente de aprobacion por McHarbor",
		ErrLicenseNotStarted:          "Esta licencia aun no ha comenzado",
		ErrLicenseExpired:             "Esta licencia ha caducado",
		ErrLicenseSuspended:           "Esta licencia esta suspendida",
		ErrLicenseRevoked:             "Esta licencia ha sido revocada",
		ErrLicenseServerNotConfigured: "El servidor de licencias no esta configurado",
		ErrLicenseServerUnavailable:   "No se pudo contactar con el servidor de licencias. No se ha limitado nada.",
		ErrLicenseServerRejected:      "El servidor de licencias rechazo esta solicitud",
		ErrLicenseRequestRejected:     "La solicitud de licencia fue rechazada",
		ErrLicenseRequestFailed:       "La solicitud de licencia ha fallado",
		ErrLicenseDeactivateFailed:    "No se pudo liberar la licencia",
		ErrLicenseNoticeInvalid:       "Aviso de licencia desconocido",
		MsgLicenseDeactivated:         "Licencia liberada",
		MsgLicenseRefreshed:           "Licencia actualizada",
		MsgLicenseNoticeRecorded:      "Aviso registrado",
	},
	i18n.FR: {
		ErrLicenseReadFailed:          "Impossible de lire la licence",
		ErrLicenseNotActivated:        "Aucune licence n'est activee",
		ErrLicenseKeyRequired:         "Une cle de licence est requise",
		ErrLicenseKeyUnknown:          "Le serveur de licences ne reconnait pas cette cle",
		ErrLicenseSeatLimit:           "Tous les postes de cette licence sont utilises",
		ErrLicensePendingApproval:     "Cette licence attend une approbation de McHarbor",
		ErrLicenseNotStarted:          "Cette licence n a pas encore commence",
		ErrLicenseExpired:             "Cette licence a expire",
		ErrLicenseSuspended:           "Cette licence est suspendue",
		ErrLicenseRevoked:             "Cette licence a ete revoquee",
		ErrLicenseServerNotConfigured: "Le serveur de licences n'est pas configure",
		ErrLicenseServerUnavailable:   "Le serveur de licences est injoignable. Rien n'a ete limite.",
		ErrLicenseServerRejected:      "Le serveur de licences a rejete cette demande",
		ErrLicenseRequestRejected:     "La demande de licence a ete rejetee",
		ErrLicenseRequestFailed:       "La demande de licence a echoue",
		ErrLicenseDeactivateFailed:    "Impossible de liberer la licence",
		ErrLicenseNoticeInvalid:       "Avis de licence inconnu",
		MsgLicenseDeactivated:         "Licence liberee",
		MsgLicenseRefreshed:           "Licence actualisee",
		MsgLicenseNoticeRecorded:      "Avis enregistre",
	},
	i18n.PT: {
		ErrLicenseReadFailed:          "Nao foi possivel ler a licenca",
		ErrLicenseNotActivated:        "Nao ha nenhuma licenca ativada",
		ErrLicenseKeyRequired:         "E necessaria uma chave de licenca",
		ErrLicenseKeyUnknown:          "O servidor de licencas nao reconhece esta chave",
		ErrLicenseSeatLimit:           "Todos os lugares desta licenca estao em uso",
		ErrLicensePendingApproval:     "Esta licenca aguarda aprovacao da McHarbor",
		ErrLicenseNotStarted:          "Esta licenca ainda nao comecou",
		ErrLicenseExpired:             "Esta licenca expirou",
		ErrLicenseSuspended:           "Esta licenca esta suspensa",
		ErrLicenseRevoked:             "Esta licenca foi revogada",
		ErrLicenseServerNotConfigured: "O servidor de licencas nao esta configurado",
		ErrLicenseServerUnavailable:   "Nao foi possivel contactar o servidor de licencas. Nada foi limitado.",
		ErrLicenseServerRejected:      "O servidor de licencas rejeitou este pedido",
		ErrLicenseRequestRejected:     "O pedido de licenca foi rejeitado",
		ErrLicenseRequestFailed:       "O pedido de licenca falhou",
		ErrLicenseDeactivateFailed:    "Nao foi possivel libertar a licenca",
		ErrLicenseNoticeInvalid:       "Aviso de licenca desconhecido",
		MsgLicenseDeactivated:         "Licenca libertada",
		MsgLicenseRefreshed:           "Licenca atualizada",
		MsgLicenseNoticeRecorded:      "Aviso registado",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("license", licenseMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
